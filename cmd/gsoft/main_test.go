package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/gui"
)

// closedWriter is an output stream that cannot be written to.
type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// fakeApp is the fake application with a closing that a test can fail.
type fakeApp struct {
	*apptest.Fake
	closeErr error
	closed   bool
}

func (f *fakeApp) Logger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func (f *fakeApp) Close() error {
	f.closed = true
	return f.closeErr
}

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		stdout   io.Writer
		openErr  error
		runErr   error
		closeErr error
		wantOut  string
		wantRun  bool
		route    []string
		wantMeta map[string]any
		wantExit int
	}{
		{name: "the UI", wantRun: true},
		{name: "the UI with the folders", args: []string{"--state-dir", "/s", "--bin-dir=/b"}, wantRun: true},
		{name: "the version", args: []string{"--version"}, wantOut: program + " " + app.Version() + "\n"},
		{name: "help", args: []string{"--help"}, route: []string{"run->ParseFlags->Parse." + app.TagFlagsHelp}},
		{name: "an unknown flag", args: []string{"--nope"}, route: []string{"run->ParseFlags->Parse." + app.TagFlagsInvalid}, wantExit: 2},
		{
			name: "an unexpected argument", args: []string{"what"}, route: []string{"run->ParseFlags." + app.TagFlagsUnexpectedArgument},
			wantMeta: map[string]any{"argument": "what"}, wantExit: 2,
		},
		{name: "a closed output stream", args: []string{"--version"}, stdout: closedWriter{}, route: []string{"run." + tagGsoftWriteFailed}, wantExit: 1},
		{
			name: "the application does not open", openErr: errors.New("TestOpenFailed", "no"),
			route: []string{"TestRun", "TestOpenFailed"}, wantExit: 1,
		},
		{
			name: "the UI fails", runErr: errors.New("TestRunFailed", "no"), wantRun: true,
			route: []string{"TestRun", "TestRunFailed"}, wantExit: 1,
		},
		{
			name: "the application does not close", closeErr: errors.New("TestCloseFailed", "no"), wantRun: true,
			route: []string{"TestRun", "TestCloseFailed"}, wantExit: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, viaMain := range []bool{false, true} {
				var out, stderr bytes.Buffer
				stdout := tt.stdout
				if stdout == nil {
					stdout = &out
				}
				fake := &fakeApp{Fake: apptest.NewFake(apptest.Programs()), closeErr: tt.closeErr}
				var opened app.Options
				open := func(ctx context.Context, opts app.Options) (application, error) {
					opened = opts
					if tt.openErr != nil {
						return nil, tt.openErr
					}
					return fake, nil
				}
				ran := false
				runGUI := func(ctx context.Context, a gui.Application, opts gui.RunOptions) error {
					ran = true
					if a != fake || opts.Logger == nil {
						t.Errorf("the UI ran over %v with %+v", a, opts)
					}
					return tt.runErr
				}
				env := []string{"NO_COLOR=1", "HOME=/home/user"}
				if viaMain {
					if got := realMain(tt.args, env, stdout, &stderr, open, runGUI); got != tt.wantExit {
						t.Errorf("exit status = %d, want %d", got, tt.wantExit)
					}
					if (tt.wantExit != 0) != strings.HasPrefix(stderr.String(), program+": ") {
						t.Errorf("standard error = %q for exit status %d", stderr.String(), tt.wantExit)
					}
					if (tt.wantExit == 2) != strings.Contains(stderr.String(), "Usage: gsoft") {
						t.Errorf("standard error = %q for exit status %d", stderr.String(), tt.wantExit)
					}
					continue
				}
				err := run(context.Background(), tt.args, map[string]string{"NO_COLOR": "1", "HOME": "/home/user"}, stdout, open, runGUI)
				if len(tt.route) == 0 {
					if err != nil {
						t.Fatalf("run(%q) failed: %v", tt.args, err)
					}
					if out.String() != tt.wantOut {
						t.Errorf("output = %q, want %q", out.String(), tt.wantOut)
					}
				} else {
					meta := errtest.Route(t, err, tt.route...)
					for key, want := range tt.wantMeta {
						if meta[key] != want {
							t.Errorf("metadata %q = %v, want %v", key, meta[key], want)
						}
					}
				}
				if ran != tt.wantRun {
					t.Errorf("the UI ran: %v, want %v", ran, tt.wantRun)
				}
				if ran && (!fake.closed || opened.Program != program || opened.Env["HOME"] != "/home/user") {
					t.Errorf("closed %v, opened with %+v", fake.closed, opened)
				}
				if tt.name == "the UI with the folders" && (opened.Dirs.StateDir != "/s" || opened.Dirs.BinDir != "/b") {
					t.Errorf("folders = %+v", opened.Dirs)
				}
			}
		})
	}
}

func TestHelpIsPrinted(t *testing.T) {
	var out bytes.Buffer
	if got := realMain([]string{"-h"}, nil, &out, io.Discard, nil, nil); got != 0 {
		t.Errorf("exit status = %d, want 0", got)
	}
	for _, want := range []string{"Usage: gsoft [flags]", "-state-dir", "SOFT_STATE_DIR"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help = %q, without %q", out.String(), want)
		}
	}
	if got := realMain([]string{"-h"}, nil, closedWriter{}, io.Discard, nil, nil); got != 1 {
		t.Errorf("exit status with a closed output = %d, want 1", got)
	}
}

func TestRealMainWithoutStandardError(t *testing.T) {
	// A usage mistake that cannot be told is still a failure, with status 1.
	if got := realMain([]string{"--nope"}, nil, io.Discard, closedWriter{}, nil, nil); got != 1 {
		t.Errorf("exit status = %d, want 1", got)
	}
}
