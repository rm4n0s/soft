package instance

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// socketPath returns a socket path under a short temporary folder: a socket's path is at most
// 108 bytes.
func socketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "soft-inst")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "run", "gsoft.sock")
}

// claim claims path and closes the claim at the end of the test.
func claim(t *testing.T, path string) *Instance {
	t.Helper()
	i, err := Claim(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := i.Close(); err != nil {
			t.Error(err)
		}
	})
	return i
}

func TestTheFirstClaimsAndTheSecondAsksIt(t *testing.T) {
	path := socketPath(t)
	first := claim(t, path)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("socket mode %v, %v", info.Mode(), err)
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil || dir.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v, %v", dir.Mode(), err)
	}
	for n := 0; n < 2; n++ {
		_, err := Claim(context.Background(), path)
		if !errors.Is(err, ErrRunning) {
			t.Fatalf("second Claim() = %v, want ErrRunning", err)
		}
		errtest.Route(t, err, "Claim.InstanceRunning")
		select {
		case <-first.Shows():
		case <-time.After(5 * time.Second):
			t.Fatal("the first gsoft was not asked to show its window")
		}
	}
}

func TestShowsWaitForTheWindow(t *testing.T) {
	path := socketPath(t)
	first := claim(t, path)
	for n := 0; n < 3; n++ { // three asks before the window reads one: one show waits
		if _, err := Claim(context.Background(), path); !errors.Is(err, ErrRunning) {
			t.Fatal(err)
		}
	}
	<-first.Shows()
	select {
	case <-first.Shows():
		t.Error("more than one show waited")
	default:
	}
}

func TestALeftoverSocketIsReplaced(t *testing.T) {
	path := socketPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := ln.Close(); err != nil { // a gsoft that ended without removing its socket
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the leftover is not there: %v", err)
	}
	claim(t, path)
}

func TestASocketThatSaysSomethingElseIsReplaced(t *testing.T) {
	path := socketPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path) // something that answers nonsense
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("what?\n"))
			_ = c.Close()
		}
	}()
	defer func() { _ = ln.Close() }()
	// It does not answer as a gsoft does: it is no gsoft, and its place is taken.
	i := claim(t, path)
	if _, err := Claim(context.Background(), path); !errors.Is(err, ErrRunning) {
		t.Errorf("a third Claim() = %v, want ErrRunning", err)
	}
	<-i.Shows()
}

func TestCloseRemovesTheSocket(t *testing.T) {
	path := socketPath(t)
	i, err := Claim(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := i.Close(); err != nil {
		t.Fatal(err)
	}
	if err := i.Close(); err != nil {
		t.Errorf("a second Close() = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the socket is still there: %v", err)
	}
	claim(t, path) // and the place is free
}

func TestAWrongWordIsNotAShow(t *testing.T) {
	path := socketPath(t)
	first := claim(t, path)
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte("hide\n"))
	buf := make([]byte, 8)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, _ := c.Read(buf)
	_ = c.Close()
	if n != 0 {
		t.Errorf("answered %q to a wrong word", buf[:n])
	}
	select {
	case <-first.Shows():
		t.Error("a wrong word asked for the window")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestClaimFailures(t *testing.T) {
	t.Run("the folder cannot be made", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Claim(context.Background(), filepath.Join(file, "gsoft.sock"))
		errtest.Route(t, err, "Claim."+TagDirFailed)
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := Claim(errtest.Cancelled(), socketPath(t))
		errtest.Route(t, err, "Claim->ask."+TagAskCancelled)
	})
	t.Run("a socket path that is too long", func(t *testing.T) {
		long := filepath.Join(t.TempDir(), string(make([]byte, 0)), "a-very-long-name-that-makes-the-path-of-the-socket-longer-than-a-unix-socket-may-be-0123456789.sock")
		_, err := Claim(context.Background(), long)
		errtest.Route(t, err, "Claim."+TagListenFailed)
	})
	t.Run("a leftover that cannot be removed", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root removes anything")
		}
		path := socketPath(t)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		ln, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		ln.(*net.UnixListener).SetUnlinkOnClose(false)
		_ = ln.Close()
		if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(path), 0o700) })
		_, err = Claim(context.Background(), path)
		errtest.Route(t, err, "Claim."+TagLeftoverFailed)
	})
}
