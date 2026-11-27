package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// closedWriter is an output stream that cannot be written to.
type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestRun(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		stdout    io.Writer
		wantOut   string
		wantRoute string
		wantMeta  map[string]any
		wantExit  int
	}{
		{name: "the version", args: []string{"--version"}, wantOut: program + " " + app.Version() + "\n"},
		{name: "an unknown flag", args: []string{"--nope"}, wantRoute: "run.TsoftUsage", wantMeta: map[string]any{"flag": "--nope"}, wantExit: 2},
		{name: "an unexpected argument", args: []string{"--version", "what"}, wantRoute: "run.TsoftUnexpectedArgument", wantMeta: map[string]any{"argument": "what"}, wantExit: 2},
		{name: "a closed output stream", args: []string{"--version"}, stdout: closedWriter{}, wantRoute: "run.TsoftWriteFailed", wantExit: 1},
		{name: "no flag", wantRoute: "run.TsoftNotBuilt", wantExit: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			stdout := tt.stdout
			if stdout == nil {
				stdout = &out
			}
			err := run(tt.args, stdout)
			if tt.wantRoute == "" {
				if err != nil {
					t.Fatalf("run(%q) failed: %v", tt.args, err)
				}
				if out.String() != tt.wantOut {
					t.Errorf("output = %q, want %q", out.String(), tt.wantOut)
				}
			} else {
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T: %v", err, err)
				}
				if !appErr.HasRoute(tt.wantRoute) {
					t.Errorf("route = %q, want %q", appErr.Route(), tt.wantRoute)
				}
				for key, want := range tt.wantMeta {
					if appErr.Metadata[key] != want {
						t.Errorf("metadata %q = %v, want %v", key, appErr.Metadata[key], want)
					}
				}
			}

			var stderr bytes.Buffer
			if got := realMain(tt.args, stdout, &stderr); got != tt.wantExit {
				t.Errorf("exit status = %d, want %d", got, tt.wantExit)
			}
			if (tt.wantExit != 0) != strings.HasPrefix(stderr.String(), program+": ") {
				t.Errorf("standard error = %q for exit status %d", stderr.String(), tt.wantExit)
			}
		})
	}
}

func TestRealMainWithoutStandardError(t *testing.T) {
	// A usage mistake that cannot be told is still a failure, with status 1.
	if got := realMain([]string{"--nope"}, io.Discard, closedWriter{}); got != 1 {
		t.Errorf("exit status = %d, want 1", got)
	}
}
