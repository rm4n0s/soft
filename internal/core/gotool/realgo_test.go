package gotool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// realGo returns the real Go command over a proxy on disk, in isolated folders.
func realGo(t *testing.T) (Tool, *gotooltest.Proxy, string) {
	t.Helper()
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	env := iso.Env.With(proxy.Env())
	path, err := Find("", env)
	if err != nil {
		t.Fatal(err)
	}
	return Tool{Path: path, WorkDir: iso.Dirs.WorkDir(), Environ: env}, proxy, iso.Dirs.Bin
}

func TestRealGo(t *testing.T) {
	tool, proxy, binDir := realGo(t)
	ctx := context.Background()
	proxy.Add(t, "example.com/hello", "v1.0.0", gotooltest.MainModule("example.com/hello", "hello", "hello 1",
		map[string]string{"lib/lib.go": "package lib\n", "soft.toml": "[[app]]\n"}))

	t.Run("Env", func(t *testing.T) {
		env, err := tool.Env(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// GOBIN is not set; newer Go commands answer with the folder they would use instead.
		if env.GOPATH != tool.Environ["GOPATH"] || !strings.HasPrefix(env.GOVERSION, "go") {
			t.Errorf("Env() = %+v", env)
		}
		if env.BinDir() != filepath.Join(tool.Environ["GOPATH"], "bin") {
			t.Errorf("BinDir() = %s", env.BinDir())
		}
	})
	t.Run("Install", func(t *testing.T) {
		var l lines
		if err := tool.Install(ctx, "example.com/hello/cmd/hello@latest", binDir, l.out); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(binDir, "hello"))
		if err != nil || info.Mode().Perm()&0o100 == 0 {
			t.Fatalf("the program was not installed: %v", err)
		}
		if !strings.Contains(strings.Join(l.got, "\n"), "example.com/hello v1.0.0") {
			t.Errorf("printed %q", l.got)
		}
	})
	t.Run("Resolve before and after a new version", func(t *testing.T) {
		v, err := tool.Resolve(ctx, "example.com/hello", "latest", nil)
		if err != nil {
			t.Fatal(err)
		}
		if v.Version != "v1.0.0" || v.Time.IsZero() {
			t.Errorf("Resolve() = %+v", v)
		}
		proxy.Add(t, "example.com/hello", "v1.1.0", gotooltest.MainModule("example.com/hello", "hello", "hello 2", nil))
		for query, want := range map[string]string{"latest": "v1.1.0", "v1.0": "v1.0.0", "v1": "v1.1.0", "v1.0.0": "v1.0.0"} {
			v, err := tool.Resolve(ctx, "example.com/hello", query, nil)
			if err != nil {
				t.Fatal(err)
			}
			if v.Version != want {
				t.Errorf("Resolve(%s) = %s, want %s", query, v.Version, want)
			}
		}
	})
	t.Run("Download", func(t *testing.T) {
		dir, err := tool.Download(ctx, "example.com/hello", "v1.0.0", nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "soft.toml"))
		if err != nil || string(data) != "[[app]]\n" {
			t.Errorf("the module's folder %s has no soft.toml: %v", dir, err)
		}
		if !strings.HasPrefix(dir, tool.Environ["GOMODCACHE"]) {
			t.Errorf("the folder %s is not in the test's module cache", dir)
		}
	})
	t.Run("Packages", func(t *testing.T) {
		dir, err := tool.Download(ctx, "example.com/hello", "v1.0.0", nil)
		if err != nil {
			t.Fatal(err)
		}
		packages, err := tool.Packages(ctx, dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"example.com/hello/cmd/hello": "main", "example.com/hello/lib": "lib"}
		if len(packages) != len(want) {
			t.Fatalf("Packages() = %+v", packages)
		}
		for _, p := range packages {
			if want[p.ImportPath] != p.Name {
				t.Errorf("Packages() has %+v", p)
			}
		}
	})
	t.Run("a module that does not exist", func(t *testing.T) {
		err := tool.Install(ctx, "example.com/missing/cmd/x@latest", binDir, nil)
		meta := errtest.Route(t, err, "Tool.Install.GoInstallFailed")
		if !strings.Contains(meta["output"].(string), "example.com/missing") {
			t.Errorf("output = %q", meta["output"])
		}
		_, err = tool.Resolve(ctx, "example.com/missing", "latest", nil)
		errtest.Route(t, err, "Tool.Resolve.GoResolveFailed")
		_, err = tool.Download(ctx, "example.com/missing", "v1.0.0", nil)
		errtest.Route(t, err, "Tool.Download.GoDownloadFailed")
	})
	t.Run("a package that is not a main package", func(t *testing.T) {
		err := tool.Install(ctx, "example.com/hello/lib@v1.0.0", binDir, nil)
		meta := errtest.Route(t, err, "Tool.Install.GoInstallFailed")
		if !strings.Contains(meta["output"].(string), "not a main package") {
			t.Errorf("output = %q", meta["output"])
		}
	})
	t.Run("a cancelled context", func(t *testing.T) {
		err := tool.Install(errtest.Cancelled(), "example.com/hello/cmd/hello@latest", binDir, nil)
		errtest.Route(t, err, "Tool.Install.GoInstallCancelled")
	})
}
