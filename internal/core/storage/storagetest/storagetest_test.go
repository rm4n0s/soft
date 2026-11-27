package storagetest

import (
	"os"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/storage"
)

func TestIsolate(t *testing.T) {
	realHome := os.Getenv("HOME")
	t.Run("isolated", func(t *testing.T) {
		iso := Isolate(t)
		for name, value := range iso.Env {
			if name == "PATH" {
				continue
			}
			if !strings.HasPrefix(value, iso.Root+string(os.PathSeparator)) {
				t.Errorf("%s = %s is not under %s", name, value, iso.Root)
			}
			if got := os.Getenv(name); got != value {
				t.Errorf("the process has %s = %s, want %s", name, got, value)
			}
		}
		for _, dir := range []string{iso.Dirs.State, iso.Dirs.Data, iso.Dirs.Bin, iso.Dirs.Autostart, iso.Dirs.Runtime, iso.Home} {
			if !strings.HasPrefix(dir, iso.Root+string(os.PathSeparator)) {
				t.Errorf("the folder %s is not under %s", dir, iso.Root)
			}
		}
		if info, err := os.Stat(iso.Dirs.WorkDir()); err != nil || !info.IsDir() {
			t.Errorf("the work folder was not made: %v", err)
		}
		// Without the SOFT_ variables, the rules still give folders under the root.
		env := iso.Env.With(nil)
		delete(env, storage.EnvStateDir)
		delete(env, storage.EnvDataDir)
		delete(env, storage.EnvBinDir)
		dirs, err := storage.Resolve(storage.Options{}, env)
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{dirs.State, dirs.Data} {
			if !strings.HasPrefix(dir, iso.Root+string(os.PathSeparator)) {
				t.Errorf("the folder %s is not under %s", dir, iso.Root)
			}
		}
	})
	if got := os.Getenv("HOME"); got != realHome {
		t.Errorf("HOME was not restored: %s", got)
	}
}
