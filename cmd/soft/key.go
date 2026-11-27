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

// The Tags of reading the key.
const (
	tagKeyReadFailed = "SoftKeyReadFailed"
	tagKeyEchoFailed = "SoftKeyEchoFailed"
	tagKeyTooLong    = "SoftKeyTooLong"
	tagKeyAskFailed  = "SoftKeyAskFailed"
)

// maxKeyLine is the longest line soft key set reads; a key is shorter (keyring.MaxKeyRunes).
const maxKeyLine = 4096

// keyInput reads the key that soft key set stores; on a terminal it first asks on prompt.
type keyInput func(prompt io.Writer) (string, error)

// stdinKey reads the key from f, standard input: on a terminal without echo, after asking for it;
// otherwise (a pipe, a file) the first line.
func stdinKey(f *os.File) keyInput {
	return func(prompt io.Writer) (string, error) {
		fd := int(f.Fd())
		old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
		if err != nil {
			return readKeyLine(f) // not a terminal
		}
		if _, err := io.WriteString(prompt, "Claude API key (it is not shown): "); err != nil {
			return "", errors.NewErr(tagKeyAskFailed, err)
		}
		quiet := *old
		quiet.Lflag &^= unix.ECHO
		if err := unix.IoctlSetTermios(fd, unix.TCSETS, &quiet); err != nil {
			return "", errors.NewErr(tagKeyEchoFailed, err)
		}
		defer func() {
			// The terminal gets its echo back whatever happened; there is nothing to do if not.
			_ = unix.IoctlSetTermios(fd, unix.TCSETS, old)
			_, _ = io.WriteString(prompt, "\n")
		}()
		return readKeyLine(f)
	}
}

// readKeyLine reads one line of at most maxKeyLine bytes and trims the spaces around it.
func readKeyLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(r, maxKeyLine+1)).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", errors.NewErr(tagKeyReadFailed, err)
	}
	if len(line) > maxKeyLine {
		return "", errors.New(tagKeyTooLong, "the line is longer than any key")
	}
	return strings.TrimSpace(line), nil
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
		key, err := c.readKey(c.stderr)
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
