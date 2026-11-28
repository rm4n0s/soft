package storage

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// checkMode fails the test unless the file or folder has the mode.
func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("mode of %s = %o, want %o", path, got, want)
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		env  Env
		want Dirs
	}{
		{"from HOME", Options{}, Env{"HOME": "/home/u"},
			Dirs{State: "/home/u/.local/state/soft", Data: "/home/u/.local/share", Autostart: autostartFrom("/home/u", ""), Applications: applicationsFrom("/home/u"), Runtime: "/home/u/.local/state/soft/run"}},
		{"from the XDG variables", Options{},
			Env{"HOME": "/home/u", "XDG_STATE_HOME": "/x/state", "XDG_DATA_HOME": "/x/data", "XDG_CONFIG_HOME": "/x/config", "XDG_RUNTIME_DIR": "/run/user/7"},
			Dirs{State: "/x/state/soft", Data: "/x/data", Autostart: autostartFrom("/home/u", "/x/config"), Applications: applicationsFrom("/home/u"), Runtime: "/run/user/7/soft"}},
		{"relative XDG variables are ignored", Options{},
			Env{"HOME": "/home/u", "XDG_STATE_HOME": "state", "XDG_DATA_HOME": "./data", "XDG_CONFIG_HOME": "c", "XDG_RUNTIME_DIR": "r"},
			Dirs{State: "/home/u/.local/state/soft", Data: "/home/u/.local/share", Autostart: autostartFrom("/home/u", ""), Applications: applicationsFrom("/home/u"), Runtime: "/home/u/.local/state/soft/run"}},
		{"the SOFT_ variables win over XDG", Options{},
			Env{"HOME": "/home/u", "XDG_STATE_HOME": "/x/state", "XDG_DATA_HOME": "/x/data", EnvStateDir: "/s", EnvDataDir: "/d", EnvBinDir: "/b"},
			Dirs{State: "/s", Data: "/d", Bin: "/b", Autostart: autostartFrom("/home/u", ""), Applications: applicationsFrom("/home/u"), Runtime: "/s/run"}},
		{"the flags win over the SOFT_ variables", Options{StateDir: "/fs", DataDir: "/fd", BinDir: "/fb"},
			Env{"HOME": "/home/u", EnvStateDir: "/s", EnvDataDir: "/d", EnvBinDir: "/b"},
			Dirs{State: "/fs", Data: "/fd", Bin: "/fb", Autostart: autostartFrom("/home/u", ""), Applications: applicationsFrom("/home/u"), Runtime: "/fs/run"}},
		{"one flag, the rest by rule", Options{DataDir: "/fd"}, Env{"HOME": "/home/u"},
			Dirs{State: "/home/u/.local/state/soft", Data: "/fd", Autostart: autostartFrom("/home/u", ""), Applications: applicationsFrom("/home/u"), Runtime: "/home/u/.local/state/soft/run"}},
		{"no HOME, but both folders given", Options{StateDir: "/fs"}, Env{EnvDataDir: "/d"},
			Dirs{State: "/fs", Data: "/d", Runtime: "/fs/run"}},
		{"paths are cleaned", Options{StateDir: "/fs/../s/", BinDir: "/b//c/"}, Env{"HOME": "/home/u/"},
			Dirs{State: "/s", Data: "/home/u/.local/share", Bin: "/b/c", Autostart: autostartFrom("/home/u", ""), Applications: applicationsFrom("/home/u"), Runtime: "/s/run"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(tt.opts, tt.env)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestResolveRefuses(t *testing.T) {
	tests := []struct {
		name      string
		opts      Options
		env       Env
		wantRoute string
	}{
		{"a relative --state-dir", Options{StateDir: "relative/state"}, Env{"HOME": "/home/u"}, "Resolve.StorageDirNotAbsolute"},
		{"a relative --data-dir", Options{DataDir: "data"}, Env{"HOME": "/home/u"}, "Resolve.StorageDirNotAbsolute"},
		{"a relative --bin-dir", Options{BinDir: "./bin"}, Env{"HOME": "/home/u"}, "Resolve.StorageDirNotAbsolute"},
		{"a relative SOFT_STATE_DIR", Options{}, Env{"HOME": "/home/u", EnvStateDir: "relative"}, "Resolve.StorageDirNotAbsolute"},
		{"a relative SOFT_BIN_DIR", Options{}, Env{"HOME": "/home/u", EnvBinDir: "bin"}, "Resolve.StorageDirNotAbsolute"},
		{"no HOME", Options{}, Env{}, "Resolve.StorageHomeUnknown"},
		{"a relative HOME", Options{}, Env{"HOME": "home"}, "Resolve.StorageHomeUnknown"},
		{"no HOME and only the state folder given", Options{StateDir: "/s"}, Env{}, "Resolve.StorageHomeUnknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Resolve(tt.opts, tt.env)
			errtest.Route(t, err, tt.wantRoute)
		})
	}
}

func TestDirsFiles(t *testing.T) {
	d := Dirs{State: "/s", Data: "/d", Bin: "/b"}
	for got, want := range map[string]string{
		d.DatabaseFile():    "/s/soft.db",
		d.LogFile():         "/s/soft.log",
		d.LockFile():        "/s/lock",
		d.WorkDir():         "/s/work",
		d.ApplicationsDir(): "/d/" + applicationsName,
		d.IconThemeDir():    "/d/icons/hicolor",
		d.OwnIconsDir():     "/d/soft/icons",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestEnv(t *testing.T) {
	env := EnvFromList([]string{"A=1", "B=x=y", "A=2", "novalue", "=odd", "EMPTY="})
	want := Env{"A": "2", "B": "x=y", "EMPTY": ""}
	if len(env) != len(want) {
		t.Fatalf("EnvFromList() = %v, want %v", env, want)
	}
	for name, value := range want {
		if got, ok := env[name]; !ok || got != value {
			t.Errorf("%s = %q, %v; want %q", name, got, ok, value)
		}
	}
	if got := strings.Join(env.List(), " "); got != "A=2 B=x=y EMPTY=" {
		t.Errorf("List() = %q", got)
	}
	with := env.With(Env{"A": "3", "C": "new"})
	if with["A"] != "3" || with["C"] != "new" || with["B"] != "x=y" {
		t.Errorf("With() = %v", with)
	}
	if env["A"] != "2" || len(env) != 3 {
		t.Errorf("With changed the environment it was called on: %v", env)
	}
}

func TestEnsure(t *testing.T) {
	t.Run("creates the state and work folders with mode 0700", func(t *testing.T) {
		root := t.TempDir()
		dirs := Dirs{State: filepath.Join(root, "a", "state"), Data: filepath.Join(root, "data")}
		if err := dirs.Ensure(context.Background()); err != nil {
			t.Fatal(err)
		}
		checkMode(t, dirs.State, 0o700)
		checkMode(t, dirs.WorkDir(), 0o700)
		if _, err := os.Stat(dirs.Data); !os.IsNotExist(err) {
			t.Error("the data folder was created before anything is written into it")
		}
		// A second call on folders that exist is fine.
		if err := dirs.Ensure(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a cancelled context", func(t *testing.T) {
		dirs := Dirs{State: filepath.Join(t.TempDir(), "state")}
		err := dirs.Ensure(errtest.Cancelled())
		errtest.Route(t, err, "Ensure.StorageEnsureCancelled")
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the cause is %v", errors.Unwrap(err))
		}
		if _, err := os.Stat(dirs.State); !os.IsNotExist(err) {
			t.Error("the folder was created")
		}
	})
	t.Run("a file where a folder should be", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		dirs := Dirs{State: filepath.Join(file, "state")}
		meta := errtest.Route(t, dirs.Ensure(context.Background()), "Ensure.StorageDirCreateFailed")
		if meta["dir"] != dirs.State {
			t.Errorf("metadata = %v", meta)
		}
	})
}

// errInjected is the failure that failingFS makes.
var errInjected = &errors.Error{Tag: "Injected", Message: "injected failure"}

// failingFS is the real file system with steps that fail on demand.
type failingFS struct {
	osFS
	failCreate, failWrite, failChmod, failSync, failClose, failRename, failSyncDir bool
}

// failingFile is a temporary file whose steps fail on demand.
type failingFile struct {
	tempFile
	fs *failingFS
}

func (f *failingFS) CreateTemp(dir, pattern string) (tempFile, error) {
	if f.failCreate {
		return nil, errInjected
	}
	tmp, err := f.osFS.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return &failingFile{tempFile: tmp, fs: f}, nil
}

func (f *failingFS) Rename(from, to string) error {
	if f.failRename {
		return errInjected
	}
	return f.osFS.Rename(from, to)
}

func (f *failingFS) SyncDir(dir string) error {
	if f.failSyncDir {
		return errInjected
	}
	return f.osFS.SyncDir(dir)
}

func (f *failingFile) Write(p []byte) (int, error) {
	if f.fs.failWrite {
		return 0, errInjected
	}
	return f.tempFile.Write(p)
}

func (f *failingFile) Chmod(mode os.FileMode) error {
	if f.fs.failChmod {
		return errInjected
	}
	return f.tempFile.Chmod(mode)
}

func (f *failingFile) Sync() error {
	if f.fs.failSync {
		return errInjected
	}
	return f.tempFile.Sync()
}

func (f *failingFile) Close() error {
	err := f.tempFile.Close()
	if f.fs.failClose {
		return errInjected
	}
	return err
}

// entries returns the names in a folder.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func TestWriteFileAtomic(t *testing.T) {
	t.Run("writes a new file with the mode", func(t *testing.T) {
		for _, mode := range []os.FileMode{0o600, 0o644} {
			path := filepath.Join(t.TempDir(), "file")
			if err := WriteFileAtomic(context.Background(), path, []byte("new"), mode); err != nil {
				t.Fatal(err)
			}
			checkMode(t, path, mode)
			if got := entries(t, filepath.Dir(path)); len(got) != 1 {
				t.Errorf("the folder holds %v", got)
			}
		}
	})
	t.Run("replaces a file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "file")
		for _, content := range []string{"first", "second, longer", "3"} {
			if err := WriteFileAtomic(context.Background(), path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != content {
				t.Errorf("content = %q, want %q", got, content)
			}
		}
	})

	failures := []struct {
		name      string
		fs        *failingFS
		wantRoute string
		// replaced says that the new content is in place although the write reported a failure.
		replaced bool
	}{
		{"the temporary file cannot be created", &failingFS{failCreate: true}, "writeFileAtomic.StorageWriteCreateFailed", false},
		{"the write fails", &failingFS{failWrite: true}, "writeFileAtomic.StorageWriteFailed", false},
		{"the mode cannot be set", &failingFS{failChmod: true}, "writeFileAtomic.StorageWriteChmodFailed", false},
		{"the sync fails", &failingFS{failSync: true}, "writeFileAtomic.StorageWriteSyncFailed", false},
		{"the close fails", &failingFS{failClose: true}, "writeFileAtomic.StorageWriteCloseFailed", false},
		{"the rename fails", &failingFS{failRename: true}, "writeFileAtomic.StorageWriteRenameFailed", false},
		{"the folder's sync fails", &failingFS{failSyncDir: true}, "writeFileAtomic.StorageWriteDirSyncFailed", true},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			err := writeFileAtomic(context.Background(), tt.fs, path, []byte("new"), 0o600)
			meta := errtest.Route(t, err, tt.wantRoute)
			if meta["path"] != path {
				t.Errorf("metadata = %v", meta)
			}
			if !errors.Is(err, errInjected) {
				t.Errorf("the cause is %v", errors.Unwrap(err))
			}
			want := "old"
			if tt.replaced {
				want = "new"
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != want {
				t.Errorf("content = %q, want %q", got, want)
			}
			if names := entries(t, filepath.Dir(path)); len(names) != 1 {
				t.Errorf("a temporary file was left: %v", names)
			}
		})
	}

	t.Run("a cancelled context", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "file")
		err := WriteFileAtomic(errtest.Cancelled(), path, []byte("new"), 0o600)
		errtest.Route(t, err, "WriteFileAtomic->writeFileAtomic.StorageWriteCancelled")
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Error("the file was written")
		}
	})
	t.Run("a folder that does not exist", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing", "file")
		err := WriteFileAtomic(context.Background(), path, []byte("new"), 0o600)
		errtest.Route(t, err, "WriteFileAtomic->writeFileAtomic.StorageWriteCreateFailed")
	})
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	content := bytes.Repeat([]byte("x"), 100)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("a file within the limit", func(t *testing.T) {
		for _, limit := range []int64{100, 101, 1 << 20} {
			got, err := ReadFile(context.Background(), path, limit)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, content) {
				t.Errorf("limit %d: read %d bytes", limit, len(got))
			}
		}
	})
	t.Run("a file over the limit", func(t *testing.T) {
		_, err := ReadFile(context.Background(), path, 99)
		meta := errtest.Route(t, err, "ReadFile.FileTooLarge")
		if meta["path"] != path || meta["maxBytes"] != int64(99) {
			t.Errorf("metadata = %v", meta)
		}
	})
	t.Run("a file that does not exist", func(t *testing.T) {
		_, err := ReadFile(context.Background(), filepath.Join(dir, "missing"), 100)
		errtest.Route(t, err, "ReadFile.StorageFileNotExist")
		if !errors.Is(err, ErrNotExist) {
			t.Error("errors.Is does not match ErrNotExist")
		}
	})
	t.Run("a file that cannot be opened", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can open any file")
		}
		locked := filepath.Join(dir, "locked")
		if err := os.WriteFile(locked, content, 0); err != nil {
			t.Fatal(err)
		}
		_, err := ReadFile(context.Background(), locked, 100)
		errtest.Route(t, err, "ReadFile.StorageFileOpenFailed")
		if errors.Is(err, ErrNotExist) {
			t.Error("errors.Is matches ErrNotExist")
		}
	})
	t.Run("a folder", func(t *testing.T) {
		_, err := ReadFile(context.Background(), dir, 100)
		errtest.Route(t, err, "ReadFile.StorageFileReadFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := ReadFile(errtest.Cancelled(), path, 100)
		errtest.Route(t, err, "ReadFile.StorageReadCancelled")
	})
}

// lockDirs returns folders with a state folder that exists.
func lockDirs(t *testing.T) Dirs {
	t.Helper()
	dirs := Dirs{State: filepath.Join(t.TempDir(), "state")}
	if err := dirs.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	return dirs
}

func TestLock(t *testing.T) {
	t.Run("a second holder is refused, with the first one's program and PID", func(t *testing.T) {
		dirs := lockDirs(t)
		first, err := Acquire(context.Background(), dirs, "gsoft")
		if err != nil {
			t.Fatal(err)
		}
		checkMode(t, dirs.LockFile(), 0o600)
		_, err = Acquire(context.Background(), dirs, "soft")
		meta := errtest.Route(t, err, "Acquire->acquire.Locked")
		if meta["program"] != "gsoft" || meta["pid"] != os.Getpid() || meta["path"] != dirs.LockFile() {
			t.Errorf("metadata = %v", meta)
		}
		if !errors.Is(err, ErrLocked) {
			t.Error("errors.Is does not match ErrLocked")
		}
		if err := first.Release(); err != nil {
			t.Fatal(err)
		}
		// A second release does nothing.
		if err := first.Release(); err != nil {
			t.Fatal(err)
		}
		again, err := Acquire(context.Background(), dirs, "soft")
		if err != nil {
			t.Fatalf("the lock was not free after the release: %v", err)
		}
		data, err := os.ReadFile(dirs.LockFile())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), "soft ") {
			t.Errorf("the lock file says %q", data)
		}
		if err := again.Release(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("different folders do not share a lock", func(t *testing.T) {
		a, err := Acquire(context.Background(), lockDirs(t), "soft")
		if err != nil {
			t.Fatal(err)
		}
		b, err := Acquire(context.Background(), lockDirs(t), "soft")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Release(); err != nil {
			t.Error(err)
		}
		if err := b.Release(); err != nil {
			t.Error(err)
		}
	})
	t.Run("a holder that the file does not name", func(t *testing.T) {
		for _, content := range []string{"", "one", "soft notanumber\n", "soft -4\n", "a b c\n"} {
			dirs := lockDirs(t)
			first, err := Acquire(context.Background(), dirs, "soft")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dirs.LockFile(), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err = Acquire(context.Background(), dirs, "soft")
			meta := errtest.Route(t, err, "acquire.Locked")
			if meta["program"] != "" || meta["pid"] != 0 {
				t.Errorf("content %q: metadata = %v", content, meta)
			}
			if err := first.Release(); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := Acquire(errtest.Cancelled(), lockDirs(t), "soft")
		errtest.Route(t, err, "Acquire->acquire.StorageLockCancelled")
	})
	t.Run("a state folder that does not exist", func(t *testing.T) {
		dirs := Dirs{State: filepath.Join(t.TempDir(), "missing")}
		_, err := Acquire(context.Background(), dirs, "soft")
		errtest.Route(t, err, "Acquire->acquire.StorageLockOpenFailed")
	})

	real := lockOps{tryLock: tryLock, unlock: unlock, writeHolder: writeHolder}
	t.Run("the lock cannot be taken", func(t *testing.T) {
		ops := real
		ops.tryLock = func(*os.File) (bool, error) { return false, errInjected }
		_, err := acquire(context.Background(), lockDirs(t), "soft", ops)
		errtest.Route(t, err, "acquire.StorageLockFailed")
	})
	t.Run("the holder cannot be written", func(t *testing.T) {
		dirs := lockDirs(t)
		ops := real
		ops.writeHolder = func(*os.File, string, int) error { return errInjected }
		_, err := acquire(context.Background(), dirs, "soft", ops)
		errtest.Route(t, err, "acquire.StorageLockWriteFailed")
		// The lock was dropped again.
		l, err := Acquire(context.Background(), dirs, "soft")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Release(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the lock cannot be dropped", func(t *testing.T) {
		ops := real
		ops.unlock = func(*os.File) error { return errInjected }
		l, err := acquire(context.Background(), lockDirs(t), "soft", ops)
		if err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, l.Release(), "Lock.Release.StorageLockReleaseFailed")
	})
	t.Run("the file cannot be closed", func(t *testing.T) {
		ops := real
		// Closing the file here makes Release's own close fail.
		ops.unlock = func(f *os.File) error { return f.Close() }
		l, err := acquire(context.Background(), lockDirs(t), "soft", ops)
		if err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, l.Release(), "Lock.Release.StorageLockCloseFailed")
	})
}
