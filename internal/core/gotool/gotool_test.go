package gotool

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// fakeGo writes a shell script that stands for the Go command and returns a Tool that runs it
// in a work folder of the test's own.
func fakeGo(t *testing.T, body string) Tool {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "go")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	return Tool{Path: path, WorkDir: work, Environ: storage.Env{"PATH": "/usr/bin:/bin"}}
}

// lines collects the lines given to an Output.
type lines struct {
	mu  sync.Mutex
	got []string
}

func (l *lines) out(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got = append(l.got, line)
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	goPath := filepath.Join(dir, "bin", "go")
	other := filepath.Join(dir, "other", "go")
	notExec := filepath.Join(dir, "plain", "go")
	for path, mode := range map[string]os.FileMode{goPath: 0o755, other: 0o755, notExec: 0o644} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	pathVar := filepath.Join(dir, "plain") + ":relative:" + filepath.Join(dir, "bin")
	tests := []struct {
		name     string
		explicit string
		env      storage.Env
		want     string
	}{
		{"found in PATH, skipping a file that cannot run and a relative folder", "", storage.Env{"PATH": pathVar}, goPath},
		{"the flag wins", other, storage.Env{"PATH": pathVar, storage.EnvGo: goPath}, other},
		{"SOFT_GO wins over PATH", "", storage.Env{"PATH": pathVar, storage.EnvGo: other}, other},
		{"a bare name in SOFT_GO is looked up in PATH", "", storage.Env{"PATH": pathVar, storage.EnvGo: "go"}, goPath},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Find(tt.explicit, tt.env)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Find() = %s, want %s", got, tt.want)
			}
		})
	}
	refusals := []struct {
		name      string
		explicit  string
		env       storage.Env
		wantRoute string
	}{
		{"not in PATH", "", storage.Env{"PATH": filepath.Join(dir, "plain")}, "Find.GoNotInPath"},
		{"no PATH", "", storage.Env{}, "Find.GoNotInPath"},
		{"a path that does not exist", filepath.Join(dir, "missing"), storage.Env{}, "Find.GoNotFound"},
		{"a path that cannot run", notExec, storage.Env{}, "Find.GoNotFound"},
		{"a folder", filepath.Join(dir, "bin") + "/", storage.Env{}, "Find.GoNotFound"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Find(tt.explicit, tt.env)
			errtest.Route(t, err, tt.wantRoute)
		})
	}
}

func TestBinDir(t *testing.T) {
	tests := []struct {
		env  GoEnv
		want string
	}{
		{GoEnv{GOBIN: "/b", GOPATH: "/p"}, "/b"},
		{GoEnv{GOPATH: "/p"}, "/p/bin"},
		{GoEnv{GOPATH: "/p:/q"}, "/p/bin"},
		{GoEnv{GOPATH: ":/q"}, "/q/bin"},
		{GoEnv{}, ""},
	}
	for _, tt := range tests {
		if got := tt.env.BinDir(); got != tt.want {
			t.Errorf("%+v.BinDir() = %q, want %q", tt.env, got, tt.want)
		}
	}
}

func TestEnvWithAFakeGo(t *testing.T) {
	t.Run("the answer", func(t *testing.T) {
		tool := fakeGo(t, `echo '{"GOBIN":"","GOPATH":"/p","GOMODCACHE":"/p/pkg/mod","GOVERSION":"go1.27.4","GOPRIVATE":"corp.example/*"}'`)
		env, err := tool.Env(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if env != (GoEnv{GOPATH: "/p", GOMODCACHE: "/p/pkg/mod", GOVERSION: "go1.27.4", GOPRIVATE: "corp.example/*"}) {
			t.Errorf("Env() = %+v", env)
		}
	})
	t.Run("the arguments, the folder and the environment", func(t *testing.T) {
		tool := fakeGo(t, `echo "$@" "$(pwd)" "$SOFT_TEST_VAR" >&2; echo '{"GOVERSION":"go1"}'`)
		tool.Environ["SOFT_TEST_VAR"] = "given"
		var l lines
		res := tool.run(context.Background(), storage.Env{"EXTRA": "x"}, l.out, "env", "-json")
		if res.exitErr != nil || res.startErr != nil {
			t.Fatal(res)
		}
		want := "env -json " + realDir(t, tool.WorkDir) + " given"
		if len(l.got) != 1 || l.got[0] != want {
			t.Errorf("printed %q, want %q", l.got, want)
		}
	})
	t.Run("with more of the environment", func(t *testing.T) {
		tool := fakeGo(t, `echo "$SOFT_TEST_VAR $GOPRIVATE" >&2; echo '{"GOVERSION":"go1"}'`)
		tool.Environ["SOFT_TEST_VAR"] = "kept"
		tool.Environ["GOPRIVATE"] = "old"
		private := tool.WithEnv(storage.Env{"GOPRIVATE": "corp.example/*,github.com/acme/*"})
		var l lines
		if res := private.run(context.Background(), nil, l.out, "env"); res.exitErr != nil || res.startErr != nil {
			t.Fatal(res)
		}
		if len(l.got) != 1 || l.got[0] != "kept corp.example/*,github.com/acme/*" {
			t.Errorf("printed %q", l.got)
		}
		if tool.Environ["GOPRIVATE"] != "old" {
			t.Errorf("WithEnv changed the tool it was called on: %q", tool.Environ["GOPRIVATE"])
		}
	})
	failures := []struct {
		name      string
		body      string
		wantRoute string
	}{
		{"it fails", `echo 'go: broken' >&2; exit 1`, "Tool.Env.GoEnvFailed"},
		{"an answer that is not JSON", `echo 'what'`, "Tool.Env.GoEnvAnswerInvalid"},
		{"no version", `echo '{"GOPATH":"/p"}'`, "Tool.Env.GoEnvVersionMissing"},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeGo(t, tt.body).Env(context.Background())
			meta := errtest.Route(t, err, tt.wantRoute)
			if tt.name == "it fails" && meta["output"] != "go: broken" {
				t.Errorf("metadata = %v", meta)
			}
		})
	}
	t.Run("the command cannot be started", func(t *testing.T) {
		tool := fakeGo(t, "")
		tool.Path = filepath.Join(t.TempDir(), "missing")
		_, err := tool.Env(context.Background())
		errtest.Route(t, err, "Tool.Env.GoEnvStartFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := fakeGo(t, `echo '{}'`).Env(errtest.Cancelled())
		errtest.Route(t, err, "Tool.Env.GoEnvCancelled")
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the cause is %v", errors.Unwrap(err))
		}
	})
}

func TestInstallWithAFakeGo(t *testing.T) {
	t.Run("GOBIN is the folder given, and the lines are passed on", func(t *testing.T) {
		tool := fakeGo(t, `echo "go: downloading $2" >&2; echo "GOBIN=$GOBIN" >&2`)
		var l lines
		if err := tool.Install(context.Background(), "example.com/a/cmd/a@latest", "/the/bin", l.out); err != nil {
			t.Fatal(err)
		}
		want := []string{"go: downloading example.com/a/cmd/a@latest", "GOBIN=/the/bin"}
		if strings.Join(l.got, "|") != strings.Join(want, "|") {
			t.Errorf("printed %q, want %q", l.got, want)
		}
	})
	t.Run("a nil Output", func(t *testing.T) {
		if err := fakeGo(t, `echo hi >&2`).Install(context.Background(), "a@latest", "/b", nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("hostile and long lines are made safe and cut", func(t *testing.T) {
		tool := fakeGo(t, `printf 'red \033[31m bell \007\n'; printf 'x%.0s' $(seq 1 10000) >&2; echo >&2; printf 'red \033[31m bell \007\n' >&2; printf 'last' >&2`)
		var l lines
		if err := tool.Install(context.Background(), "a@latest", "/b", l.out); err != nil {
			t.Fatal(err)
		}
		if len(l.got) != 3 {
			t.Fatalf("printed %d lines: %q", len(l.got), l.got)
		}
		if n := len([]rune(l.got[0])); n != MaxLineBytes {
			t.Errorf("the long line has %d characters, want %d", n, MaxLineBytes)
		}
		if l.got[1] != "red \uFFFD[31m bell \uFFFD" {
			t.Errorf("the hostile line is %q", l.got[1])
		}
		if l.got[2] != "last" {
			t.Errorf("the line without a newline is %q", l.got[2])
		}
	})
	t.Run("only the tail of the output is kept", func(t *testing.T) {
		tool := fakeGo(t, `for i in $(seq 1 3000); do echo "line $i of the output of the go command" >&2; done; exit 1`)
		err := tool.Install(context.Background(), "a@latest", "/b", nil)
		meta := errtest.Route(t, err, "Tool.Install.GoInstallFailed")
		tail, _ := meta["output"].(string)
		if len(tail) > MaxTailBytes || !strings.HasSuffix(tail, "line 3000 of the output of the go command") || strings.HasPrefix(tail, "line 1 ") {
			t.Errorf("the tail has %d bytes and starts with %.30q", len(tail), tail)
		}
		if meta["arg"] != "a@latest" {
			t.Errorf("metadata = %v", meta)
		}
	})
	t.Run("an argument Soft never gives", func(t *testing.T) {
		for _, arg := range []string{"", "-toolexec=evil", "a b@latest", "a@lat\nest", "a\x7f"} {
			err := fakeGo(t, "").Install(context.Background(), arg, "/b", nil)
			errtest.Route(t, err, "Tool.Install.GoInstallArgInvalid")
		}
	})
	t.Run("the command cannot be started", func(t *testing.T) {
		tool := fakeGo(t, "")
		tool.WorkDir = filepath.Join(t.TempDir(), "missing")
		err := tool.Install(context.Background(), "a@latest", "/b", nil)
		errtest.Route(t, err, "Tool.Install.GoInstallStartFailed")
	})
	t.Run("a cancel kills the command and what it started", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "pid")
		tool := fakeGo(t, `sleep 60 & echo $! > `+pidFile+`; echo started >&2; wait`)
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		var once sync.Once
		done := make(chan error, 1)
		run := errors.Async(func() error {
			return tool.Install(ctx, "a@latest", "/b", func(string) { once.Do(func() { close(started) }) })
		})
		go func() { done <- run() }()
		select {
		case <-started:
		case <-time.After(10 * time.Second):
			t.Fatal("the fake command did not start")
		}
		cancel()
		var err error
		select {
		case err = <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("Install did not return after the cancel")
		}
		errtest.Route(t, err, "TestInstallWithAFakeGo.func", "Tool.Install.GoInstallCancelled")
		data, readErr := os.ReadFile(pidFile)
		if readErr != nil {
			t.Fatal(readErr)
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if convErr != nil {
			t.Fatal(convErr)
		}
		deadline := time.Now().Add(5 * time.Second)
		for syscall.Kill(pid, 0) == nil {
			if time.Now().After(deadline) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("the child %d of the command is still running", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}

func TestResolveWithAFakeGo(t *testing.T) {
	t.Run("the answer", func(t *testing.T) {
		tool := fakeGo(t, `echo "$@" >&2; echo '{"Path":"example.com/a","Version":"v1.2.3","Time":"2026-01-02T03:04:05Z"}'`)
		var l lines
		v, err := tool.Resolve(context.Background(), "example.com/a", "latest", l.out)
		if err != nil {
			t.Fatal(err)
		}
		if v.Version != "v1.2.3" || !v.Time.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
			t.Errorf("Resolve() = %+v", v)
		}
		if len(l.got) != 1 || l.got[0] != "list -m -json example.com/a@latest" {
			t.Errorf("arguments: %q", l.got)
		}
	})
	failures := []struct {
		name      string
		module    string
		query     string
		body      string
		wantRoute string
	}{
		{"a module Soft never gives", "-m", "latest", "", "Tool.Resolve.GoResolveArgInvalid"},
		{"a query Soft never gives", "example.com/a", "", "", "Tool.Resolve.GoResolveArgInvalid"},
		{"it fails", "example.com/a", "latest", `echo 'go: not found' >&2; exit 1`, "Tool.Resolve.GoResolveFailed"},
		{"an answer that is not JSON", "example.com/a", "latest", `echo 'what'`, "Tool.Resolve.GoResolveAnswerInvalid"},
		{"no version", "example.com/a", "latest", `echo '{"Path":"example.com/a","Error":{"Err":"no matching versions"}}'`, "Tool.Resolve.GoResolveVersionMissing"},
		{"a version that is not one", "example.com/a", "latest", `echo '{"Version":"-v1"}'`, "Tool.Resolve.GoResolveVersionMissing"},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeGo(t, tt.body).Resolve(context.Background(), tt.module, tt.query, nil)
			meta := errtest.Route(t, err, tt.wantRoute)
			if tt.name == "no version" && meta["error"] != "no matching versions" {
				t.Errorf("metadata = %v", meta)
			}
		})
	}
	t.Run("the command cannot be started", func(t *testing.T) {
		tool := fakeGo(t, "")
		tool.Path = filepath.Join(t.TempDir(), "missing")
		_, err := tool.Resolve(context.Background(), "example.com/a", "latest", nil)
		errtest.Route(t, err, "Tool.Resolve.GoResolveStartFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := fakeGo(t, "").Resolve(errtest.Cancelled(), "example.com/a", "latest", nil)
		errtest.Route(t, err, "Tool.Resolve.GoResolveCancelled")
	})
}

func TestDownloadWithAFakeGo(t *testing.T) {
	t.Run("the answer", func(t *testing.T) {
		tool := fakeGo(t, `echo '{"Path":"example.com/a","Version":"v1.0.0","Dir":"/cache/example.com/a@v1.0.0"}'`)
		dir, err := tool.Download(context.Background(), "example.com/a", "v1.0.0", nil)
		if err != nil {
			t.Fatal(err)
		}
		if dir != "/cache/example.com/a@v1.0.0" {
			t.Errorf("Download() = %s", dir)
		}
	})
	failures := []struct {
		name      string
		module    string
		body      string
		wantRoute string
	}{
		{"a module Soft never gives", "-x", "", "Tool.Download.GoDownloadArgInvalid"},
		{"it fails, with the reason in its answer", "example.com/a", `echo '{"Path":"example.com/a","Error":"zip is broken"}'; exit 1`, "Tool.Download.GoDownloadFailed"},
		{"an answer that is not JSON", "example.com/a", `echo 'what'`, "Tool.Download.GoDownloadAnswerInvalid"},
		{"no folder", "example.com/a", `echo '{"Path":"example.com/a"}'`, "Tool.Download.GoDownloadDirMissing"},
		{"a relative folder", "example.com/a", `echo '{"Dir":"a@v1"}'`, "Tool.Download.GoDownloadDirMissing"},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeGo(t, tt.body).Download(context.Background(), tt.module, "v1.0.0", nil)
			meta := errtest.Route(t, err, tt.wantRoute)
			if tt.wantRoute == "Tool.Download.GoDownloadFailed" && meta["error"] != "zip is broken" {
				t.Errorf("metadata = %v", meta)
			}
		})
	}
	t.Run("the command cannot be started", func(t *testing.T) {
		tool := fakeGo(t, "")
		tool.Path = filepath.Join(t.TempDir(), "missing")
		_, err := tool.Download(context.Background(), "example.com/a", "v1.0.0", nil)
		errtest.Route(t, err, "Tool.Download.GoDownloadStartFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := fakeGo(t, "").Download(errtest.Cancelled(), "example.com/a", "v1.0.0", nil)
		errtest.Route(t, err, "Tool.Download.GoDownloadCancelled")
	})
}

func TestPackagesWithAFakeGo(t *testing.T) {
	dir := realDir(t, t.TempDir())
	t.Run("the answer", func(t *testing.T) {
		tool := fakeGo(t, `[ "$PWD" = "`+dir+`" ] || exit 9; [ "$GOWORK" = off ] || exit 8
[ "$1 $2 $3 $4 $5" = "list -mod=readonly -e -json=ImportPath,Name ./..." ] || exit 7
echo '{"ImportPath":"example.com/a/cmd/a","Name":"main"}'
echo '{"ImportPath":"example.com/a/lib","Name":"lib"}'
echo '{"ImportPath":"-evil","Name":"main"}'`)
		packages, err := tool.Packages(context.Background(), dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(packages) != 2 || packages[0] != (Package{ImportPath: "example.com/a/cmd/a", Name: "main"}) || packages[1].Name != "lib" {
			t.Errorf("Packages() = %+v", packages)
		}
	})
	failures := []struct {
		name, dir, body, route string
	}{
		{"a relative folder", "module", "", "Tool.Packages.GoPackagesDirInvalid"},
		{"it fails", dir, "echo 'go: cannot find main module' >&2; exit 1", "Tool.Packages.GoPackagesFailed"},
		{"an answer that is not JSON", dir, "echo '{what'", "Tool.Packages.GoPackagesAnswerInvalid"},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeGo(t, tt.body).Packages(context.Background(), tt.dir, nil)
			errtest.Route(t, err, tt.route)
		})
	}
	t.Run("the command cannot be started", func(t *testing.T) {
		tool := fakeGo(t, "")
		tool.Path = filepath.Join(t.TempDir(), "missing")
		_, err := tool.Packages(context.Background(), dir, nil)
		errtest.Route(t, err, "Tool.Packages.GoPackagesStartFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := fakeGo(t, "").Packages(errtest.Cancelled(), dir, nil)
		errtest.Route(t, err, "Tool.Packages.GoPackagesCancelled")
	})
}

func TestTheAnswerIsBounded(t *testing.T) {
	tool := fakeGo(t, "head -c 2000000 /dev/zero")
	res := tool.run(context.Background(), nil, nil, "env")
	if res.exitErr != nil || len(res.stdout) != maxAnswerBytes {
		t.Errorf("an answer of %d bytes, %v; want %d", len(res.stdout), res.exitErr, maxAnswerBytes)
	}
}

func TestTheAndroidCommandsFail(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	missing := func(t *testing.T) Tool {
		tool := fakeGo(t, "")
		tool.Path = filepath.Join(t.TempDir(), "no-go")
		return tool
	}
	modFile := func(ctx context.Context, tool Tool) error { _, err := tool.ModFile(ctx, dir, nil); return err }
	deps := func(ctx context.Context, tool Tool) error {
		_, err := tool.Deps(ctx, dir, "./cmd/app", nil, nil)
		return err
	}
	runTool := func(ctx context.Context, tool Tool) error {
		return tool.RunTool(ctx, dir, ToolGomobile, "v0.1.0", nil, []string{"build", "-o=/x.apk", "./cmd/app"}, nil)
	}
	tests := []struct {
		name                           string
		fn                             func(context.Context, Tool) error
		start, fail, cancel, badAnswer string
	}{
		{"ModFile", modFile, "Tool.ModFile.GoModFileStartFailed", "Tool.ModFile.GoModFileFailed", "Tool.ModFile.GoModFileCancelled", "Tool.ModFile.GoModFileAnswerInvalid"},
		{"Deps", deps, "Tool.Deps.GoDepsStartFailed", "Tool.Deps.GoDepsFailed", "Tool.Deps.GoDepsCancelled", "Tool.Deps.GoDepsAnswerInvalid"},
		{"RunTool", runTool, "Tool.RunTool.GoRunToolStartFailed", "Tool.RunTool.GoRunToolFailed", "Tool.RunTool.GoRunToolCancelled", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, tt.fn(ctx, missing(t)), tt.start)
			errtest.Route(t, tt.fn(ctx, fakeGo(t, "echo broken >&2; exit 1")), tt.fail)
			errtest.Route(t, tt.fn(errtest.Cancelled(), fakeGo(t, "")), tt.cancel)
			if tt.badAnswer != "" {
				errtest.Route(t, tt.fn(ctx, fakeGo(t, "echo '{not json'")), tt.badAnswer)
			}
		})
	}
	_, err := fakeGo(t, "").ModFile(ctx, "relative", nil)
	errtest.Route(t, err, "Tool.ModFile.GoModFileDirInvalid")
	_, err = fakeGo(t, "").Deps(ctx, dir, "-toolexec=evil", nil, nil)
	errtest.Route(t, err, "Tool.Deps.GoDepsArgInvalid")
	_, err = fakeGo(t, "").Deps(ctx, "relative", "./cmd/app", nil, nil)
	errtest.Route(t, err, "Tool.Deps.GoDepsArgInvalid")
	errtest.Route(t, fakeGo(t, "").RunTool(ctx, "relative", ToolGomobile, "v0.1.0", nil, nil, nil), "Tool.RunTool.GoRunToolArgInvalid")
}

func TestModFileAndDepsRead(t *testing.T) {
	ctx := context.Background()
	tool := fakeGo(t, `if [ "$1" = mod ]; then echo '{"Module":{"Path":"example.com/a"},"Require":[{"Path":"golang.org/x/mobile","Version":"v0.1.0","Indirect":true}],"Replace":[{"Old":{"Path":"x"},"New":{"Path":"../x"}}]}'; else printf '{"ImportPath":"a","CgoLDFLAGS":["-lm"]}\n{"ImportPath":"fmt","Standard":true}\n'; fi`)
	mf, err := tool.ModFile(ctx, t.TempDir(), nil)
	if err != nil || mf.Module.Path != "example.com/a" || len(mf.Require) != 1 || !mf.Require[0].Indirect || mf.Replace[0].New.Path != "../x" {
		t.Errorf("ModFile() = %+v, %v", mf, err)
	}
	deps, err := tool.Deps(ctx, t.TempDir(), "./a", storage.Env{"GOOS": "android"}, nil)
	if err != nil || len(deps) != 2 || deps[0].CgoLDFLAGS[0] != "-lm" || !deps[1].Standard {
		t.Errorf("Deps() = %+v, %v", deps, err)
	}
}

// realDir is dir without links, as pwd prints it (macOS's /var is a link).
func realDir(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}
