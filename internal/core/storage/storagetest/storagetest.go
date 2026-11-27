// Package storagetest keeps tests away from the user's own files (docs/SPEC.md §18.1).
package storagetest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/soft/internal/core/storage"
)

// Isolated is what Isolate gives a test.
type Isolated struct {
	// Root is the temporary folder everything is in.
	Root string
	// Home is the home folder of Env.
	Home string
	// Dirs are Soft's folders, all given; the state folder exists.
	Dirs storage.Dirs
	// Env is an environment whose folders are all under Root. It has PATH and nothing else of
	// the real environment.
	Env storage.Env
}

// Isolate gives a test folders and an environment of its own under t.TempDir(). Soft's packages
// read the environment they are given, so passing Env is what isolates them; the process's own
// HOME and XDG variables are pointed at the same folders too, in case something reads them. The
// environment is restored and the folders are removed when the test ends. It cannot be used in
// a parallel test, because it changes the environment.
func Isolate(t testing.TB) Isolated {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("storagetest: %v", err)
	}
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatalf("storagetest: %v", err)
	}
	env := storage.Env{
		"HOME":              home,
		"XDG_CONFIG_HOME":   filepath.Join(root, "xdg-config"),
		"XDG_STATE_HOME":    filepath.Join(root, "xdg-state"),
		"XDG_CACHE_HOME":    filepath.Join(root, "xdg-cache"),
		"XDG_DATA_HOME":     filepath.Join(root, "xdg-data"),
		storage.EnvStateDir: filepath.Join(root, "state"),
		storage.EnvDataDir:  filepath.Join(root, "data"),
		storage.EnvBinDir:   filepath.Join(root, "bin"),
	}
	for name, value := range env {
		t.Setenv(name, value)
	}
	env["PATH"] = os.Getenv("PATH")
	dirs, err := storage.Resolve(storage.Options{}, env)
	if err != nil {
		t.Fatalf("storagetest: %v", err)
	}
	if err := dirs.Ensure(context.Background()); err != nil {
		t.Fatalf("storagetest: %v", err)
	}
	return Isolated{Root: root, Home: home, Dirs: dirs, Env: env}
}
