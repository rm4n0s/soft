package binfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

func TestReadAProgramInstalledFromAModule(t *testing.T) {
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	proxy.Add(t, "example.com/hello", "v1.2.3", gotooltest.MainModule("example.com/hello", "hello", "hi", nil))
	env := iso.Env.With(proxy.Env())
	path, err := gotool.Find("", env)
	if err != nil {
		t.Fatal(err)
	}
	tool := gotool.Tool{Path: path, WorkDir: iso.Dirs.WorkDir(), Environ: env}
	if err := tool.Install(context.Background(), "example.com/hello/cmd/hello@latest", iso.Dirs.Bin, nil); err != nil {
		t.Fatal(err)
	}
	info, err := Read(context.Background(), filepath.Join(iso.Dirs.Bin, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Package != "example.com/hello/cmd/hello" || info.Module != "example.com/hello" || info.Version != "v1.2.3" ||
		!strings.HasPrefix(info.GoVersion, "go") {
		t.Errorf("Read() = %+v", info)
	}
}

func TestReadAProgramBuiltFromAFolder(t *testing.T) {
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	src := filepath.Join(iso.Root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	files := gotooltest.MainModule("example.com/local", "local", "hi", nil)
	for name, content := range map[string]string{"go.mod": files["go.mod"], "main.go": files["cmd/local/main.go"]} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(iso.Root, "local")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, ".")
	cmd.Dir = src
	cmd.Env = iso.Env.With(gotooltest.NewProxy(t).Env()).List()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
	_, err := Read(context.Background(), out)
	meta := errtest.Route(t, err, "Read.BinfoVersionMissing")
	if meta["module"] != "example.com/local" {
		t.Errorf("metadata = %v", meta)
	}
}

func TestReadRefuses(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "text")
	if err := os.WriteFile(text, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Run("a file that is not a Go program", func(t *testing.T) {
		_, err := Read(context.Background(), text)
		errtest.Route(t, err, "Read.BinfoReadFailed")
	})
	t.Run("a file that does not exist", func(t *testing.T) {
		_, err := Read(context.Background(), filepath.Join(dir, "missing"))
		errtest.Route(t, err, "Read.BinfoReadFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := Read(errtest.Cancelled(), text)
		errtest.Route(t, err, "Read.BinfoReadCancelled")
	})
	t.Run("a program built without a module", func(t *testing.T) {
		gotooltest.Require(t)
		iso := storagetest.Isolate(t)
		src := filepath.Join(iso.Root, "gopath", "src", "plain")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(iso.Root, "plain")
		cmd := exec.Command("go", "build", "-o", out, ".")
		cmd.Dir = src
		cmd.Env = iso.Env.With(gotooltest.NewProxy(t).Env()).With(map[string]string{"GO111MODULE": "off", "GOPATH": filepath.Join(iso.Root, "gopath")}).List()
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, output)
		}
		_, err := Read(context.Background(), out)
		errtest.Route(t, err, "Read.BinfoModuleMissing")
	})
}
