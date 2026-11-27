package main

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestReadKeyLine(t *testing.T) {
	for in, want := range map[string]string{
		"sk-ant-key\n":                           "sk-ant-key",
		"  sk-ant-key \r\n":                      "sk-ant-key",
		"sk-ant-key":                             "sk-ant-key",
		"first\nsecond\n":                        "first",
		"":                                       "",
		strings.Repeat("k", maxKeyLine-1) + "\n": strings.Repeat("k", maxKeyLine-1),
	} {
		got, err := readKeyLine(strings.NewReader(in))
		if err != nil || got != want {
			t.Errorf("readKeyLine(%.20q) = %.20q, %v; want %.20q", in, got, err, want)
		}
	}
	_, err := readKeyLine(strings.NewReader(strings.Repeat("k", maxKeyLine+1)))
	errtest.Route(t, err, "readKeyLine.SoftKeyTooLong")
}

func TestStdinKeyFromAPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := io.WriteString(w, "sk-ant-piped\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var prompt strings.Builder
	got, err := stdinKey(r)(&prompt)
	if err != nil || got != "sk-ant-piped" {
		t.Fatalf("stdinKey = %q, %v", got, err)
	}
	if prompt.Len() != 0 {
		t.Errorf("a pipe was asked for the key: %q", prompt.String())
	}
}

func TestStdinKeyFromAClosedFile(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = stdinKey(r)(io.Discard)
	errtest.Route(t, err, "readKeyLine.SoftKeyReadFailed")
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
