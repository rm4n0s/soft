package app

import (
	"flag"
	"io"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/logging"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of a command line that cannot be used.
const (
	TagFlagsInvalid            = "FlagsInvalid"
	TagFlagsHelp               = "FlagsHelp"
	TagFlagsUnexpectedArgument = "FlagsUnexpectedArgument"
	TagFlagsDirInvalid         = "FlagsDirInvalid"
)

// Flags are the flags the three programs share (docs/SPEC.md §13).
type Flags struct {
	// StateDir, DataDir and BinDir are --state-dir, --data-dir and --bin-dir; "" when not given.
	StateDir, DataDir, BinDir string
	// Go is --go: the Go command; "" when not given.
	Go string
	// AndroidSDK is --android-sdk: the Android SDK's folder; "" when not given.
	AndroidSDK string
	// LogLevel is --log-level; info when not given.
	LogLevel slog.Level
	// Version is --version: print the version and do nothing else.
	Version bool
	// level is the text of --log-level, read by Finish.
	level string
}

// Register adds the shared flags to a flag set, writing into f. A program may register them on
// more than one flag set (the command line's, and a command's).
func (f *Flags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.StateDir, "state-dir", f.StateDir, "the `folder` of Soft's database, log and lock")
	fs.StringVar(&f.DataDir, "data-dir", f.DataDir, "the data `folder` that menu entries and icons go below")
	fs.StringVar(&f.BinDir, "bin-dir", f.BinDir, "the `folder` programs are installed into")
	fs.StringVar(&f.Go, "go", f.Go, "the Go `command` to build with")
	fs.StringVar(&f.AndroidSDK, "android-sdk", f.AndroidSDK, "the `folder` of the Android SDK, for phones")
	if f.level == "" {
		f.level = "info"
	}
	fs.StringVar(&f.level, "log-level", f.level, "what the log has: debug, info, warn or error")
	fs.BoolVar(&f.Version, "version", f.Version, "print the version and exit")
}

// NewFlagSet returns a flag set of a program that prints nothing by itself.
func NewFlagSet(program string) *flag.FlagSet {
	fs := flag.NewFlagSet(program, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// Parse parses a flag set. A command line that cannot be used is FlagsInvalid; "-h" and
// "--help" are FlagsHelp, for which the program prints its usage and ends well.
func Parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return errors.NewErr(TagFlagsHelp, err)
		}
		return errors.NewErr(TagFlagsInvalid, err)
	}
	return nil
}

// Finish reads the log level and makes the folders absolute, after the flag sets were parsed.
func (f *Flags) Finish() error {
	level, err := logging.ParseLevel(f.level)
	if err != nil {
		return err
	}
	f.LogLevel = level
	paths := []*string{&f.StateDir, &f.DataDir, &f.BinDir, &f.AndroidSDK}
	if strings.Contains(f.Go, "/") {
		paths = append(paths, &f.Go) // a path; a bare name is looked up in PATH
	}
	for _, p := range paths {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return errors.NewErr(TagFlagsDirInvalid, err).SetMetadata("dir", *p)
		}
		*p = abs
	}
	return nil
}

// ParseFlags reads the command line of a program that takes the shared flags only (tsoft):
// Register, Parse, no argument left, Finish.
func ParseFlags(program string, args []string) (Flags, error) {
	var f Flags
	fs := NewFlagSet(program)
	f.Register(fs)
	if err := Parse(fs, args); err != nil {
		return Flags{}, err
	}
	if fs.NArg() > 0 {
		return Flags{}, errors.New(TagFlagsUnexpectedArgument, "the program takes flags only", "argument", fs.Arg(0))
	}
	if err := f.Finish(); err != nil {
		return Flags{}, err
	}
	return f, nil
}

// Options returns the options to open the application with these flags.
func (f Flags) Options(program string, env storage.Env) Options {
	return Options{
		Program: program, Env: env, LogLevel: f.LogLevel, GoPath: f.Go, AndroidSDK: f.AndroidSDK,
		Dirs: storage.Options{StateDir: f.StateDir, DataDir: f.DataDir, BinDir: f.BinDir},
	}
}

// FlagsUsage returns the text of the shared flags, one per line, for a program's help.
func FlagsUsage() string {
	var f Flags
	fs := NewFlagSet("soft")
	f.Register(fs)
	var text strings.Builder
	fs.SetOutput(&text)
	fs.PrintDefaults()
	return text.String()
}

// FoldersUsage returns what a program's help says about the folders.
func FoldersUsage() string {
	return "The folders, when neither a flag nor SOFT_STATE_DIR, SOFT_DATA_DIR and SOFT_BIN_DIR name them:\n" +
		"  state     $XDG_STATE_HOME/soft, else ~/.local/state/soft\n" +
		"  data      $XDG_DATA_HOME, else ~/.local/share\n" +
		"  programs  what go install uses: GOBIN, else the first folder of GOPATH with /bin\n" +
		"The Android SDK, when neither --android-sdk nor SOFT_ANDROID_SDK names it: $ANDROID_HOME, else\n" +
		"$ANDROID_SDK_ROOT, else ~/Android/Sdk (on macOS ~/Library/Android/sdk)\n"
}

// IsUsageError says whether err is a command line that cannot be used, for which the programs
// exit with the status 2 instead of 1. Help is not one.
func IsUsageError(err error) bool {
	appErr, ok := errors.FromError(err)
	if !ok {
		return false
	}
	switch appErr.Tag {
	case TagFlagsInvalid, TagFlagsUnexpectedArgument, logging.TagLevelInvalid:
		return true
	}
	return false
}
