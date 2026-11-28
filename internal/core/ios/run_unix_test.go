//go:build linux || darwin

package ios_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// helperEnv makes the test binary act as a program of Xcode (TestMain): its value says how.
const helperEnv = "SOFT_IOS_TEST_HELPER"

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "":
		os.Exit(m.Run())
	case "print":
		_, _ = os.Stdout.WriteString(`{"devices":{}}` + strings.Repeat(" ", ios.MaxAnswerBytes))
		_, _ = os.Stderr.WriteString("starting\nevil \x1b[2J\x07\nlast\n")
		os.Exit(0)
	case "fail":
		_, _ = os.Stderr.WriteString("ERROR: The device is not available.\n")
		os.Exit(3)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(2)
}

func TestExec(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(how string, ctx context.Context, out ios.Output) ios.Result {
		e := ios.Exec{Environ: storage.Env{helperEnv: how}}
		return e.Run(ctx, ios.Command{Path: self, Args: []string{"-test.run=^$"}, Dir: t.TempDir()}, out)
	}
	var lines []string
	res := run("print", context.Background(), func(l string) { lines = append(lines, l) })
	if res.StartErr != nil || res.ExitErr != nil || res.ExitCode != 0 {
		t.Fatalf("print: %v, %v, %d", res.StartErr, res.ExitErr, res.ExitCode)
	}
	if len(res.Stdout) != ios.MaxAnswerBytes || !strings.HasPrefix(string(res.Stdout), `{"devices":{}}`) {
		t.Errorf("stdout of %d bytes", len(res.Stdout))
	}
	if len(lines) != 3 || lines[1] != "evil �[2J�" || !strings.HasSuffix(res.Tail, "\nlast") {
		t.Errorf("lines %q, tail %q", lines, res.Tail)
	}
	if res := run("fail", context.Background(), nil); res.ExitErr == nil || res.ExitCode != 3 || res.Tail != "ERROR: The device is not available." {
		t.Errorf("fail: %v, %d, %q", res.ExitErr, res.ExitCode, res.Tail)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if res := run("sleep", ctx, nil); res.ExitErr == nil || time.Since(start) > 10*time.Second {
		t.Errorf("sleep: %v after %v", res.ExitErr, time.Since(start))
	}
	if res := (ios.Exec{}).Run(context.Background(), ios.Command{Path: "/nonexistent/xcrun"}, nil); res.StartErr == nil {
		t.Error("a program that is not there started")
	}
}
