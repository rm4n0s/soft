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
	"github.com/rm4n0s/soft/internal/core/instance"
	"github.com/rm4n0s/soft/internal/gui"
)

// closedWriter is an output stream that cannot be written to.
type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// fakeApp is the fake application with a closing and an autostart that a test can fail.
type fakeApp struct {
	*apptest.Fake
	closeErr, autostartErr error
	closed, autostart      bool
	log                    bytes.Buffer
}

func (f *fakeApp) Logger() *slog.Logger { return slog.New(slog.NewTextHandler(&f.log, nil)) }

func (f *fakeApp) EnsureAutostart(context.Context) error {
	f.autostart = true
	return f.autostartErr
}

func (f *fakeApp) Close() error {
	f.closed = true
	return f.closeErr
}

// fakeClaim is a claim of the one gsoft.
type fakeClaim struct {
	shows    chan struct{}
	closeErr error
	closed   bool
}

func (c *fakeClaim) Shows() <-chan struct{} { return c.shows }

func (c *fakeClaim) Close() error {
	c.closed = true
	return c.closeErr
}

func TestRun(t *testing.T) {
	tests := []struct {
		name                                string
		args                                []string
		stdout                              io.Writer
		openErr, claimErr, runErr, closeErr error
		claimCloseErr, autostartErr         error
		wantOut                             string
		wantRun, wantBackground             bool
		route                               []string
		wantMeta                            map[string]any
		wantExit                            int
	}{
		{name: "the window", wantRun: true},
		{name: "in the background", args: []string{"--background"}, wantRun: true, wantBackground: true},
		{name: "the folders", args: []string{"--state-dir", "/s", "--bin-dir=/b"}, wantRun: true},
		{name: "the version", args: []string{"--version"}, wantOut: program + " " + app.Version() + "\n"},
		{name: "help", args: []string{"--help"}, route: []string{"run->parseFlags->Parse." + app.TagFlagsHelp}},
		{name: "an unknown flag", args: []string{"--nope"}, route: []string{"run->parseFlags->Parse." + app.TagFlagsInvalid}, wantExit: 2},
		{
			name: "an unexpected argument", args: []string{"what"}, route: []string{"run->parseFlags." + tagGsoftUnexpectedArgument},
			wantMeta: map[string]any{"argument": "what"}, wantExit: 2,
		},
		{name: "a wrong log level", args: []string{"--log-level", "loud"}, route: []string{"run->parseFlags->Flags.Finish"}, wantExit: 2},
		{name: "a closed output stream", args: []string{"--version"}, stdout: closedWriter{}, route: []string{"run." + tagGsoftWriteFailed}, wantExit: 1},
		{name: "the application does not open", openErr: errors.New("TestOpenFailed", "no"), route: []string{"TestRun", "TestOpenFailed"}, wantExit: 1},
		{
			name: "another gsoft runs", claimErr: errors.New("InstanceRunning", "it runs"),
			route: []string{"TestRun", "InstanceRunning"}, wantExit: 0,
		},
		{name: "the socket cannot be claimed", claimErr: errors.New("TestClaimFailed", "no"), route: []string{"TestRun", "TestClaimFailed"}, wantExit: 1},
		{name: "the window fails", runErr: errors.New("TestRunFailed", "no"), wantRun: true, route: []string{"TestRun", "TestRunFailed"}, wantExit: 1},
		{name: "the application does not close", closeErr: errors.New("TestCloseFailed", "no"), wantRun: true, route: []string{"TestRun", "TestCloseFailed"}, wantExit: 1},
		{name: "the claim does not close", claimCloseErr: errors.New("TestClaimCloseFailed", "no"), wantRun: true, route: []string{"TestRun", "TestClaimCloseFailed"}, wantExit: 1},
		{name: "the autostart entry fails", autostartErr: errors.New("TestAutostartFailed", "no"), wantRun: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, viaMain := range []bool{false, true} {
				var out, stderr bytes.Buffer
				stdout := tt.stdout
				if stdout == nil {
					stdout = &out
				}
				fake := &fakeApp{Fake: apptest.NewFake(apptest.Programs()), closeErr: tt.closeErr, autostartErr: tt.autostartErr}
				one := &fakeClaim{shows: make(chan struct{}), closeErr: tt.claimCloseErr}
				var opened app.Options
				open := func(ctx context.Context, opts app.Options) (application, error) {
					opened = opts
					if tt.openErr != nil {
						return nil, tt.openErr
					}
					return fake, nil
				}
				var claimed string
				claimOne := func(ctx context.Context, path string) (claim, error) {
					claimed = path
					if tt.claimErr != nil {
						return nil, tt.claimErr
					}
					return one, nil
				}
				ran := false
				runGUI := func(ctx context.Context, a gui.Application, opts gui.RunOptions) error {
					ran = true
					if a != fake || opts.Logger == nil || opts.Background != tt.wantBackground || opts.Shows != one.Shows() {
						t.Errorf("the UI ran over %v with %+v", a, opts)
					}
					return tt.runErr
				}
				env := []string{"HOME=/home/user"}
				if viaMain {
					if got := realMain(tt.args, env, stdout, &stderr, open, claimOne, runGUI); got != tt.wantExit {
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
				err := run(context.Background(), tt.args, map[string]string{"HOME": "/home/user"}, stdout, open, claimOne, runGUI)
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
				if ran && (!fake.closed || !one.closed || !fake.autostart || opened.Program != program || claimed != fake.Dirs().InstanceSocket()) {
					t.Errorf("closed %v, claim closed %v, autostart %v, opened %+v, claimed %q", fake.closed, one.closed, fake.autostart, opened, claimed)
				}
				if tt.autostartErr != nil && !strings.Contains(fake.log.String(), "autostart") {
					t.Errorf("the autostart failure was not logged: %q", fake.log.String())
				}
				if tt.name == "the folders" && (opened.Dirs.StateDir != "/s" || opened.Dirs.BinDir != "/b") {
					t.Errorf("folders = %+v", opened.Dirs)
				}
			}
		})
	}
}

func TestASecondGsoftShowsTheFirst(t *testing.T) {
	// With the real claim: the first gsoft's window is asked to show, the second ends with 0.
	fake := &fakeApp{Fake: apptest.NewFake(nil)}
	dir := t.TempDir()
	open := func(context.Context, app.Options) (application, error) { return fake, nil }
	first, err := instance.Claim(context.Background(), dir+"/gsoft.sock")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	claimOne := func(ctx context.Context, path string) (claim, error) { return claimInstance(ctx, dir+"/gsoft.sock") }
	runGUI := func(context.Context, gui.Application, gui.RunOptions) error {
		t.Error("the second gsoft opened a window")
		return nil
	}
	if got := realMain(nil, nil, io.Discard, io.Discard, open, claimOne, runGUI); got != 0 {
		t.Errorf("exit status = %d, want 0", got)
	}
	<-first.Shows()
}

func TestHelpIsPrinted(t *testing.T) {
	var out bytes.Buffer
	if got := realMain([]string{"-h"}, nil, &out, io.Discard, nil, nil, nil); got != 0 {
		t.Errorf("exit status = %d, want 0", got)
	}
	for _, want := range []string{"Usage: gsoft [flags]", "-state-dir", "-background", "SOFT_STATE_DIR"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help = %q, without %q", out.String(), want)
		}
	}
	if got := realMain([]string{"-h"}, nil, closedWriter{}, io.Discard, nil, nil, nil); got != 1 {
		t.Errorf("exit status with a closed output = %d, want 1", got)
	}
}

func TestRealMainWithoutStandardError(t *testing.T) {
	if got := realMain([]string{"--nope"}, nil, io.Discard, closedWriter{}, nil, nil, nil); got != 1 {
		t.Errorf("exit status = %d, want 1", got)
	}
}
