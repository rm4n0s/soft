package desktop

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/storage"
)

var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files of this package")

// golden compares data with the golden file of name, or rewrites it with -update-goldens.
func golden(t *testing.T, name string, data []byte) {
	t.Helper()
	path := filepath.Join("testdata", "goldens", name)
	if *updateGoldens {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-goldens to make it)", err)
	}
	if string(data) != string(want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", name, data, want)
	}
}

// validate runs desktop-file-validate on a menu entry when it is installed.
func validate(t *testing.T, data []byte, id string) {
	t.Helper()
	tool, err := exec.LookPath("desktop-file-validate")
	if err != nil {
		return
	}
	path := filepath.Join(t.TempDir(), id+".desktop")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(tool, path).CombinedOutput()
	var problems []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" && !strings.Contains(line, ": hint: ") {
			problems = append(problems, line)
		}
	}
	if err != nil || len(problems) > 0 {
		t.Errorf("desktop-file-validate: %v\n%s", err, strings.Join(problems, "\n"))
	}
}

func fullEntry() Entry {
	return Entry{
		ID: "io.github.someone.app", Program: "app", Package: "github.com/someone/app/cmd/app",
		Exec: "/home/someone/go/bin/app", Name: "App", Comment: "What it does, in one line",
		Categories: []string{"Network", "RemoteAccess"}, Keywords: []string{"ssh", "server"},
		WMClass: "io.github.someone.app", Icon: "io.github.someone.app",
	}
}

func TestRenderGolden(t *testing.T) {
	tests := []struct {
		name  string
		entry Entry
	}{
		{"full", fullEntry()},
		{"minimal", Entry{ID: "tool", Program: "tool", Package: "example.com/tool", Exec: "/b/tool", Name: "Tool", Terminal: true}},
		{"quoted", Entry{
			ID: "odd", Program: "odd", Package: "example.com/odd", Exec: `/home/some one/100%/b$in/a"b\c`,
			Name: `Back\slash`, Comment: " leading space", Keywords: []string{"semi;colon"}, Icon: "/home/some one/.local/share/soft/icons/odd.png",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := Render(tt.entry)
			golden(t, "Golden-"+tt.name+".desktop", data)
			validate(t, data, tt.entry.ID)
		})
	}
}

func TestExecValue(t *testing.T) {
	for path, want := range map[string]string{
		"/usr/bin/app":    "/usr/bin/app",
		"/a b/app":        `"/a b/app"`,
		"/100%/app":       "/100%%/app",
		`/a"b/app`:        `"/a\\"b/app"`,
		"/a$b/app":        `"/a\\$b/app"`,
		"/a`b/app":        "\"/a\\\\`b/app\"",
		`/a\b/app`:        `"/a\\\\b/app"`,
		"/semi;colon/app": `"/semi;colon/app"`,
		"/tilde~/app":     `"/tilde~/app"`,
		"/Εφαρμογή/app":   "/Εφαρμογή/app",
	} {
		if got := execValue(path); got != want {
			t.Errorf("execValue(%q) = %s, want %s", path, got, want)
		}
	}
}

// fixture is an XDG over a data folder of the test's own, at a fixed time.
type fixture struct {
	x    *XDG
	dirs storage.Dirs
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	dirs := storage.Dirs{State: filepath.Join(root, "state"), Data: filepath.Join(root, "data")}
	when := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	return fixture{x: &XDG{Dirs: dirs, Now: func() time.Time { return when }}, dirs: dirs}
}

// plan makes an icon plan of files in the theme with the given sizes ("svg" for the SVG).
func (f fixture) plan(id string, sizes ...string) icons.Plan {
	var p icons.Plan
	for _, s := range sizes {
		path := filepath.Join(f.dirs.IconThemeDir(), s+"x"+s, "apps", id+".png")
		if s == "svg" {
			path = filepath.Join(f.dirs.IconThemeDir(), "scalable", "apps", id+".svg")
		}
		p.Files = append(p.Files, icons.Planned{Path: path, Data: []byte("icon " + s)})
	}
	if len(sizes) > 0 {
		p.Icon = id
	}
	return p
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestInstallAndRemove(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	e := fullEntry()
	entryPath := filepath.Join(f.dirs.ApplicationsDir(), e.ID+".desktop")

	files, err := f.x.Install(ctx, e, f.plan(e.ID, "16", "48", "svg"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 || !sort.StringsAreSorted(files) {
		t.Fatalf("Install() = %v", files)
	}
	for _, p := range files {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Errorf("%s: %v %v", p, info, err)
		}
	}
	data, err := os.ReadFile(entryPath)
	if err != nil || string(data) != string(Render(e)) {
		t.Errorf("the entry is %q, %v", data, err)
	}
	info, err := os.Stat(f.dirs.IconThemeDir())
	if err != nil || !info.ModTime().Equal(f.x.Now()) {
		t.Errorf("the theme folder was not touched: %v %v", info.ModTime(), err)
	}

	// An update without the 16 pixel icon removes it and keeps the rest.
	e.Name = "App 2"
	files2, err := f.x.Install(ctx, e, f.plan(e.ID, "48", "svg"), files)
	if err != nil {
		t.Fatal(err)
	}
	if len(files2) != 3 || exists(filepath.Join(f.dirs.IconThemeDir(), "16x16", "apps", e.ID+".png")) {
		t.Errorf("after the update: %v", files2)
	}
	data, _ = os.ReadFile(entryPath)
	if !strings.Contains(string(data), "Name=App 2\n") {
		t.Errorf("the entry was not rewritten: %s", data)
	}

	if err := f.x.Remove(ctx, e.Program, files2); err != nil {
		t.Fatal(err)
	}
	for _, p := range files2 {
		if exists(p) {
			t.Errorf("%s was not removed", p)
		}
	}
	// Removing again: the files are gone, which is no error.
	if err := f.x.Remove(ctx, e.Program, files2); err != nil {
		t.Fatal(err)
	}
}

func TestInstallAnIconOfItsOwn(t *testing.T) {
	f := newFixture(t)
	e := Entry{ID: "app", Program: "app", Package: "example.com/app", Exec: "/b/app", Name: "App"}
	own := filepath.Join(f.dirs.OwnIconsDir(), "app.png")
	e.Icon = own
	plan := icons.Plan{Files: []icons.Planned{{Path: own, Data: []byte("png")}}, Icon: own}
	files, err := f.x.Install(context.Background(), e, plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || !exists(own) {
		t.Errorf("Install() = %v", files)
	}
}

func TestNeverOverSomebodyElsesFile(t *testing.T) {
	ctx := context.Background()
	e := fullEntry()
	t.Run("a menu entry", func(t *testing.T) {
		f := newFixture(t)
		path := filepath.Join(f.dirs.ApplicationsDir(), e.ID+".desktop")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("theirs"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := f.x.Install(ctx, e, f.plan(e.ID, "48"), nil)
		errtest.Route(t, err, "XDG.Install->XDG.Check.DesktopEntryExists")
		if exists(filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps", e.ID+".png")) {
			t.Error("an icon was written although the install failed")
		}
		if data, _ := os.ReadFile(path); string(data) != "theirs" {
			t.Error("their entry was changed")
		}
	})
	t.Run("an icon", func(t *testing.T) {
		f := newFixture(t)
		icon := filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps", e.ID+".png")
		if err := os.MkdirAll(filepath.Dir(icon), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(icon, []byte("theirs"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := f.x.Check(ctx, e, f.plan(e.ID, "16", "48"), nil)
		errtest.Route(t, err, "XDG.Check.IconExists")
		// The same file is fine when Soft's list holds it for this program.
		if err := f.x.Check(ctx, e, f.plan(e.ID, "16", "48"), []string{icon}); err != nil {
			t.Error(err)
		}
	})
	t.Run("a link where an icon goes", func(t *testing.T) {
		f := newFixture(t)
		icon := filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps", e.ID+".png")
		if err := os.MkdirAll(filepath.Dir(icon), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/nonexistent", icon); err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, f.x.Check(ctx, e, f.plan(e.ID, "48"), nil), "XDG.Check.IconExists")
	})
	t.Run("an entry that is somebody else's by now is not removed", func(t *testing.T) {
		f := newFixture(t)
		files, err := f.x.Install(ctx, e, icons.Plan{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(files[0], []byte("[Desktop Entry]\nName=Theirs\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := f.x.Remove(ctx, e.Program, files); err != nil {
			t.Fatal(err)
		}
		if !exists(files[0]) {
			t.Error("their entry was removed")
		}
	})
}

func TestRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	good := fullEntry()
	bad := func(change func(*Entry)) Entry {
		e := good
		change(&e)
		return e
	}
	tests := []struct {
		name      string
		entry     Entry
		wantRoute string
	}{
		{"an id with a slash", bad(func(e *Entry) { e.ID = "../evil" }), "validEntry.DesktopIDInvalid"},
		{"a hidden id", bad(func(e *Entry) { e.ID = ".x" }), "validEntry.DesktopIDInvalid"},
		{"a program with a slash", bad(func(e *Entry) { e.Program = "a/b" }), "validEntry.DesktopProgramNameInvalid"},
		{"a relative Exec", bad(func(e *Entry) { e.Exec = "bin/app" }), "validEntry.DesktopExecPathInvalid"},
		{"an Exec with ..", bad(func(e *Entry) { e.Exec = "/home/../bin/app" }), "validEntry.DesktopExecPathInvalid"},
		{"an Exec on two lines", bad(func(e *Entry) { e.Exec = "/bin/app\nExec=/bin/sh" }), "validEntry.DesktopExecPathInvalid"},
		{"a name on two lines", bad(func(e *Entry) { e.Name = "App\nExec=/bin/sh" }), "validEntry.DesktopEntryValueInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.x.Install(ctx, tt.entry, icons.Plan{}, nil)
			errtest.Route(t, err, "XDG.Install->XDG.Check->"+tt.wantRoute)
		})
	}
	t.Run("an icon planned outside the icon folders", func(t *testing.T) {
		plan := icons.Plan{Files: []icons.Planned{{Path: filepath.Join(f.dirs.Data, "applications", "x.png")}}}
		errtest.Route(t, f.x.Check(ctx, good, plan, nil), "XDG.Check->XDG.targets.DesktopIconPlanOutside")
	})
	t.Run("a file to remove outside the folders", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "precious")
		if err := os.WriteFile(outside, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		inside := filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps", "x.png")
		for _, files := range [][]string{{outside}, {inside, outside}, {filepath.Join(f.dirs.ApplicationsDir(), "..", "..", "x")}} {
			errtest.Route(t, f.x.Remove(ctx, "app", files), "XDG.Remove->XDG.removeFiles.DesktopRemovePathOutside")
		}
		if !exists(outside) {
			t.Error("the file outside was removed")
		}
	})
	t.Run("cancelled contexts", func(t *testing.T) {
		errtest.Route(t, f.x.Check(errtest.Cancelled(), good, icons.Plan{}, nil), "XDG.Check.DesktopCheckCancelled")
		_, err := f.x.Install(errtest.Cancelled(), good, icons.Plan{}, nil)
		errtest.Route(t, err, "XDG.Install.DesktopInstallCancelled")
		errtest.Route(t, f.x.Remove(errtest.Cancelled(), "app", nil), "XDG.Remove.DesktopRemoveCancelled")
	})
}

func TestFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	ctx := context.Background()
	e := fullEntry()
	t.Run("a folder that cannot be made, and the icons written are taken back", func(t *testing.T) {
		f := newFixture(t)
		if err := os.MkdirAll(f.dirs.Data, 0o755); err != nil {
			t.Fatal(err)
		}
		// applications is a file, so the entry's folder cannot be made.
		if err := os.WriteFile(f.dirs.ApplicationsDir(), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := f.x.Install(ctx, e, f.plan(e.ID, "48"), nil)
		errtest.Route(t, err, "XDG.Install.func2.DesktopDirCreateFailed")
		if exists(filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps", e.ID+".png")) {
			t.Error("the icon written before the failure was left")
		}
	})
	t.Run("a write that fails", func(t *testing.T) {
		f := newFixture(t)
		dir := filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		_, err := f.x.Install(ctx, e, f.plan(e.ID, "48"), nil)
		errtest.Route(t, err, "XDG.Install.func2->WriteFileAtomic->writeFileAtomic.StorageWriteCreateFailed")
	})
	t.Run("a file that cannot be removed", func(t *testing.T) {
		f := newFixture(t)
		files, err := f.x.Install(ctx, e, f.plan(e.ID, "48"), nil)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps")
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		errtest.Route(t, f.x.Remove(ctx, e.Program, files), "XDG.Remove->XDG.removeFiles.DesktopRemoveFailed")
	})
	t.Run("an entry that cannot be read", func(t *testing.T) {
		f := newFixture(t)
		files, err := f.x.Install(ctx, e, icons.Plan{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(files[0], 0); err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, f.x.Remove(ctx, e.Program, files), "XDG.Remove->XDG.removeFiles->ReadFile.StorageFileOpenFailed")
	})
	t.Run("a folder that cannot be looked into", func(t *testing.T) {
		f := newFixture(t)
		if err := os.MkdirAll(f.dirs.ApplicationsDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(f.dirs.ApplicationsDir(), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f.dirs.ApplicationsDir(), 0o755) })
		errtest.Route(t, f.x.Check(ctx, e, icons.Plan{}, nil), "XDG.Check.DesktopCheckStatFailed")
	})
	t.Run("a theme folder whose time cannot be set", func(t *testing.T) {
		f := newFixture(t)
		f.x.chtimes = func(string, time.Time, time.Time) error { return os.ErrPermission }
		_, err := f.x.Install(ctx, e, f.plan(e.ID, "48"), nil)
		errtest.Route(t, err, "XDG.Install->XDG.touchTheme.DesktopTouchFailed")
	})
}
