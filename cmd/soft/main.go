// Command soft is Soft's command line: it installs, updates and removes applications written
// in Go, and puts desktop applications into the desktop's menu (docs/SPEC.md §14).
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

const (
	// program is the name of this program, as its messages say it.
	program = "soft"
	// tagSoftUsage is the error of a flag that the program does not have.
	tagSoftUsage = "SoftUsage"
	// tagSoftUnexpectedArgument is the error of an argument that is not a flag.
	tagSoftUnexpectedArgument = "SoftUnexpectedArgument"
	// tagSoftWriteFailed is the error of a text that could not be printed.
	tagSoftWriteFailed = "SoftWriteFailed"
	// tagSoftNotBuilt is the error of a program that can only print its version so far.
	tagSoftNotBuilt = "SoftNotBuilt"
)

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr))
}

// realMain is main without os.Exit. It returns the exit status: 0 for success, 2 for a command
// line that cannot be used, 1 for anything else.
func realMain(args []string, stdout, stderr io.Writer) int {
	err := run(args, stdout)
	if err == nil {
		return 0
	}
	if _, werr := fmt.Fprintln(stderr, program+":", err); werr != nil {
		return 1 // there is nowhere to tell: standard error is closed
	}
	if isUsageError(err) {
		return 2
	}
	return 1
}

// isUsageError says whether an error is a mistake in the command line.
func isUsageError(err error) bool {
	appErr, ok := errors.FromError(err)
	return ok && (appErr.Tag == tagSoftUsage || appErr.Tag == tagSoftUnexpectedArgument)
}

// run is the program with its arguments and its output given, so that tests can call it.
func run(args []string, stdout io.Writer) error {
	version := false
	for _, arg := range args {
		switch {
		case arg == "--version":
			version = true
		case strings.HasPrefix(arg, "-"):
			return errors.New(tagSoftUsage, "unknown flag "+arg+" (only --version so far)", "flag", arg)
		default:
			return errors.New(tagSoftUnexpectedArgument, "unexpected argument "+arg, "argument", arg)
		}
	}
	if version {
		if _, err := io.WriteString(stdout, program+" "+app.Version()+"\n"); err != nil {
			return errors.NewErr(tagSoftWriteFailed, err)
		}
		return nil
	}
	// TODO(step 2.4): this program only prints its version so far.
	return errors.New(tagSoftNotBuilt, program+" is not built yet: the commands come with step 2.4")
}
