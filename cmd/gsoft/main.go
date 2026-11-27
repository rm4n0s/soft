// Command gsoft is Soft's desktop application (docs/SPEC.md §16).
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/instance"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/gui"
)

const (
	// program is the name of this program, as its messages say it.
	program = "gsoft"
	// tagGsoftWriteFailed is the error of a text that could not be printed.
	tagGsoftWriteFailed = "GsoftWriteFailed"
	// tagGsoftUnexpectedArgument is the error of an argument that is not a flag.
	tagGsoftUnexpectedArgument = "GsoftUnexpectedArgument"
)

// application is the application the desktop UI runs over, its log, the autostart entry and its
// closing.
type application interface {
	gui.Application
	Logger() *slog.Logger
	EnsureAutostart(ctx context.Context) error
	Close() error
}

// claimer makes this gsoft the one of its folders (instance.Claim); tests give their own.
type claimer func(ctx context.Context, path string) (claim, error)

// claim is the claim of the one gsoft.
type claim interface {
	Shows() <-chan struct{}
	Close() error
}

// claimInstance claims the real socket.
func claimInstance(ctx context.Context, path string) (claim, error) {
	return instance.Claim(ctx, path)
}

// opener opens the application with options.
type opener func(ctx context.Context, opts app.Options) (application, error)

// runner runs the desktop UI; tests give one that needs no display.
type runner func(ctx context.Context, a gui.Application, opts gui.RunOptions) error

// openApp opens the real application.
func openApp(ctx context.Context, opts app.Options) (application, error) {
	return app.Open(ctx, opts)
}

func main() {
	os.Exit(realMain(os.Args[1:], os.Environ(), os.Stdout, os.Stderr, openApp, claimInstance, gui.Run))
}

// realMain is main without os.Exit. It returns the exit status: 0 for success, 2 for a command
// line that cannot be used (the usage is printed), 1 for anything else.
func realMain(args, environ []string, stdout, stderr io.Writer, open opener, claimOne claimer, runGUI runner) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, args, storage.EnvFromList(environ), stdout, open, claimOne, runGUI)
	if err == nil || errors.Is(err, instance.ErrRunning) {
		return 0 // the gsoft that runs shows its window
	}
	if appErr, ok := errors.FromError(err); ok && appErr.Tag == app.TagFlagsHelp {
		if _, werr := io.WriteString(stdout, usage()); werr != nil {
			return 1
		}
		return 0
	}
	message := strings.ReplaceAll(app.Message(err), "\n", "\n"+strings.Repeat(" ", len(program)+2))
	if _, werr := fmt.Fprintln(stderr, program+": "+message); werr != nil {
		return 1 // there is nowhere to tell: standard error is closed
	}
	if isUsageError(err) {
		if _, werr := io.WriteString(stderr, "\n"+usage()); werr != nil {
			return 1
		}
		return 2
	}
	return 1
}

// isUsageError says whether err is a command line that cannot be used.
func isUsageError(err error) bool {
	appErr, ok := errors.FromError(err)
	return app.IsUsageError(err) || ok && appErr.Tag == tagGsoftUnexpectedArgument
}

// usage is the text of gsoft's help.
func usage() string {
	return "Usage: gsoft [flags]\n\nSoft's desktop application: the installed programs, their updates, and Soft's settings.\n" +
		"One gsoft runs at a time; starting another shows its window.\n\nFlags:\n" +
		app.FlagsUsage() + backgroundUsage + "\n" + app.FoldersUsage()
}

// backgroundUsage is the help of --background, in the form of the flag package's.
const backgroundUsage = "  -background\n    \tstart in the tray, when the tray is on and the desktop has one (the start at login uses it)\n"

// parseFlags reads gsoft's command line: the shared flags and --background.
func parseFlags(args []string) (app.Flags, bool, error) {
	var f app.Flags
	fs := app.NewFlagSet(program)
	f.Register(fs)
	background := fs.Bool("background", false, "start in the tray")
	if err := app.Parse(fs, args); err != nil {
		return app.Flags{}, false, err
	}
	if fs.NArg() > 0 {
		return app.Flags{}, false, errors.New(tagGsoftUnexpectedArgument, "gsoft takes flags only", "argument", fs.Arg(0))
	}
	if err := f.Finish(); err != nil {
		return app.Flags{}, false, err
	}
	return f, *background, nil
}

// run is the program with its arguments, environment and output given, so that tests can call it.
func run(ctx context.Context, args []string, env storage.Env, stdout io.Writer, open opener, claimOne claimer, runGUI runner) (err error) {
	flags, background, err := parseFlags(args)
	if err != nil {
		return err
	}
	if flags.Version {
		if _, err := io.WriteString(stdout, program+" "+app.Version()+"\n"); err != nil {
			return errors.NewErr(tagGsoftWriteFailed, err)
		}
		return nil
	}
	a, err := open(ctx, flags.Options(program, env))
	if err != nil {
		return err
	}
	defer func() {
		if cerr := a.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	one, err := claimOne(ctx, a.Dirs().InstanceSocket())
	if err != nil {
		return err
	}
	defer func() {
		if cerr := one.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	// The autostart entry is written again when it is on and gsoft moved: it names gsoft's path.
	if err := a.EnsureAutostart(ctx); err != nil {
		a.Logger().Warn("the autostart entry cannot be written", "err", err)
	}
	return runGUI(ctx, a, gui.RunOptions{Logger: a.Logger(), Background: background, Shows: one.Shows()})
}
