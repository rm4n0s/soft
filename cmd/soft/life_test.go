package main

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// fixtureFiles reads the files of a fixture module version under testdata/proxy.
func fixtureFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// buildSoft builds this program into a folder of the test, with the machine's module and build
// caches and no network: the modules it needs are in the module cache already.
func buildSoft(ctx context.Context, t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "soft")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOPROXY=off", "GOFLAGS=-mod=readonly", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// filesUnder lists the files under the folders, relative to root, sorted.
func filesUnder(t *testing.T, root string, dirs ...string) []string {
	t.Helper()
	var files []string
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(files)
	return files
}

// validate runs desktop-file-validate on a menu entry, when it is installed.

// TestLifeOfADesktopApplication walks the viewer of testdata/proxy through its life with the real
// soft program and the real Go command, over a proxy on disk, in isolated folders: install,
// list, a new version, check, update (the new version drops two icon sizes), remove. Nothing it
// installed is left afterwards.
func TestLifeOfADesktopApplication(t *testing.T) {
	gotooltest.Require(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	soft := buildSoft(ctx, t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	env := iso.Env.With(proxy.Env()).With(storage.Env{"PATH": iso.Dirs.Bin + string(os.PathListSeparator) + os.Getenv("PATH")})

	run := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, soft, args...)
		cmd.Env = env.List()
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("soft %s: %v\n%s%s", strings.Join(args, " "), err, out, stderr.String())
		}
		return string(out)
	}
	wants := func(step, out string, lines ...string) {
		t.Helper()
		for _, l := range lines {
			if !strings.Contains(out, l) {
				t.Errorf("%s: no %q in:\n%s", step, l, out)
			}
		}
	}
	programSays := func(want string) {
		t.Helper()
		out, err := exec.CommandContext(ctx, filepath.Join(iso.Dirs.Bin, "viewer")).Output()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Errorf("the installed viewer says %q, %v; want %q", out, err, want)
		}
	}
	entry := menuEntryFile(iso.Dirs)
	installed := func() []string {
		t.Helper()
		return filesUnder(t, iso.Root, iso.Dirs.Bin, iso.Dirs.ApplicationsDir(), filepath.Join(iso.Dirs.Data, "icons"), iso.Dirs.OwnIconsDir())
	}
	rel := func(path string) string {
		r, err := filepath.Rel(iso.Root, path)
		if err != nil {
			t.Fatal(err)
		}
		return filepath.ToSlash(r)
	}
	icon := func(size string) string {
		ext := ".png"
		if size == "scalable" {
			ext = ".svg"
		}
		return rel(filepath.Join(iso.Dirs.IconThemeDir(), size, "apps", "com.example.viewer"+ext))
	}

	proxy.Add(t, "example.com/viewer", "v1.0.0", fixtureFiles(t, filepath.Join("testdata", "proxy", "v1", "viewer", "v1.0.0")))
	wants("install", run("--quiet", "install", "example.com/viewer/cmd/viewer"), "installed viewer v1.0.0 (menu entry: Viewer)")
	programSays("viewer 1.0.0")
	if got, want := installed(), sorted([]string{rel(filepath.Join(iso.Dirs.Bin, "viewer")), icon("256x256"), icon("48x48"), icon("scalable")}, rels(rel, menuFiles(iso.Dirs, true))); !slices.Equal(got, want) {
		t.Errorf("installed files:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	data, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	wants("the menu entry", string(data), menuEntryLines(filepath.Join(iso.Dirs.Bin, "viewer"), "Looks at pictures", true)...)
	validate(ctx, t, entry)

	wants("list", run("list"), "viewer", "v1.0.0")

	proxy.Add(t, "example.com/viewer", "v1.1.0", fixtureFiles(t, filepath.Join("testdata", "proxy", "v2", "viewer", "v1.1.0")))
	wants("check", run("update", "--check"), "viewer  v1.0.0     v1.1.0  update available")

	wants("update", run("--quiet", "update"), "updated viewer v1.0.0 -> v1.1.0 (menu entry: Viewer)")
	programSays("viewer 1.1.0")
	if got, want := installed(), sorted([]string{rel(filepath.Join(iso.Dirs.Bin, "viewer")), icon("scalable")}, rels(rel, menuFiles(iso.Dirs, false))); !slices.Equal(got, want) {
		t.Errorf("files after the update (the PNG sizes are gone):\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	data, err = os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	wants("the updated menu entry", string(data), menuEntryLines(filepath.Join(iso.Dirs.Bin, "viewer"), "Looks at pictures, faster", false)...)
	validate(ctx, t, entry)
	wants("list after the update", run("list"), "viewer", "v1.1.0")

	wants("remove", run("remove", "viewer"), "removed viewer")
	if got := installed(); len(got) != 0 {
		t.Errorf("left after the remove:\n%s", strings.Join(got, "\n"))
	}
	if out := run("list"); strings.Contains(out, "viewer") {
		t.Errorf("the list after the remove still has the viewer:\n%s", out)
	}
}

// sorted returns the paths of both lists, sorted.
func sorted(some, more []string) []string {
	out := append(slices.Clone(some), more...)
	slices.Sort(out)
	return out
}

// rels returns the paths made relative by rel.
func rels(rel func(string) string, paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = rel(p)
	}
	return out
}
