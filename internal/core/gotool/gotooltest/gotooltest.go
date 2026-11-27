// Package gotooltest runs the real Go command in tests without the network (docs/SPEC.md
// §18.1): it makes a module proxy on disk from fixture modules and gives the environment that
// points the Go command at it, with a module cache of the test's own.
package gotooltest

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of this package's errors.
const (
	TagNoGoMod     = "ProxyNoGoMod"
	TagWriteFailed = "ProxyWriteFailed"
	TagZipFailed   = "ProxyZipFailed"
	TagDirFailed   = "ProxyDirFailed"
	TagZipClose    = "ProxyZipCloseFailed"
)

// realGoCache is the machine's build cache, read once before any test changes HOME: it holds
// only compiled packages by their content, and without it every test would compile the runtime
// again. It is empty when the Go command is missing.
var realGoCache = func() string {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}()

// Require skips the test when the Go command is not in PATH.
func Require(t testing.TB) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the Go command is not installed")
	}
}

// Proxy is a module proxy in a folder (GOPROXY=file://...).
type Proxy struct {
	// Dir is the proxy's folder.
	Dir string
	// gopath is the GOPATH of the Go commands that use the proxy.
	gopath string
	// versions counts the versions added, so that each gets a later time.
	versions int
}

// NewProxy makes an empty proxy and a GOPATH under t.TempDir().
func NewProxy(t testing.TB) *Proxy {
	t.Helper()
	root := t.TempDir()
	p := &Proxy{Dir: filepath.Join(root, "proxy"), gopath: filepath.Join(root, "gopath")}
	for _, dir := range []string{p.Dir, p.gopath} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("gotooltest: %v", err)
		}
	}
	return p
}

// Env returns the variables that point the Go command at the proxy: no checksum database, no
// other toolchain, no go env file, a GOPATH and module cache of the test's own (with files that
// can be removed), and the machine's build cache. Add them to an isolated environment.
func (p *Proxy) Env() storage.Env {
	env := storage.Env{
		"GOPROXY":     "file://" + filepath.ToSlash(p.Dir),
		"GOSUMDB":     "off",
		"GONOSUMDB":   "",
		"GOPRIVATE":   "",
		"GOFLAGS":     "-modcacherw",
		"GOTOOLCHAIN": "local",
		"GOENV":       "off",
		"GOPATH":      p.gopath,
		"GOMODCACHE":  filepath.Join(p.gopath, "pkg", "mod"),
	}
	if realGoCache != "" {
		env["GOCACHE"] = realGoCache
	}
	return env
}

// Add puts a version of a module into the proxy. files maps a path in the module, with
// slashes, to its content; it must hold "go.mod". Each version added gets a time one hour after
// the one before.
func (p *Proxy) Add(t testing.TB, module, version string, files map[string]string) {
	t.Helper()
	p.versions++
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(p.versions) * time.Hour)
	if err := WriteVersion(p.Dir, module, version, files, when); err != nil {
		t.Fatalf("gotooltest: %v", err)
	}
}

// WriteVersion writes a version of a module into the proxy folder dir: its .info (with the time
// when), .mod and .zip files, and its line in the list of versions. files maps a path in the
// module, with slashes, to its content; it must hold "go.mod".
func WriteVersion(dir, module, version string, files map[string]string, when time.Time) error {
	mod, ok := files["go.mod"]
	if !ok {
		return errors.New(TagNoGoMod, "the module version has no go.mod", "module", module, "version", version)
	}
	vdir := filepath.Join(dir, filepath.FromSlash(escapePath(module)), "@v")
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		return errors.NewErr(TagDirFailed, err).SetMetadata("dir", vdir)
	}
	zipData, err := moduleZip(module, version, files)
	if err != nil {
		return err
	}
	info := `{"Version":"` + version + `","Time":"` + when.UTC().Format(time.RFC3339) + `"}`
	listPath := filepath.Join(vdir, "list")
	var versions []string
	if data, err := os.ReadFile(listPath); err == nil {
		versions = strings.Fields(string(data))
	}
	versions = append(versions, version)
	sort.Strings(versions)
	for name, data := range map[string][]byte{
		version + ".info": []byte(info), version + ".mod": []byte(mod), version + ".zip": zipData,
		"list": []byte(strings.Join(versions, "\n") + "\n"),
	} {
		if err := os.WriteFile(filepath.Join(vdir, name), data, 0o644); err != nil {
			return errors.NewErr(TagWriteFailed, err).SetMetadata("dir", vdir)
		}
	}
	return nil
}

// moduleZip makes the zip file of a module version: every file under "<module>@<version>/",
// and no entries for folders.
func moduleZip(module, version string, files map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(module + "@" + version + "/" + name)
		if err == nil {
			_, err = w.Write([]byte(files[name]))
		}
		if err != nil {
			return nil, errors.NewErr(TagZipFailed, err).SetMetadata("module", module, "file", name)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, errors.NewErr(TagZipClose, err).SetMetadata("module", module)
	}
	return buf.Bytes(), nil
}

// escapePath escapes a module path as the module proxy protocol does: an upper-case letter
// becomes "!" and the letter in lower case.
func escapePath(module string) string {
	var b strings.Builder
	for _, r := range module {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(r - 'A' + 'a')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// MainModule returns the files of a module with one main package at "cmd/<name>" that prints
// text, and any extra files given.
func MainModule(module, name, text string, extra map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":                   "module " + module + "\n\ngo 1.21\n",
		"cmd/" + name + "/main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(" + quote(text) + ") }\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	return files
}

// quote writes a Go string literal of plain text.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
