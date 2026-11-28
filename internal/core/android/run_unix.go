//go:build linux || darwin

package android

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// waitDelay is how long a killed program's output is waited for: a program it started (adb's
// server) may hold the pipes open.
const waitDelay = 5 * time.Second

// Exec is the Runner that starts the programs, each in its own process group, with an
// environment Soft gives.
type Exec struct {
	// Environ is the environment the programs run with.
	Environ storage.Env
}

// Run starts the command. Each line it prints on standard error goes, made safe and cut, to out
// and to the tail; standard output is collected, at most MaxAnswerBytes. When ctx ends, the whole
// group is killed.
func (e Exec) Run(ctx context.Context, c Command, out Output) Result {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = e.Environ.List()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = waitDelay
	stdout := &limitedBuffer{max: MaxAnswerBytes}
	cmd.Stdout = stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return Result{StartErr: err}
	}
	if err := cmd.Start(); err != nil {
		return Result{StartErr: err}
	}
	var tail TailBuffer
	ReadLines(stderr, func(line string) {
		tail.Add(line)
		if out != nil {
			out(line)
		}
	})
	waitErr := cmd.Wait()
	return Result{Stdout: stdout.Bytes(), Tail: tail.String(), ExitErr: waitErr}
}

// ReadLines reads r to its end and gives each line, made safe and cut at MaxLineBytes, to fn. The
// rest of a longer line is dropped.
func ReadLines(r io.Reader, fn func(string)) {
	br := bufio.NewReaderSize(r, MaxLineBytes)
	for {
		line, isPrefix, err := br.ReadLine()
		if len(line) > 0 || (err == nil && !isPrefix) {
			fn(sanitize.Display(string(line), MaxLineBytes))
		}
		for isPrefix && err == nil {
			_, isPrefix, err = br.ReadLine()
		}
		if err != nil {
			return
		}
	}
}

// TailBuffer keeps the last lines given to it, up to MaxTailBytes.
type TailBuffer struct {
	lines []string
	size  int
}

// Add keeps a line, dropping the oldest ones that no longer fit.
func (b *TailBuffer) Add(line string) {
	b.lines = append(b.lines, line)
	b.size += len(line) + 1
	for b.size > MaxTailBytes && len(b.lines) > 1 {
		b.size -= len(b.lines[0]) + 1
		b.lines = b.lines[1:]
	}
}

// String returns the kept lines, one per line.
func (b *TailBuffer) String() string {
	return strings.Join(b.lines, "\n")
}

// limitedBuffer is a buffer that keeps at most max bytes and drops the rest. The buffer is a
// field, not embedded: an embedded bytes.Buffer would give it ReadFrom, which io.Copy (and so
// os/exec) calls in place of Write, past the limit.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

// Bytes returns what was kept.
func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }
