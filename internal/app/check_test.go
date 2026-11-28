package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// install installs arguments or fails the test.
func install(t *testing.T, a *App, opts InstallOptions, args ...string) {
	t.Helper()
	if _, err := a.Install(context.Background(), args, opts, nil); err != nil {
		t.Fatal(err)
	}
}

// states returns the states of check results, as "name state available".
func states(results []CheckResult) []string {
	var out []string
	for _, r := range results {
		out = append(out, r.Name+" "+string(r.State)+" "+r.Available)
	}
	return out
}

func TestCheck(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.appModule(t, "v1.0.0")
	for _, m := range []string{"example.com/pinned", "example.com/gone", "example.com/broken"} {
		f.go_.add(m, "v1.0.0", []string{""}, map[string]string{"go.mod": "module " + m})
	}
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, "github.com/someone/app/cmd/app", "example.com/pinned@v1.0.0", "example.com/gone", "example.com/broken")
	if err := os.Remove(filepath.Join(f.iso.Dirs.Bin, "gone")); err != nil {
		t.Fatal(err)
	}
	f.appModule(t, "v1.1.0")
	f.go_.add("example.com/pinned", "v1.2.0", []string{""}, map[string]string{"go.mod": "module example.com/pinned"})
	f.go_.failResolve["example.com/broken"] = true
	f.advance(time.Hour)
	before := len(f.go_.callsOf()) // the install asked whether its arguments are modules

	var ev events
	results, err := a.Check(ctx, nil, ev.progress)
	want := []string{"app outdated v1.1.0", "broken failed ", "gone missing v1.0.0", "pinned pinned v1.0.0"}
	if strings.Join(states(results), "|") != strings.Join(want, "|") {
		t.Errorf("states = %q", states(results))
	}
	appErr, ok := errors.FromError(err)
	if !ok || !appErr.HasRoute("App.Check->App.check->App.ask->App.ask.func2->fakeGo.Resolve.FakeGoResolveFailed") {
		t.Errorf("error = %v (%s)", err, appErr.Route())
	}
	if results[1].Err == nil {
		t.Error("the failed program has no error")
	}
	for _, c := range f.go_.callsOf()[before:] {
		if strings.Contains(c, "pinned") && strings.HasPrefix(c, "resolve") {
			t.Errorf("a pinned program was asked about: %s", c)
		}
	}
	stages := strings.Join(ev.stages(), "|")
	for _, s := range []string{"app resolving", "app done", "broken failed"} {
		if !strings.Contains(stages, s) {
			t.Errorf("stages %q have no %q", stages, s)
		}
	}
	// What was found is recorded; a failed question leaves what was there.
	app, _, _ := a.store.Get(ctx, "app")
	if app.AvailableVersion != "v1.1.0" || !app.CheckedAt.Equal(f.now) {
		t.Errorf("app = %+v", app)
	}
	broken, _, _ := a.store.Get(ctx, "broken")
	if !broken.CheckedAt.Equal(f.now.Add(-time.Hour)) {
		t.Errorf("broken = %+v", broken)
	}
	gone, _, _ := a.store.Get(ctx, "gone")
	if gone.AvailableVersion != "" {
		t.Errorf("gone = %+v", gone)
	}

	t.Run("one name", func(t *testing.T) {
		results, err := a.Check(ctx, []string{"app", "app"}, nil)
		if err != nil || len(results) != 1 || results[0].State != Outdated {
			t.Errorf("Check() = %+v, %v", results, err)
		}
	})
	t.Run("a name that is not installed", func(t *testing.T) {
		_, err := a.Check(ctx, []string{"app", "nobody"}, nil)
		errtest.Route(t, err, "App.Check->App.selectPrograms.ProgramNotInstalled")
	})
}

func TestCheckAsksOnceAndFourAtATime(t *testing.T) {
	f := newFixture(t)
	f.go_.add("example.com/tools", "v1.0.0", []string{"cmd/one", "cmd/two"}, map[string]string{"go.mod": "module example.com/tools"})
	var args []string
	for i := 0; i < 9; i++ {
		m := fmt.Sprintf("example.com/m%d", i)
		f.go_.add(m, "v1.0.0", []string{""}, map[string]string{"go.mod": "module " + m})
		args = append(args, m)
	}
	a := f.open(t, nil)
	install(t, a, InstallOptions{NoDesktop: true}, append(args, "example.com/tools/...")...)
	f.go_.resolveDelay = 30 * time.Millisecond
	if _, err := a.Check(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, c := range f.go_.callsOf() {
		if c == "resolve example.com/tools@latest" {
			asked++
		}
	}
	if asked != 1 {
		t.Errorf("the module of two programs was asked about %d times", asked)
	}
	if f.go_.maxInFlight > checkConcurrency || f.go_.maxInFlight < 2 {
		t.Errorf("questions at once: %d", f.go_.maxInFlight)
	}
}

func TestCheckTimeout(t *testing.T) {
	f := newFixture(t)
	f.go_.add("example.com/slow", "v1.0.0", []string{""}, map[string]string{"go.mod": "module example.com/slow"})
	a := f.open(t, func(o *Options) { o.CheckTimeout = 20 * time.Millisecond })
	install(t, a, InstallOptions{}, "example.com/slow")
	f.go_.resolveDelay = 5 * time.Second
	start := time.Now()
	results, err := a.Check(context.Background(), nil, nil)
	if time.Since(start) > 3*time.Second {
		t.Error("the question was not cut short")
	}
	errtest.Route(t, err, "App.ask.func2->fakeGo.Resolve.GoResolveCancelled")
	if results[0].State != CheckFailed {
		t.Errorf("results = %+v", results)
	}
}

func TestUpdate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.appModule(t, "v1.0.0")
	for _, m := range []string{"example.com/pinned", "example.com/plain", "example.com/broken"} {
		f.go_.add(m, "v1.0.0", []string{""}, map[string]string{"go.mod": "module " + m})
	}
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, "github.com/someone/app/cmd/app", "example.com/pinned@v1.0.0", "example.com/broken")
	install(t, a, InstallOptions{NoDesktop: true}, "example.com/plain")
	f.go_.add("github.com/someone/app", "v1.1.0", []string{"cmd/app"}, map[string]string{
		"go.mod":             "module github.com/someone/app",
		"soft.toml":          "[[app]]\ncmd = \"./cmd/app\"\nname = \"App 2\"\nid = \"io.github.someone.app\"\nicons = \"packaging/logo.svg\"\n",
		"packaging/logo.svg": "<svg/>",
	})
	for _, m := range []string{"example.com/pinned", "example.com/plain", "example.com/broken"} {
		f.go_.add(m, "v1.1.0", []string{""}, map[string]string{"go.mod": "module " + m})
	}
	f.go_.failInstall["example.com/broken"] = true
	f.advance(time.Hour)

	results, err := a.Update(ctx, nil, nil)
	got := map[string]UpdateResult{}
	for _, r := range results {
		got[r.Name] = r
	}
	if r := got["app"]; !r.Updated || r.Before != "v1.0.0" || r.After != "v1.1.0" || r.Menu != "App 2" {
		t.Errorf("app = %+v", r)
	}
	if r := got["pinned"]; r.Updated || r.State != Pinned || r.After != "v1.0.0" {
		t.Errorf("pinned = %+v", r)
	}
	if r := got["plain"]; !r.Updated || r.After != "v1.1.0" || r.Menu != "" {
		t.Errorf("plain = %+v", r)
	}
	if r := got["broken"]; r.Updated || r.Err == nil || r.After != "v1.0.0" {
		t.Errorf("broken = %+v", r)
	}
	errtest.Route(t, err, "App.Update->App.installOne->App.installSteps->fakeGo.Install.FakeGoInstallFailed")

	app, _, _ := a.store.Get(ctx, "app")
	if app.Version != "v1.1.0" || app.Query != "latest" || !app.InstalledAt.Equal(f.now.Add(-time.Hour)) || len(app.Files) != 2 {
		t.Errorf("app after the update = %+v", app)
	}
	if len(f.desk.Files) != 2 {
		t.Errorf("the icons of the old version are left: %v", f.desk.Files)
	}
	plain, _, _ := a.store.Get(ctx, "plain")
	if !plain.NoDesktop || plain.Desktop != nil {
		t.Errorf("--no-desktop was forgotten: %+v", plain)
	}

	t.Run("a missing program is installed again", func(t *testing.T) {
		if err := os.Remove(filepath.Join(f.iso.Dirs.Bin, "plain")); err != nil {
			t.Fatal(err)
		}
		results, err := a.Update(ctx, []string{"plain"}, nil)
		if err != nil || len(results) != 1 || results[0].State != Missing || !results[0].Updated {
			t.Errorf("Update() = %+v, %v", results, err)
		}
		if _, err := os.Stat(filepath.Join(f.iso.Dirs.Bin, "plain")); err != nil {
			t.Error(err)
		}
	})
	t.Run("nothing to do", func(t *testing.T) {
		results, err := a.Update(ctx, []string{"app"}, nil)
		if err != nil || results[0].Updated || results[0].State != UpToDate {
			t.Errorf("Update() = %+v, %v", results, err)
		}
	})
	t.Run("a name that is not installed", func(t *testing.T) {
		_, err := a.Update(ctx, []string{"nobody"}, nil)
		errtest.Route(t, err, "App.Update->App.selectPrograms.ProgramNotInstalled")
	})
	t.Run("a failed check", func(t *testing.T) {
		f.go_.failResolve["example.com/plain"] = true
		results, err := a.Update(ctx, []string{"plain", "app"}, nil)
		errtest.Route(t, err, "fakeGo.Resolve.FakeGoResolveFailed")
		if results[0].State != CheckFailed || results[0].Err == nil || results[1].State != UpToDate {
			t.Errorf("results = %+v", results)
		}
	})
}

func TestUpdateSeveralFailuresAreJoinedFlat(t *testing.T) {
	f := newFixture(t)
	for _, m := range []string{"example.com/a", "example.com/b", "example.com/c"} {
		f.go_.add(m, "v1.0.0", []string{""}, map[string]string{"go.mod": "module " + m})
	}
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, "example.com/a", "example.com/b", "example.com/c")
	f.go_.failResolve["example.com/a"] = true
	f.go_.failResolve["example.com/b"] = true
	for _, m := range []string{"example.com/c"} {
		f.go_.add(m, "v1.1.0", []string{""}, map[string]string{"go.mod": "module " + m})
	}
	f.go_.failInstall["example.com/c"] = true
	_, err := a.Update(context.Background(), nil, nil)
	all := errors.All(err)
	if len(all) != 3 {
		t.Fatalf("errors = %v", all)
	}
	if all[0].Tag != "FakeGoResolveFailed" || all[2].Tag != "FakeGoInstallFailed" {
		t.Errorf("tags = %s %s %s", all[0].Tag, all[1].Tag, all[2].Tag)
	}
}

func TestRemove(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.appModule(t, "v1.0.0")
	f.go_.add("example.com/b", "v1.0.0", []string{""}, map[string]string{"go.mod": "module example.com/b"})
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, "github.com/someone/app/cmd/app", "example.com/b")

	t.Run("a name that is not installed changes nothing", func(t *testing.T) {
		_, err := a.Remove(ctx, []string{"app", "nobody"}, nil)
		errtest.Route(t, err, "App.Remove->App.selectPrograms.ProgramNotInstalled")
		if programs, _ := a.Programs(ctx); len(programs) != 2 {
			t.Errorf("programs = %v", programs)
		}
	})
	t.Run("no name", func(t *testing.T) {
		_, err := a.Remove(ctx, nil, nil)
		errtest.Route(t, err, "App.Remove.RemoveNoNames")
	})
	t.Run("the menu entry cannot be removed", func(t *testing.T) {
		f.desk.RemoveErr = true
		removed, err := a.Remove(ctx, []string{"app"}, nil)
		f.desk.RemoveErr = false
		errtest.Route(t, err, "App.Remove->App.removeOne->Fake.Remove.FakeDesktopRemoveFailed")
		if len(removed) != 0 {
			t.Errorf("removed = %v", removed)
		}
	})
	t.Run("the program's file cannot be removed", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write anywhere")
		}
		if err := os.Chmod(f.iso.Dirs.Bin, 0o555); err != nil {
			t.Fatal(err)
		}
		_, err := a.Remove(ctx, []string{"b"}, nil)
		_ = os.Chmod(f.iso.Dirs.Bin, 0o755)
		errtest.Route(t, err, "App.Remove->App.removeOne.RemoveProgramFailed")
	})
	var ev events
	removed, err := a.Remove(ctx, []string{"app", "b"}, ev.progress)
	if err != nil || strings.Join(removed, " ") != "app b" {
		t.Fatalf("Remove() = %v, %v", removed, err)
	}
	if got := strings.Join(ev.stages(), "|"); got != "app removing|app done|b removing|b done" {
		t.Errorf("stages = %s", got)
	}
	for _, name := range []string{"app", "b"} {
		if _, err := os.Stat(filepath.Join(f.iso.Dirs.Bin, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", name)
		}
	}
	if programs, _ := a.Programs(ctx); len(programs) != 0 || len(f.desk.Files) != 0 || len(f.desk.Entries) != 0 {
		t.Errorf("left: %v %v %v", programs, f.desk.Files, f.desk.Entries)
	}
	t.Run("a program whose file is gone already", func(t *testing.T) {
		install(t, a, InstallOptions{}, "example.com/b")
		if err := os.Remove(filepath.Join(f.iso.Dirs.Bin, "b")); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Remove(ctx, []string{"b"}, nil); err != nil {
			t.Error(err)
		}
	})
}

func TestScenarioCheckUpdateRemoveWithTheRealGoCommand(t *testing.T) {
	a, proxy, iso := realApp(t)
	ctx := context.Background()
	proxy.Add(t, "example.com/tool", "v1.0.0", gotooltestModule("tool", "one"))
	if _, err := a.Install(ctx, []string{"example.com/tool/cmd/tool"}, InstallOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	proxy.Add(t, "example.com/tool", "v1.1.0", gotooltestModule("tool", "two"))
	results, err := a.Check(ctx, nil, nil)
	if err != nil || results[0].State != Outdated || results[0].Available != "v1.1.0" {
		t.Fatalf("Check() = %+v, %v", results, err)
	}
	updated, err := a.Update(ctx, nil, nil)
	if err != nil || !updated[0].Updated || updated[0].After != "v1.1.0" {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}
	removed, err := a.Remove(ctx, []string{"tool"}, nil)
	if err != nil || len(removed) != 1 {
		t.Fatalf("Remove() = %v, %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(iso.Dirs.Bin, "tool")); !os.IsNotExist(err) {
		t.Error("the program is still there")
	}
}
