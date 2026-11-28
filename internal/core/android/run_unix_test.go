//go:build linux || darwin

package android_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// helperEnv makes the test binary act as a program of the SDK (TestMain): its value says how.
const helperEnv = "SOFT_ANDROID_TEST_HELPER"

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "":
		os.Exit(m.Run())
	case "print":
		_, _ = os.Stdout.WriteString("List of devices attached\n" + strings.Repeat("x", android.MaxAnswerBytes) + "\n")
		_, _ = os.Stderr.WriteString("starting\nevil \x1b[2J\x07\n" + strings.Repeat("y", android.MaxLineBytes+10) + "\nlast\n")
		os.Exit(0)
	case "fail":
		_, _ = os.Stderr.WriteString("error: no devices/emulators found\n")
		os.Exit(1)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(2)
}

// self returns the test binary's path.
func self(t *testing.T) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExec(t *testing.T) {
	ctx := context.Background()
	run := func(how string, ctx context.Context, out android.Output) android.Result {
		e := android.Exec{Environ: storage.Env{helperEnv: how}}
		return e.Run(ctx, android.Command{Path: self(t), Args: []string{"-test.run=^$"}, Dir: t.TempDir()}, out)
	}
	var lines []string
	res := run("print", ctx, func(l string) { lines = append(lines, l) })
	if res.StartErr != nil || res.ExitErr != nil {
		t.Fatalf("print: %v, %v", res.StartErr, res.ExitErr)
	}
	if len(res.Stdout) != android.MaxAnswerBytes || !strings.HasPrefix(string(res.Stdout), "List of devices attached\n") {
		t.Errorf("stdout of %d bytes", len(res.Stdout))
	}
	if len(lines) != 4 || lines[0] != "starting" || lines[1] != "evil \ufffd[2J\ufffd" || len(lines[2]) > android.MaxLineBytes || lines[3] != "last" {
		t.Errorf("lines %q", lines)
	}
	if !strings.HasSuffix(res.Tail, "\nlast") {
		t.Errorf("tail %q", res.Tail)
	}
	if res := run("fail", ctx, nil); res.ExitErr == nil || res.Tail != "error: no devices/emulators found" {
		t.Errorf("fail: %v, %q", res.ExitErr, res.Tail)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if res := run("sleep", ctx, nil); res.ExitErr == nil || time.Since(start) > 10*time.Second {
		t.Errorf("sleep: %v after %v", res.ExitErr, time.Since(start))
	}
	e := android.Exec{}
	if res := e.Run(context.Background(), android.Command{Path: "/nonexistent/adb"}, nil); res.StartErr == nil {
		t.Error("a program that is not there started")
	}
}

func TestTailBuffer(t *testing.T) {
	var b android.TailBuffer
	line := strings.Repeat("z", 1000)
	for range 40 {
		b.Add(line)
	}
	if n := len(b.String()); n > android.MaxTailBytes {
		t.Errorf("a tail of %d bytes", n)
	}
}
