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
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/gui"
)

const (
	// program is the name of this program, as its messages say it.
	program = "gsoft"
	// tagGsoftWriteFailed is the error of a text that could not be printed.
	tagGsoftWriteFailed = "GsoftWriteFailed"
)

// application is the application the desktop UI runs over, its log and its closing.
type application interface {
	gui.Application
	Logger() *slog.Logger
	Close() error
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
	os.Exit(realMain(os.Args[1:], os.Environ(), os.Stdout, os.Stderr, openApp, gui.Run))
}

// realMain is main without os.Exit. It returns the exit status: 0 for success, 2 for a command
// line that cannot be used (the usage is printed), 1 for anything else.
func realMain(args, environ []string, stdout, stderr io.Writer, open opener, runGUI runner) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, args, storage.EnvFromList(environ), stdout, open, runGUI)
	if err == nil {
		return 0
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
	if app.IsUsageError(err) {
		if _, werr := io.WriteString(stderr, "\n"+usage()); werr != nil {
			return 1
		}
		return 2
	}
	return 1
}

// usage is the text of gsoft's help.
func usage() string {
	return "Usage: gsoft [flags]\n\nSoft's desktop application: the installed programs, their updates, and Soft's settings.\n\nFlags:\n" +
		app.FlagsUsage() + "\n" + app.FoldersUsage()
}

// run is the program with its arguments, environment and output given, so that tests can call it.
func run(ctx context.Context, args []string, env storage.Env, stdout io.Writer, open opener, runGUI runner) (err error) {
	flags, err := app.ParseFlags(program, args)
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
	return runGUI(ctx, a, gui.RunOptions{Logger: a.Logger()})
}
