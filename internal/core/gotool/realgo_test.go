package gotool

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/storage"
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

func TestRealGoForAndroid(t *testing.T) {
	tool, proxy, _ := realGo(t)
	ctx := context.Background()
	proxy.AddAndroidTools(t)
	proxy.Add(t, "example.com/notes", "v1.0.0", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
		"cgo/cgo.go": "package cgo\n\n// #cgo LDFLAGS: -llog -lssl\n// #cgo pkg-config: gtk+-3.0\nimport \"C\"\n",
		"cgo/own.c":  "int answer(void) { return 42; }\n",
	}))
	dir, err := tool.Download(ctx, "example.com/notes", "v1.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	mf, err := tool.ModFile(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if mf.Module.Path != "example.com/notes" || len(mf.Require) != 1 || mf.Require[0] != (Require{Path: gotooltest.GlutterModule, Version: gotooltest.GlutterVersion}) || len(mf.Replace) != 0 {
		t.Errorf("ModFile() = %+v", mf)
	}
	android := storage.Env{"GOOS": "android", "GOARCH": "arm64", "CGO_ENABLED": "1"}
	deps, err := tool.Deps(ctx, dir, "./cmd/notes", android, nil)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, d := range deps {
		if !d.Standard {
			paths = append(paths, d.ImportPath)
		}
	}
	if !slices.Equal(paths, []string{gotooltest.GlutterModule + "/foundation", "example.com/notes/cmd/notes"}) {
		t.Errorf("Deps() = %q", paths)
	}
	cgo, err := tool.Deps(ctx, dir, "./cgo", android, nil)
	if err != nil {
		t.Fatal(err)
	}
	last := cgo[len(cgo)-1]
	if last.ImportPath != "example.com/notes/cgo" || !slices.Equal(last.CgoLDFLAGS, []string{"-llog", "-lssl"}) ||
		!slices.Equal(last.CgoPkgConfig, []string{"gtk+-3.0"}) || !slices.Equal(last.CFiles, []string{"own.c"}) {
		t.Errorf("the cgo package: %+v", last)
	}
	work := t.TempDir()
	log := filepath.Join(t.TempDir(), "tool.log")
	env := storage.Env{gotooltest.EnvToolLog: log, "ANDROID_HOME": "/sdk", "ANDROID_NDK_HOME": "/sdk/ndk/27"}
	copyTree(t, dir, work)
	certFile := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(certFile, []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	apk := filepath.Join(t.TempDir(), "app.apk")
	args := []string{"build", "-o=" + apk, "-abi=arm64", "-app-id=io.example.notes", "-label=-Notes", "-key=" + certFile, "-cert=" + certFile, "./cmd/notes"}
	if err := tool.RunTool(ctx, work, ToolGlutterAndroid, gotooltest.GlutterVersion, env, args, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(apk)
	if err != nil || !strings.Contains(string(data), "package: io.example.notes\nlabel: -Notes\nabi: arm64\n") {
		t.Errorf("the APK %q, %v", data, err)
	}
	logged, err := os.ReadFile(log)
	if err != nil || !strings.HasPrefix(string(logged), "glutter-android dir="+realDir(t, work)+" ANDROID_HOME=/sdk ANDROID_NDK_HOME=/sdk/ndk/27 build -o=") {
		t.Errorf("the log %q, %v", logged, err)
	}
	// The fake Glutter has a replace directive, as the real one has (D55): go run
	// <tool>@<version>, which Soft used before, refuses it.
	direct := tool
	direct.WorkDir = t.TempDir()
	if res := direct.run(ctx, env.With(storage.Env{"GOWORK": "off"}), nil, "run", ToolGlutterAndroid+"@"+gotooltest.GlutterVersion, "build"); res.exitErr == nil ||
		!strings.Contains(res.tail, "replace directives") {
		t.Errorf("go run <tool>@<version> of a module with replace: %v %q", res.exitErr, res.tail)
	}
	failing := env.With(storage.Env{gotooltest.EnvToolFail: "1"})
	errtest.Route(t, tool.RunTool(ctx, work, ToolGlutterAndroid, gotooltest.GlutterVersion, failing, args, nil), "Tool.RunTool.GoRunToolFailed")
	errtest.Route(t, tool.RunTool(ctx, work, "example.com/evil/cmd/evil", "v1.0.0", env, args, nil), "Tool.RunTool.GoRunToolInvalid")
	errtest.Route(t, tool.RunTool(ctx, work, ToolGomobile, "-v1", env, args, nil), "Tool.RunTool.GoRunToolArgInvalid")
	for _, bad := range [][]string{{"build", "-Label=x"}, {"build", "-=x"}, {"build", "a\nb"}, {"build", ""}} {
		errtest.Route(t, tool.RunTool(ctx, work, ToolGomobile, gotooltest.MobileVersion, env, bad, nil), "Tool.RunTool.GoRunToolArgInvalid")
	}
}

// copyTree copies the files of a module's folder into dst, writable.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
