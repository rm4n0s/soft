package storage

import (
	"os"
	"path/filepath"
	"syscall"
)

// platformDirs fills in the folders that were not given, by the XDG base directory
// specification: a variable that is empty or not an absolute path is ignored. A folder stays
// empty when neither its variable nor HOME says where it is.
func platformDirs(state, data string, env Env) (string, string) {
	xdg := func(name string) string {
		if dir := env[name]; filepath.IsAbs(dir) {
			return dir
		}
		return ""
	}
	home := env["HOME"]
	if state == "" {
		switch dir := xdg("XDG_STATE_HOME"); {
		case dir != "":
			state = filepath.Join(dir, "soft")
		case filepath.IsAbs(home):
			state = filepath.Join(home, ".local", "state", "soft")
		}
	}
	if data == "" {
		switch dir := xdg("XDG_DATA_HOME"); {
		case dir != "":
			data = dir
		case filepath.IsAbs(home):
			data = filepath.Join(home, ".local", "share")
		}
	}
	return state, data
}

// otherDirs decides the folders that have no flag (docs/SPEC.md §5.1): the autostart folder,
// $XDG_CONFIG_HOME/autostart else ~/.config/autostart (empty when HOME is not known either), and
// the runtime folder, $XDG_RUNTIME_DIR/soft else <state>/run.
func otherDirs(state string, env Env) (autostart, runtime string) {
	if dir := env["XDG_CONFIG_HOME"]; filepath.IsAbs(dir) {
		autostart = filepath.Join(dir, "autostart")
	} else if home := env["HOME"]; filepath.IsAbs(home) {
		autostart = filepath.Join(home, ".config", "autostart")
	}
	runtime = filepath.Join(state, "run")
	if dir := env["XDG_RUNTIME_DIR"]; filepath.IsAbs(dir) {
		runtime = filepath.Join(dir, "soft")
	}
	return autostart, runtime
}

// syncDir makes the entries of a folder durable.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close() // the sync's error is the one that matters
		return err
	}
	return f.Close()
}

// tryLock takes an exclusive flock on the file without waiting.
func tryLock(f *os.File) (held bool, err error) {
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK {
		return true, nil
	}
	return false, err
}

// unlock drops the flock.
func unlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
