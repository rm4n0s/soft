package app

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

func TestParseFlags(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	f, err := ParseFlags("tsoft", []string{"--state-dir", "rel/state", "--data-dir=/d", "--bin-dir", "/b", "--go", "./go", "--log-level", "DEBUG", "--version"})
	if err != nil {
		t.Fatal(err)
	}
	want := Flags{StateDir: filepath.Join(wd, "rel/state"), DataDir: "/d", BinDir: "/b", Go: filepath.Join(wd, "go"), LogLevel: slog.LevelDebug, Version: true, level: "DEBUG"}
	if f != want {
		t.Errorf("ParseFlags() = %+v", f)
	}
	f, err = ParseFlags("tsoft", []string{"--go", "go"})
	if err != nil || f.Go != "go" || f.LogLevel != slog.LevelInfo {
		t.Errorf("a bare name of the Go command: %+v, %v", f, err)
	}
	opts := f.Options("tsoft", storage.Env{"HOME": "/h"})
	if opts.Program != "tsoft" || opts.GoPath != "go" || opts.Env["HOME"] != "/h" {
		t.Errorf("Options() = %+v", opts)
	}
	tests := []struct {
		args      []string
		wantRoute string
		usage     bool
	}{
		{[]string{"--nope"}, "Parse.FlagsInvalid", true},
		{[]string{"--state-dir"}, "Parse.FlagsInvalid", true},
		{[]string{"-h"}, "Parse.FlagsHelp", false},
		{[]string{"--help"}, "Parse.FlagsHelp", false},
		{[]string{"extra"}, "ParseFlags.FlagsUnexpectedArgument", true},
		{[]string{"--log-level", "loud"}, "Flags.Finish->ParseLevel.LogLevelInvalid", true},
	}
	for _, tt := range tests {
		_, err := ParseFlags("tsoft", tt.args)
		errtest.Route(t, err, tt.wantRoute)
		if IsUsageError(err) != tt.usage {
			t.Errorf("%q: IsUsageError = %v", tt.args, IsUsageError(err))
		}
	}
	if IsUsageError(nil) || IsUsageError(os.ErrNotExist) {
		t.Error("IsUsageError of another error")
	}
}

func TestFlagsDirWithoutAWorkingFolder(t *testing.T) {
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Getwd(); err == nil {
		t.Skip("this system still knows the working folder after it was removed (macOS does)")
	}
	_, err = ParseFlags("tsoft", []string{"--state-dir", "rel"})
	errtest.Route(t, err, "Flags.Finish.FlagsDirInvalid")
}

func TestUsageTexts(t *testing.T) {
	usage := FlagsUsage()
	for _, flag := range []string{"-state-dir", "-data-dir", "-bin-dir", "-go", "-log-level", "-version"} {
		if !strings.Contains(usage, flag) {
			t.Errorf("the usage has no %s:\n%s", flag, usage)
		}
	}
	if !strings.Contains(FoldersUsage(), "~/.local/state/soft") {
		t.Error("the folders are not described")
	}
}
