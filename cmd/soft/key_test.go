package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestReadLine(t *testing.T) {
	for in, want := range map[string]string{
		"sk-ant-key\n":                           "sk-ant-key",
		"  sk-ant-key \r\n":                      "sk-ant-key",
		"sk-ant-key":                             "sk-ant-key",
		"first\nsecond\n":                        "first",
		"":                                       "",
		strings.Repeat("k", maxKeyLine-1) + "\n": strings.Repeat("k", maxKeyLine-1),
	} {
		got, err := readLine(bufio.NewReaderSize(strings.NewReader(in), 16))
		if err != nil || got != want {
			t.Errorf("readLine(%.20q) = %.20q, %v; want %.20q", in, got, err, want)
		}
	}
	_, err := readLine(bufio.NewReaderSize(strings.NewReader(strings.Repeat("k", maxKeyLine+1)), 16))
	errtest.Route(t, err, "readLine.SoftKeyTooLong")
}

// pipe returns the reading end of a pipe into which text was written.
func pipe(t *testing.T, text string) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if _, err := io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStdinFromAPipe(t *testing.T) {
	in := newStdin(pipe(t, "sk-ant-piped\nyes\n"))
	if in.Terminal() {
		t.Error("a pipe is a terminal")
	}
	var prompt strings.Builder
	for _, want := range []string{"sk-ant-piped", "yes", ""} {
		got, err := in.Line(&prompt, "Question? ", true)
		if err != nil || got != want {
			t.Fatalf("Line() = %q, %v; want %q", got, err, want)
		}
	}
	if prompt.Len() != 0 {
		t.Errorf("a pipe was asked: %q", prompt.String())
	}
}

func TestStdinFromAClosedFile(t *testing.T) {
	r := pipe(t, "")
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := newStdin(r).Line(io.Discard, "Question? ", false)
	errtest.Route(t, err, "stdin.Line->readLine.SoftKeyReadFailed")
}

func TestTheKeyIsNeverPrinted(t *testing.T) {
	const key = "sk-ant-api03-secret"
	for _, args := range [][]string{{"key", "set"}, {"key"}, {"key", "remove"}} {
		f := &fakeApp{typed: key, keyStored: true}
		stdout, stderr, status := runOver(t, f, args...)
		if status != 0 || strings.Contains(stdout+stderr, key) || strings.Contains(strings.Join(f.calls, " "), key) {
			t.Errorf("soft %v: status %d\n%s%s", args, status, stdout, stderr)
		}
	}
}

func TestKeyActionUnknown(t *testing.T) {
	open := func(context.Context, app.Options) (application, error) { return &fakeApp{}, nil }
	err := run(context.Background(), []string{"key", "show"}, nil, nil, io.Discard, io.Discard, open)
	errtest.Route(t, err, "run.SoftKeyActionUnknown")
}

func TestReviewWithoutATerminal(t *testing.T) {
	open := func(context.Context, app.Options) (application, error) { return &fakeApp{}, nil }
	err := run(context.Background(), []string{"review", "app"}, nil, &fakeInput{}, io.Discard, io.Discard, open)
	errtest.Route(t, err, "run->cli.command->cli.ask->fakeApp.Review->cli.confirm.func1.ClaudeNotConfirmed")
}
