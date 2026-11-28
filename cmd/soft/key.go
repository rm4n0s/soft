package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"

	"github.com/rm4n0s/errors"
	"golang.org/x/sys/unix"
)

// The Tags of reading standard input.
const (
	tagKeyReadFailed = "SoftKeyReadFailed"
	tagKeyEchoFailed = "SoftKeyEchoFailed"
	tagKeyTooLong    = "SoftKeyTooLong"
	tagKeyAskFailed  = "SoftKeyAskFailed"
)

// maxKeyLine is the longest line soft reads from standard input; a key is shorter
// (keyring.MaxKeyRunes).
const maxKeyLine = 4096

// input is standard input: the key that soft key set stores, and the answers to questions.
type input interface {
	// Terminal says whether it is a terminal, on which a person can answer.
	Terminal() bool
	// Line reads one line. On a terminal it first writes question to prompt, and with secret
	// it does not echo what is typed; otherwise it only reads.
	Line(prompt io.Writer, question string, secret bool) (string, error)
}

// stdin is standard input of the process.
type stdin struct {
	f *os.File
	// r reads f, kept from one line to the next.
	r *bufio.Reader
}

// newStdin returns standard input over f.
func newStdin(f *os.File) *stdin {
	return &stdin{f: f, r: bufio.NewReader(io.LimitReader(f, 1<<20))}
}

// Terminal says whether standard input is a terminal.
func (s *stdin) Terminal() bool {
	_, err := unix.IoctlGetTermios(int(s.f.Fd()), ioctlGetTermios)
	return err == nil
}

// Line reads one line of standard input, asking first on a terminal.
func (s *stdin) Line(prompt io.Writer, question string, secret bool) (string, error) {
	fd := int(s.f.Fd())
	old, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return readLine(s.r) // not a terminal
	}
	if _, err := io.WriteString(prompt, question); err != nil {
		return "", errors.NewErr(tagKeyAskFailed, err)
	}
	if secret {
		quiet := *old
		quiet.Lflag &^= unix.ECHO
		if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &quiet); err != nil {
			return "", errors.NewErr(tagKeyEchoFailed, err)
		}
		defer func() {
			// The terminal gets its echo back whatever happened; there is nothing to do if not.
			_ = unix.IoctlSetTermios(fd, ioctlSetTermios, old)
			_, _ = io.WriteString(prompt, "\n")
		}()
	}
	return readLine(s.r)
}

// readLine reads one line of at most maxKeyLine bytes and trims the spaces around it.
func readLine(r *bufio.Reader) (string, error) {
	var line []byte
	for {
		part, isPrefix, err := r.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.NewErr(tagKeyReadFailed, err)
		}
		line = append(line, part...)
		if len(line) > maxKeyLine {
			return "", errors.New(tagKeyTooLong, "the line is longer than any key or answer")
		}
		if !isPrefix {
			break
		}
	}
	return strings.TrimSpace(string(line)), nil
}

// key runs soft key: no argument says whether a key is stored, set stores one, remove removes it.
// The key is never printed.
func (c *cli) key(ctx context.Context, a application, args []string) error {
	action := ""
	if len(args) == 1 {
		action = args[0]
	}
	switch action {
	case "set":
		key, err := c.in.Line(c.stderr, "Claude API key (it is not shown): ", true)
		if err != nil {
			return err
		}
		if err := a.SetKey(ctx, key); err != nil {
			return err
		}
		c.printf("The key is stored in the keyring.\n")
	case "remove":
		removed, err := a.RemoveKey(ctx)
		if err != nil {
			return err
		}
		if removed {
			c.printf("The key was removed from the keyring.\n")
		} else {
			c.printf("No key was stored in the keyring.\n")
		}
	default:
		stored, err := a.KeyStatus(ctx)
		if err != nil {
			return err
		}
		if stored {
			c.printf("A Claude API key is stored in the keyring.\n")
		} else {
			c.printf("No Claude API key is stored in the keyring. Store one with: soft key set\n")
		}
	}
	return nil
}
