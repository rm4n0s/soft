package tui

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// failingReader is an input that fails.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// slowReader gives its text, then blocks until the test ends.
type slowReader struct {
	text []byte
	done chan struct{}
}

func (r *slowReader) Read(p []byte) (int, error) {
	if len(r.text) > 0 {
		n := copy(p, r.text)
		r.text = r.text[n:]
		return n, nil
	}
	<-r.done
	return 0, io.EOF
}

func TestRunQuitsWithQ(t *testing.T) {
	var out bytes.Buffer
	in := &slowReader{text: []byte("jq"), done: make(chan struct{})}
	defer close(in.done)
	fake := apptest.NewFake(apptest.Programs())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := Run(ctx, fake, RunOptions{Env: map[string]string{"TERM": "xterm-256color"}, Input: in, Output: &out, Width: 80, Height: 20})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if ctx.Err() != nil {
		t.Fatal("Run ended with the timeout, not with q")
	}
	if !strings.Contains(out.String(), "\x1b[?1049h") || !strings.Contains(out.String(), "Soft") {
		t.Errorf("output = %q", out.String())
	}
}

func TestRunEndsWithItsContext(t *testing.T) {
	in := &slowReader{done: make(chan struct{})}
	defer close(in.done)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	err := Run(ctx, apptest.NewFake(nil), RunOptions{Input: in, Output: io.Discard, Width: 80, Height: 20})
	if err != nil {
		t.Errorf("Run() = %v after its context was cancelled", err)
	}
}

func TestRunFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := Run(ctx, apptest.NewFake(nil), RunOptions{Input: failingReader{}, Output: io.Discard, Width: 80, Height: 20})
	errtest.Route(t, err, "TestRunFails->Run."+TagRunFailed)
}
