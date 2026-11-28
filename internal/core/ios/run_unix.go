//go:build linux || darwin

package ios

import (
	"bytes"
	"context"
	"os/exec"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// waitDelay is how long a killed program's output is waited for: a program it started may hold
// the pipes open.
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
	var tail android.TailBuffer
	android.ReadLines(stderr, func(line string) {
		tail.Add(line)
		if out != nil {
			out(line)
		}
	})
	res := Result{ExitErr: cmd.Wait(), Stdout: stdout.Bytes(), Tail: tail.String()}
	var exitErr *exec.ExitError
	if errors.As(res.ExitErr, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
	}
	return res
}

// limitedBuffer is a buffer that keeps at most max bytes and drops the rest. The buffer is a
// field, not embedded, so that io.Copy calls Write and never ReadFrom, past the limit.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// Bytes returns what was kept.
func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }
