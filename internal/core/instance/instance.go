// Package instance keeps one gsoft at a time for a state folder (docs/SPEC.md §16.3, D17). The
// first gsoft listens on a Unix socket in Soft's runtime folder; a second one finds it there,
// asks it to show its window, and ends. A socket that nobody answers is a leftover of a gsoft
// that ended without closing it, and is replaced.
package instance

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors.
const (
	TagDirFailed      = "InstanceDirFailed"
	TagListenFailed   = "InstanceListenFailed"
	TagChmodFailed    = "InstanceChmodFailed"
	TagLeftoverFailed = "InstanceLeftoverFailed"
	TagAskCancelled   = "InstanceAskCancelled"
	TagDeadlineFailed = "InstanceDeadlineFailed"
	TagCloseFailed    = "InstanceCloseFailed"
)

// ErrRunning matches, with errors.Is, the error of Claim when another gsoft runs: it was asked
// to show its window.
var ErrRunning = &errors.Error{Tag: "InstanceRunning"}

// timeout bounds a conversation over the socket.
const timeout = 2 * time.Second

// The words of the conversation: the second gsoft says show, the first answers ok.
const (
	showWord = "show"
	okWord   = "ok"
)

// Instance is the claim of the one gsoft: it listens until Close.
type Instance struct {
	ln    net.Listener
	path  string
	shows chan struct{}
	wg    sync.WaitGroup
	once  sync.Once
}

// Claim makes this program the one gsoft of the socket at path: it listens there, in a folder of
// mode 0700 that it makes, with the socket at mode 0600. When another gsoft answers there, it is
// asked to show its window, and Claim returns an error that matches ErrRunning.
func Claim(ctx context.Context, path string) (*Instance, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, errors.NewErr(TagDirFailed, err).SetMetadata("dir", filepath.Dir(path))
	}
	for attempt := 0; ; attempt++ {
		answered, err := ask(ctx, path)
		if err != nil {
			return nil, err
		}
		if answered {
			return nil, errors.New("InstanceRunning", "another gsoft runs; it was asked to show its window", "socket", path)
		}
		if attempt > 0 {
			// Nobody answered twice: the socket is a leftover of a gsoft that ended.
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return nil, errors.NewErr(TagLeftoverFailed, err).SetMetadata("socket", path)
			}
		}
		ln, err := net.Listen("unix", path)
		if errors.Is(err, syscall.EADDRINUSE) && attempt == 0 {
			continue // a leftover, or a gsoft that started at the same moment: ask once more
		}
		if err != nil {
			return nil, errors.NewErr(TagListenFailed, err).SetMetadata("socket", path)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			_ = ln.Close() // the chmod's error is the one that matters
			return nil, errors.NewErr(TagChmodFailed, err).SetMetadata("socket", path)
		}
		i := &Instance{ln: ln, path: path, shows: make(chan struct{}, 1)}
		i.wg.Add(1)
		go i.serve()
		return i, nil
	}
}

// ask asks the gsoft at path to show its window. It says false when nobody answered there (no
// socket, or a leftover).
func ask(ctx context.Context, path string) (bool, error) {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		if ctx.Err() != nil {
			return false, errors.NewErr(TagAskCancelled, ctx.Err()).SetMetadata("socket", path)
		}
		return false, nil // nobody listens there
	}
	defer func() { _ = conn.Close() }() // the answer was read or not; nothing to lose
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return false, errors.NewErr(TagDeadlineFailed, err).SetMetadata("socket", path)
	}
	if _, err := conn.Write([]byte(showWord + "\n")); err != nil {
		return false, nil // it went away while we asked
	}
	answer, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && strings.TrimSpace(answer) == okWord, nil
}

// serve answers the gsofts that ask, until the listener is closed.
func (i *Instance) serve() {
	defer i.wg.Done()
	for {
		conn, err := i.ln.Accept()
		if err != nil {
			return // closed
		}
		i.answer(conn)
	}
}

// answer reads what a second gsoft says and answers it.
func (i *Instance) answer(conn net.Conn) {
	defer func() { _ = conn.Close() }() // the conversation is over either way
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return
	}
	line, err := bufio.NewReader(io.LimitReader(conn, 64)).ReadString('\n') // one short word
	if err != nil || strings.TrimSpace(line) != showWord {
		return
	}
	select {
	case i.shows <- struct{}{}:
	default: // a show is waiting already
	}
	_, _ = conn.Write([]byte(okWord + "\n")) // a second gsoft that went away loses nothing
}

// Shows receives a value each time a second gsoft asks this one to show its window.
func (i *Instance) Shows() <-chan struct{} {
	return i.shows
}

// Close stops listening and removes the socket.
func (i *Instance) Close() error {
	var err error
	i.once.Do(func() {
		if cerr := i.ln.Close(); cerr != nil {
			err = errors.NewErr(TagCloseFailed, cerr).SetMetadata("socket", i.path)
		}
		i.wg.Wait()
	})
	return err
}
