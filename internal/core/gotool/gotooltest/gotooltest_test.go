package gotooltest

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestAdd(t *testing.T) {
	p := NewProxy(t)
	p.Add(t, "example.com/Upper/mod", "v1.1.0", MainModule("example.com/Upper/mod", "app", `say "hi"`, map[string]string{"README": "r"}))
	p.Add(t, "example.com/Upper/mod", "v1.0.0", MainModule("example.com/Upper/mod", "app", "old", nil))
	dir := filepath.Join(p.Dir, "example.com", "!upper", "mod", "@v")

	list, err := os.ReadFile(filepath.Join(dir, "list"))
	if err != nil {
		t.Fatal(err)
	}
	if string(list) != "v1.0.0\nv1.1.0\n" {
		t.Errorf("list = %q", list)
	}
	info, err := os.ReadFile(filepath.Join(dir, "v1.0.0.info"))
	if err != nil {
		t.Fatal(err)
	}
	if string(info) != `{"Version":"v1.0.0","Time":"2026-01-01T02:00:00Z"}` {
		t.Errorf("info = %s", info)
	}
	data, err := os.ReadFile(filepath.Join(dir, "v1.1.0.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	want := "example.com/Upper/mod@v1.1.0/README example.com/Upper/mod@v1.1.0/cmd/app/main.go example.com/Upper/mod@v1.1.0/go.mod"
	if strings.Join(names, " ") != want {
		t.Errorf("zip holds %q", names)
	}
	main := MainModule("m", "app", `say "hi"`, nil)["cmd/app/main.go"]
	if !strings.Contains(main, `fmt.Println("say \"hi\"")`) {
		t.Errorf("main.go = %s", main)
	}
}

func TestEnv(t *testing.T) {
	p := NewProxy(t)
	env := p.Env()
	if env["GOPROXY"] != "file://"+p.Dir || env["GOSUMDB"] != "off" || env["GOTOOLCHAIN"] != "local" || env["GOENV"] != "off" {
		t.Errorf("Env() = %v", env)
	}
	if !strings.HasPrefix(env["GOMODCACHE"], env["GOPATH"]) || !strings.Contains(env["GOFLAGS"], "-modcacherw") {
		t.Errorf("Env() = %v", env)
	}
}
