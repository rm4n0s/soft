//go:build linux || darwin

package gotool

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"syscall"
	"time"

	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// waitDelay is how long a killed command's output is waited for: a program it started may hold
// the pipes open.
const waitDelay = 5 * time.Second

// run starts the Go command with args in its own process group, in the work folder, with the
// tool's environment and extra variables. Each line it prints on standard error goes, made safe
// and cut, to out and to the tail; standard output is collected. When ctx ends, the whole group
// is killed: the Go command starts compilers and a linker.
func (t Tool) run(ctx context.Context, extra storage.Env, out Output, args ...string) result {
	return t.runMax(ctx, extra, out, maxAnswerBytes, args...)
}

// runMax is run with a bound of its own on standard output.
func (t Tool) runMax(ctx context.Context, extra storage.Env, out Output, maxStdout int, args ...string) result {
	cmd := exec.CommandContext(ctx, t.Path, args...)
	cmd.Dir = t.WorkDir
	cmd.Env = t.Environ.With(extra).List()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = waitDelay
	stdout := &limitedBuffer{max: maxStdout}
	cmd.Stdout = stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return result{startErr: err}
	}
	if err := cmd.Start(); err != nil {
		return result{startErr: err}
	}
	var tail tailBuffer
	readLines(stderr, func(line string) {
		tail.add(line)
		if out != nil {
			out(line)
		}
	})
	waitErr := cmd.Wait()
	return result{stdout: stdout.Bytes(), tail: tail.String(), exitErr: waitErr}
}

// readLines reads r to its end and gives each line, made safe and cut at MaxLineBytes, to fn.
// The rest of a longer line is dropped.
func readLines(r io.Reader, fn func(string)) {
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
