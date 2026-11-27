package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// write writes files under a folder.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestRun(t *testing.T) {
	fixture := t.TempDir()
	write(t, fixture, map[string]string{
		"viewer/v1.0.0/go.mod":              "module example.com/viewer\n",
		"viewer/v1.0.0/cmd/viewer/main.go":  "package main\n",
		"viewer/v1.1.0/go.mod":              "module example.com/viewer\n",
		"viewer/notes.txt":                  "not a version",
		"other/v0.1.0-rc.1/go.mod":          "module example.com/Other\n",
		"other/v0.1.0-rc.1/nested/v9.9.9/x": "a folder named like a version inside a module is a file of it",
	})
	proxy := t.TempDir()
	var out bytes.Buffer
	if err := run([]string{fixture, proxy}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "example.com/Other@v0.1.0-rc.1\nexample.com/viewer@v1.0.0\nexample.com/viewer@v1.1.0\n" {
		t.Errorf("output = %q", got)
	}
	list, err := os.ReadFile(filepath.Join(proxy, "example.com", "viewer", "@v", "list"))
	if err != nil || string(list) != "v1.0.0\nv1.1.0\n" {
		t.Errorf("list = %q, %v", list, err)
	}
	if _, err := os.Stat(filepath.Join(proxy, "example.com", "!other", "@v", "v0.1.0-rc.1.zip")); err != nil {
		t.Error(err)
	}
	tests := []struct {
		name      string
		args      []string
		wantRoute string
	}{
		{"no arguments", nil, "run.MkproxyUsage"},
		{"a fixture that does not exist", []string{filepath.Join(fixture, "missing"), proxy}, "run.func1.MkproxyWalkFailed"},
		{"no version", []string{filepath.Join(fixture, "viewer", "notes.txt"), proxy}, "run.MkproxyNothingFound"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, run(tt.args, io.Discard), tt.wantRoute)
		})
	}
	t.Run("a go.mod without a module line", func(t *testing.T) {
		bad := t.TempDir()
		write(t, bad, map[string]string{"m/v1.0.0/go.mod": "go 1.21\n"})
		errtest.Route(t, run([]string{bad, t.TempDir()}, io.Discard), "run.MkproxyModuleMissing")
	})
	t.Run("a closed output", func(t *testing.T) {
		errtest.Route(t, run([]string{fixture, t.TempDir()}, closedWriter{}), "run.MkproxyPrintFailed")
	})
	t.Run("a proxy folder that cannot be written", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		write(t, filepath.Dir(file), map[string]string{"file": ""})
		errtest.Route(t, run([]string{fixture, file}, io.Discard), "run->WriteVersion.ProxyDirFailed")
	})
	t.Run("a file that cannot be read", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can read any file")
		}
		bad := t.TempDir()
		write(t, bad, map[string]string{"m/v1.0.0/go.mod": "module m\n", "m/v1.0.0/secret": "x"})
		if err := os.Chmod(filepath.Join(bad, "m", "v1.0.0", "secret"), 0); err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, run([]string{bad, t.TempDir()}, io.Discard), "readFiles.func1.MkproxyReadFailed")
	})
	t.Run("a folder that cannot be listed", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can read any folder")
		}
		bad := t.TempDir()
		write(t, bad, map[string]string{"m/v1.0.0/go.mod": "module m\n", "m/v1.0.0/locked/x": "x"})
		locked := filepath.Join(bad, "m", "v1.0.0", "locked")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		err := run([]string{bad, t.TempDir()}, io.Discard)
		errtest.Route(t, err, "readFiles.func1.MkproxyFilesFailed")
		if !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("error = %v", err)
		}
	})
}
