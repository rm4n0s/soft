package desktop

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/storage"
)

func TestRenderPlistGolden(t *testing.T) {
	tests := []struct {
		name    string
		entry   Entry
		hasIcon bool
	}{
		{"full", fullEntry(), true},
		{"minimal", Entry{ID: "tool", Program: "tool", Package: "example.com/tool", Exec: "/b/tool", Name: "Tool", Terminal: true}, false},
		{"quoted", Entry{ID: "odd_one", Program: "odd", Package: "example.com/odd", Exec: "/b/odd", Name: `R&D <"tools">`, Comment: "it's 'quoted'"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := RenderPlist(tt.entry, tt.hasIcon)
			golden(t, "Golden-"+tt.name+".plist", data)
			lintPlist(t, data)
		})
	}
}

func TestBundleName(t *testing.T) {
	long := strings.Repeat("é", 150)
	for _, tt := range []struct{ name, id, want string }{
		{"App", "app", "App"},
		{"Back/Slash: Two", "x", "Back-Slash- Two"},
		{"  .hidden ", "x", "hidden"},
		{"...", "the-id", "the-id"},
		{long, "x", strings.Repeat("é", 100)},
	} {
		if got := BundleName(Entry{Name: tt.name, ID: tt.id}); got != tt.want {
			t.Errorf("BundleName(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
	if got := bundleID("io.github.some_one.app"); got != "io.github.some-one.app" {
		t.Errorf("bundleID() = %q", got)
	}
}

func TestTerminalScript(t *testing.T) {
	if got := string(terminalScript("/Users/it's me/bin/tool")); got != "#!/bin/sh\nexec /usr/bin/open -a Terminal '/Users/it'\\''s me/bin/tool'\n" {
		t.Errorf("terminalScript() = %q", got)
	}
}

// bundleFixture is a Bundles over folders of the test's own, at a fixed time.
type bundleFixture struct {
	b    *Bundles
	dirs storage.Dirs
}

func newBundleFixture(t *testing.T) bundleFixture {
	t.Helper()
	root := t.TempDir()
	dirs := storage.Dirs{State: filepath.Join(root, "state"), Data: filepath.Join(root, "data"), Applications: filepath.Join(root, "Applications")}
	when := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	return bundleFixture{b: &Bundles{Dirs: dirs, Now: func() time.Time { return when }}, dirs: dirs}
}

// plan makes an icon plan of PNGs of the given sides in the theme.
func (f bundleFixture) plan(t *testing.T, id string, sides ...int) icons.Plan {
	var p icons.Plan
	for _, side := range sides {
		dir := filepath.Join(f.dirs.IconThemeDir(), strconv.Itoa(side)+"x"+strconv.Itoa(side), "apps")
		p.Files = append(p.Files, icons.Planned{Path: filepath.Join(dir, id+".png"), Data: pngOf(t, side, side)})
	}
	if len(sides) > 0 {
		p.Icon = id
	}
	return p
}

func (f bundleFixture) app(name string) string {
	return filepath.Join(f.dirs.Applications, name+".app")
}

func TestBundleInstallAndRemove(t *testing.T) {
	f := newBundleFixture(t)
	ctx := context.Background()
	e := fullEntry()
	app := f.app("App")
	files, err := f.b.Install(ctx, e, f.plan(t, e.ID, 16, 48, 256), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(app, "Contents", "Info.plist"),
		filepath.Join(app, "Contents", "MacOS", "app"),
		filepath.Join(app, "Contents", "Resources", e.ID+".icns"),
		filepath.Join(f.dirs.IconThemeDir(), "16x16", "apps", e.ID+".png"),
		filepath.Join(f.dirs.IconThemeDir(), "256x256", "apps", e.ID+".png"),
		filepath.Join(f.dirs.IconThemeDir(), "48x48", "apps", e.ID+".png"),
	}
	sort.Strings(want)
	if strings.Join(files, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Install() = %v", files)
	}
	if target, err := os.Readlink(filepath.Join(app, "Contents", "MacOS", "app")); err != nil || target != e.Exec {
		t.Errorf("the executable links to %q, %v", target, err)
	}
	plist, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil || string(plist) != string(RenderPlist(e, true)) {
		t.Errorf("the Info.plist is %s, %v", plist, err)
	}
	icns, _ := os.ReadFile(filepath.Join(app, "Contents", "Resources", e.ID+".icns"))
	if !strings.HasPrefix(string(icns), "icns") {
		t.Error("the icon is no icns")
	}
	if info, err := os.Stat(app); err != nil || !info.ModTime().Equal(f.b.Now()) {
		t.Errorf("the bundle was not touched: %v %v", info, err)
	}

	// An update without icons removes them and the icns, and the Info.plist no longer names one.
	files2, err := f.b.Install(ctx, e, icons.Plan{}, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(files2) != 2 || exists(filepath.Join(app, "Contents", "Resources")) || exists(want[3]) {
		t.Errorf("after the update: %v", files2)
	}
	if plist, _ := os.ReadFile(filepath.Join(app, "Contents", "Info.plist")); strings.Contains(string(plist), "CFBundleIconFile") {
		t.Error("the Info.plist names an icon that is gone")
	}

	if err := f.b.Remove(ctx, e.Program, files2); err != nil {
		t.Fatal(err)
	}
	if exists(app) {
		t.Error("the bundle was left")
	}
	if err := f.b.Remove(ctx, e.Program, files2); err != nil {
		t.Errorf("removing again: %v", err)
	}
}

func TestBundleOfATerminalProgram(t *testing.T) {
	f := newBundleFixture(t)
	e := Entry{ID: "tool", Program: "tool", Package: "example.com/tool", Exec: "/b/tool", Name: "Tool", Terminal: true}
	if _, err := f.b.Install(context.Background(), e, icons.Plan{}, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.app("Tool"), "Contents", "MacOS", "tool")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o755 {
		t.Fatalf("the executable: %v %v", info, err)
	}
	if data, _ := os.ReadFile(path); string(data) != string(terminalScript("/b/tool")) {
		t.Errorf("the executable is %q", data)
	}
}

func TestBundleNeverOverSomebodyElses(t *testing.T) {
	ctx := context.Background()
	e := fullEntry()
	t.Run("an app of that name", func(t *testing.T) {
		f := newBundleFixture(t)
		if err := os.MkdirAll(f.app("App"), 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := f.b.Install(ctx, e, f.plan(t, e.ID, 16), nil)
		errtest.Route(t, err, "Bundles.Install->Bundles.Check.BundleExists")
		if exists(filepath.Join(f.dirs.IconThemeDir(), "16x16", "apps", e.ID+".png")) {
			t.Error("an icon was written although the install failed")
		}
	})
	t.Run("an icon", func(t *testing.T) {
		f := newBundleFixture(t)
		plan := f.plan(t, e.ID, 16)
		if err := os.MkdirAll(filepath.Dir(plan.Files[0].Path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(plan.Files[0].Path, []byte("theirs"), 0o644); err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, f.b.Check(ctx, e, plan, nil), "Bundles.Check.BundleIconExists")
		if err := f.b.Check(ctx, e, plan, []string{plan.Files[0].Path}); err != nil {
			t.Errorf("an icon Soft's list holds: %v", err)
		}
	})
	t.Run("a bundle that is somebody else's by now is not removed", func(t *testing.T) {
		f := newBundleFixture(t)
		files, err := f.b.Install(ctx, e, icons.Plan{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		plist := filepath.Join(f.app("App"), "Contents", "Info.plist")
		if err := os.WriteFile(plist, []byte("<plist>theirs</plist>\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := f.b.Remove(ctx, e.Program, files); err != nil {
			t.Fatal(err)
		}
		if !exists(plist) || !exists(filepath.Join(f.app("App"), "Contents", "MacOS", "app")) {
			t.Error("their bundle was changed")
		}
	})
}

func TestBundleRefusals(t *testing.T) {
	ctx := context.Background()
	f := newBundleFixture(t)
	good := fullEntry()
	bad := func(change func(*Entry)) Entry {
		e := good
		change(&e)
		return e
	}
	for _, tt := range []struct {
		name  string
		entry Entry
		route string
	}{
		{"an id with a slash", bad(func(e *Entry) { e.ID = "../evil" }), "validEntry.DesktopIDInvalid"},
		{"a program with a slash", bad(func(e *Entry) { e.Program = "a/b" }), "validEntry.DesktopProgramNameInvalid"},
		{"a relative Exec", bad(func(e *Entry) { e.Exec = "bin/app" }), "validEntry.DesktopExecPathInvalid"},
		{"a name on two lines", bad(func(e *Entry) { e.Name = "App\n</string>" }), "validEntry.DesktopEntryValueInvalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.b.Install(ctx, tt.entry, icons.Plan{}, nil)
			errtest.Route(t, err, "Bundles.Install->Bundles.Check->"+tt.route)
		})
	}
	t.Run("an icon planned outside the icon folders", func(t *testing.T) {
		plan := icons.Plan{Files: []icons.Planned{{Path: filepath.Join(f.dirs.Applications, "x.png")}}}
		errtest.Route(t, f.b.Check(ctx, good, plan, nil), "Bundles.Check->Bundles.files.BundleIconPlanOutside")
	})
	t.Run("a file to remove outside the folders", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "precious")
		if err := os.WriteFile(outside, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		inside := filepath.Join(f.app("App"), "Contents", "Info.plist")
		for _, files := range [][]string{{outside}, {inside, outside}, {filepath.Join(f.dirs.Applications, "..", "x")}} {
			errtest.Route(t, f.b.Remove(ctx, "app", files), "Bundles.Remove->Bundles.removeFiles.BundleRemovePathOutside")
		}
		if !exists(outside) {
			t.Error("the file outside was removed")
		}
	})
	t.Run("cancelled contexts", func(t *testing.T) {
		errtest.Route(t, f.b.Check(errtest.Cancelled(), good, icons.Plan{}, nil), "Bundles.Check.BundleCheckCancelled")
		_, err := f.b.Install(errtest.Cancelled(), good, icons.Plan{}, nil)
		errtest.Route(t, err, "Bundles.Install.BundleInstallCancelled")
		errtest.Route(t, f.b.Remove(errtest.Cancelled(), "app", nil), "Bundles.Remove.BundleRemoveCancelled")
	})
}

func TestBundleFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	ctx := context.Background()
	e := fullEntry()
	readOnly := func(t *testing.T, dir string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	t.Run("a folder that cannot be made, and the icons written are taken back", func(t *testing.T) {
		f := newBundleFixture(t)
		if err := os.MkdirAll(filepath.Dir(f.dirs.Applications), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.dirs.Applications, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := f.b.Install(ctx, e, f.plan(t, e.ID, 16), nil)
		errtest.Route(t, err, "Bundles.Install.BundleDirCreateFailed")
		if exists(filepath.Join(f.dirs.IconThemeDir(), "16x16", "apps", e.ID+".png")) {
			t.Error("the icon written before the failure was left")
		}
	})
	t.Run("a link that cannot be made", func(t *testing.T) {
		f := newBundleFixture(t)
		readOnly(t, filepath.Join(f.app("App"), "Contents", "MacOS"))
		owned := []string{filepath.Join(f.app("App"), "Contents", "Info.plist")}
		_, err := f.b.Install(ctx, e, icons.Plan{}, owned)
		errtest.Route(t, err, "Bundles.Install->linkAtomic.BundleLinkFailed")
	})
	t.Run("a link that cannot be put in place", func(t *testing.T) {
		f := newBundleFixture(t)
		executable := filepath.Join(f.app("App"), "Contents", "MacOS", "app")
		if err := os.MkdirAll(filepath.Join(executable, "full"), 0o755); err != nil {
			t.Fatal(err)
		}
		owned := []string{filepath.Join(f.app("App"), "Contents", "Info.plist"), executable}
		_, err := f.b.Install(ctx, e, icons.Plan{}, owned)
		errtest.Route(t, err, "Bundles.Install->linkAtomic.BundleLinkRenameFailed")
	})
	t.Run("a file that cannot be removed", func(t *testing.T) {
		f := newBundleFixture(t)
		files, err := f.b.Install(ctx, e, f.plan(t, e.ID, 16), nil)
		if err != nil {
			t.Fatal(err)
		}
		readOnly(t, filepath.Join(f.dirs.IconThemeDir(), "16x16", "apps"))
		errtest.Route(t, f.b.Remove(ctx, e.Program, files), "Bundles.Remove->Bundles.removeFiles.BundleRemoveFailed")
	})
	t.Run("a folder that cannot be looked into", func(t *testing.T) {
		f := newBundleFixture(t)
		if err := os.MkdirAll(f.dirs.Applications, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(f.dirs.Applications, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f.dirs.Applications, 0o755) })
		errtest.Route(t, f.b.Check(ctx, e, icons.Plan{}, nil), "Bundles.Check.BundleCheckStatFailed")
	})
	t.Run("a bundle whose time cannot be set", func(t *testing.T) {
		f := newBundleFixture(t)
		f.b.chtimes = func(string, time.Time, time.Time) error { return os.ErrPermission }
		_, err := f.b.Install(ctx, e, icons.Plan{}, nil)
		errtest.Route(t, err, "Bundles.Install.BundleTouchFailed")
	})
	t.Run("a theme whose time cannot be set", func(t *testing.T) {
		f := newBundleFixture(t)
		files, err := f.b.Install(ctx, e, f.plan(t, e.ID, 16), nil)
		if err != nil {
			t.Fatal(err)
		}
		f.b.chtimes = func(string, time.Time, time.Time) error { return os.ErrPermission }
		errtest.Route(t, f.b.Remove(ctx, e.Program, files), "Bundles.Remove->Bundles.removeFiles.BundleThemeTouchFailed")
	})
}
