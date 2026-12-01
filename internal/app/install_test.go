package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// staging lists the staging folders left in the programs folder.
func staging(t *testing.T, bin string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(bin, stagingPattern))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func TestInstall(t *testing.T) {
	f := newFixture(t)
	f.appModule(t, "v1.0.0")
	a := f.open(t, nil)
	ctx := context.Background()
	var ev events

	results, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, ev.progress)
	if err != nil {
		t.Fatal(err)
	}
	want := []InstallResult{{
		Arg: "github.com/someone/app/cmd/app@latest", Name: "app", Package: "github.com/someone/app/cmd/app", After: "v1.0.0", Menu: "App",
		Warnings: []string{`soft.toml: the key "unknown" of an [[app]] is not known to this Soft and is left out`},
	}}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("Install() =\n%+v\nwant\n%+v", results, want)
	}
	arg := "github.com/someone/app/cmd/app@latest"
	if got := ev.stages(); strings.Join(got, "|") != strings.Join([]string{arg + " building", arg + " reading", arg + " installing", arg + " done"}, "|") {
		t.Errorf("stages = %q", got)
	}
	var lines []string
	for _, e := range ev.got {
		if o, ok := e.(Output); ok {
			lines = append(lines, o.Line)
		}
	}
	if len(lines) != 1 || lines[0] != "go: downloading github.com/someone/app v1.0.0" {
		t.Errorf("output = %q", lines)
	}
	bin := f.iso.Dirs.Bin
	if _, err := os.Stat(filepath.Join(bin, "app")); err != nil {
		t.Errorf("the program is not in the programs folder: %v", err)
	}
	if s := staging(t, bin); len(s) != 0 {
		t.Errorf("staging folders left: %v", s)
	}
	e := f.desk.Entries["io.github.someone.app"]
	if e.Exec != filepath.Join(bin, "app") || e.Name != "App" || e.Icon != "io.github.someone.app" || e.Program != "app" {
		t.Errorf("menu entry = %+v", e)
	}
	programs, err := a.Programs(ctx)
	if err != nil || len(programs) != 1 {
		t.Fatalf("Programs() = %v, %v", programs, err)
	}
	p := programs[0]
	if p.Version != "v1.0.0" || p.Query != "latest" || p.Module != "github.com/someone/app" || p.Missing || p.NoDesktop ||
		p.Desktop == nil || p.Desktop.ID != "io.github.someone.app" || len(p.Files) != 4 || !p.CheckedAt.Equal(f.now) ||
		!strings.HasSuffix(p.Desktop.Icon, "256x256/apps/io.github.someone.app.png") {
		t.Errorf("program = %+v %+v", p, p.Desktop)
	}

	t.Run("again, the same version", func(t *testing.T) {
		f.advance(time.Hour)
		results, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app@v1.0.0"}, InstallOptions{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if results[0].Before != "v1.0.0" || results[0].After != "v1.0.0" {
			t.Errorf("results = %+v", results)
		}
		got, _, _ := a.store.Get(ctx, "app")
		if !got.InstalledAt.Equal(f.now.Add(-time.Hour)) || !got.UpdatedAt.Equal(f.now) || got.Query != "v1.0.0" {
			t.Errorf("after the second install: %+v", got)
		}
	})
	t.Run("without a menu entry removes the one it had", func(t *testing.T) {
		results, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{NoDesktop: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if results[0].Menu != "" {
			t.Errorf("results = %+v", results)
		}
		got, _, _ := a.store.Get(ctx, "app")
		if !got.NoDesktop || got.Desktop != nil || len(got.Files) != 0 || len(f.desk.Files) != 0 {
			t.Errorf("after --no-desktop: %+v, fake files %v", got, f.desk.Files)
		}
		if calls := f.desk.Calls; calls[len(calls)-1] != "Remove app" {
			t.Errorf("desktop calls = %v", calls)
		}
	})
	t.Run("a missing program", func(t *testing.T) {
		if err := os.Remove(filepath.Join(bin, "app")); err != nil {
			t.Fatal(err)
		}
		programs, err := a.Programs(ctx)
		if err != nil || !programs[0].Missing {
			t.Errorf("Programs() = %+v, %v", programs, err)
		}
	})
}

func TestInstallAPatternAndTheFallback(t *testing.T) {
	f := newFixture(t)
	f.go_.add("example.com/tools", "v0.3.0", []string{"cmd/one", "cmd/two"}, map[string]string{
		"go.mod":                "module example.com/tools",
		"packaging/two.desktop": "[Desktop Entry]\nType=Application\nName=Two\nExec=evil\n",
		"packaging/logo.svg":    "<svg/>",
	})
	a := f.open(t, nil)
	results, err := a.Install(context.Background(), []string{"example.com/tools/...@v0.3"}, InstallOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Name != "one" || results[0].Menu != "" || results[1].Name != "two" || results[1].Menu != "Two" {
		t.Errorf("results = %+v", results)
	}
	if !strings.Contains(strings.Join(results[0].Warnings, "\n"), `"Exec" is left out`) {
		t.Errorf("warnings = %q", results[0].Warnings)
	}
	if e := f.desk.Entries["two"]; e.Exec != filepath.Join(f.iso.Dirs.Bin, "two") {
		t.Errorf("entry = %+v", e)
	}
}

func TestInstallSeveralArguments(t *testing.T) {
	f := newFixture(t)
	f.appModule(t, "v1.0.0")
	f.go_.add("example.com/b", "v1.0.0", []string{""}, map[string]string{"go.mod": "module example.com/b"})
	f.go_.add("example.com/c", "v1.0.0", []string{""}, map[string]string{"go.mod": "module example.com/c"})
	f.go_.failInstall["example.com/b"] = true
	f.go_.failInstall["example.com/c"] = true
	a := f.open(t, nil)
	results, err := a.Install(context.Background(), []string{"example.com/b", "github.com/someone/app/cmd/app", "example.com/c"}, InstallOptions{}, nil)
	if len(results) != 1 || results[0].Name != "app" {
		t.Errorf("results = %+v", results)
	}
	all := errors.All(err)
	if len(all) != 2 {
		t.Fatalf("errors = %v", all)
	}
	for _, e := range all {
		if !e.HasRoute("App.Install->App.installOne->App.installSteps->fakeGo.Install.FakeGoInstallFailed") {
			t.Errorf("route = %s", e.Route())
		}
	}
}

func TestInstallRefuses(t *testing.T) {
	ctx := context.Background()
	t.Run("a bad argument, before anything else", func(t *testing.T) {
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		a := f.open(t, nil)
		_, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app", "./local"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.Install->Parse.ArgumentLocalPath")
		if calls := f.go_.callsOf(); len(calls) != 0 {
			t.Errorf("the Go command was asked: %v", calls)
		}
	})
	t.Run("no argument", func(t *testing.T) {
		_, err := newFixture(t).open(t, nil).Install(ctx, nil, InstallOptions{}, nil)
		errtest.Route(t, err, "App.Install.InstallNoArguments")
	})
	t.Run("the lock is held", func(t *testing.T) {
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		a := f.open(t, nil)
		l, err := storage.Acquire(ctx, a.Dirs(), "gsoft")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Release() })
		_, err = a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil)
		meta := errtest.Route(t, err, "App.Install->App.lock->Acquire->acquire.Locked")
		if meta["program"] != "gsoft" {
			t.Errorf("metadata = %v", meta)
		}
	})
	t.Run("a name taken by another package", func(t *testing.T) {
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		f.go_.add("example.com/other", "v2.0.0", []string{"cmd/app"}, map[string]string{"go.mod": "module example.com/other"})
		a := f.open(t, nil)
		if _, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil); err != nil {
			t.Fatal(err)
		}
		_, err := a.Install(ctx, []string{"example.com/other/cmd/app"}, InstallOptions{}, nil)
		meta := errtest.Route(t, err, "App.installSteps->App.readBuilt.ProgramNameTaken")
		if meta["installed"] != "github.com/someone/app/cmd/app" {
			t.Errorf("metadata = %v", meta)
		}
		data, _ := os.ReadFile(filepath.Join(f.iso.Dirs.Bin, "app"))
		if !strings.Contains(string(data), "github.com/someone/app/cmd/app") {
			t.Error("the installed program was replaced")
		}
	})
	t.Run("the programs folder is unknown", func(t *testing.T) {
		f := newFixture(t)
		f.go_.noBinDir = true
		env := f.iso.Env.With(nil)
		delete(env, storage.EnvBinDir)
		a := f.open(t, func(o *Options) { o.Env = env })
		_, err := a.Install(ctx, []string{"example.com/x"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.Install->App.binDir.AppBinDirUnknown")
	})
}

func TestInstallFailuresChangeNothing(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		setup     func(f *fixture)
		wantRoute string
	}{
		{"go install fails", func(f *fixture) { f.go_.failInstall["github.com/someone/app"] = true },
			"App.installSteps->fakeGo.Install.FakeGoInstallFailed"},
		{"nothing is built", func(f *fixture) { f.go_.emptyInstall = true }, "App.installSteps->App.readBuilt.InstallNothingBuilt"},
		{"a built program cannot be read", func(f *fixture) {
			f.go_.afterInstall = func(dir string) { _ = os.WriteFile(filepath.Join(dir, "app"), []byte("not fake"), 0o755) }
		}, "App.readBuilt->fakeReadInfo.FakeReadInfoFailed"},
		{"the module cannot be downloaded", func(f *fixture) { f.go_.failDownload["github.com/someone/app"] = true },
			"App.installSteps->App.readModule->fakeGo.Download.FakeGoDownloadFailed"},
		{"the manifest is broken", func(f *fixture) {
			f.go_.modules["github.com/someone/app"].files["v1.0.0"]["soft.toml"] = "[[app]]\nname = \"x\"\n"
		}, "App.planMenus->For->Read->parse->readApp.ManifestCmdMissing"},
		{"an icon is broken", func(f *fixture) {
			f.go_.modules["github.com/someone/app"].files["v1.0.0"]["packaging/app-48.png"] = "not a png"
		}, "App.planMenus->Load.IconKindUnknown"},
		{"somebody else's menu entry is in the way", func(f *fixture) { f.desk.Foreign["io.github.someone.app.desktop"] = true },
			"App.planMenus->Fake.Check->Fake.check.FakeDesktopFileExists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.appModule(t, "v1.0.0")
			tt.setup(f)
			a := f.open(t, nil)
			var ev events
			_, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, ev.progress)
			errtest.Route(t, err, tt.wantRoute)
			if got := ev.stages(); got[len(got)-1] != "github.com/someone/app/cmd/app@latest failed" {
				t.Errorf("stages = %v", got)
			}
			if _, err := os.Stat(filepath.Join(f.iso.Dirs.Bin, "app")); !os.IsNotExist(err) {
				t.Error("the program was installed")
			}
			if s := staging(t, f.iso.Dirs.Bin); len(s) != 0 {
				t.Errorf("staging folders left: %v", s)
			}
			if programs, _ := a.Programs(ctx); len(programs) != 0 || len(f.desk.Entries) != 0 {
				t.Errorf("listed %v, entries %v", programs, f.desk.Entries)
			}
		})
	}
}

func TestInstallFailuresWhilePlacing(t *testing.T) {
	ctx := context.Background()
	t.Run("the menu entry cannot be written", func(t *testing.T) {
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		f.desk.InstallErr = true
		a := f.open(t, nil)
		_, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installSteps->App.place->Fake.Install.FakeDesktopInstallFailed")
		got, ok, _ := a.store.Get(ctx, "app")
		if !ok || got.Desktop != nil || len(got.Files) != 0 {
			t.Errorf("the program is not listed as it is: %+v %v", got, ok)
		}
	})
	t.Run("the old menu entry cannot be removed", func(t *testing.T) {
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		a := f.open(t, nil)
		if _, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil); err != nil {
			t.Fatal(err)
		}
		f.desk.RemoveErr = true
		_, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{NoDesktop: true}, nil)
		errtest.Route(t, err, "App.place->Fake.Remove.FakeDesktopRemoveFailed")
		got, _, _ := a.store.Get(ctx, "app")
		if got.Desktop == nil || len(got.Files) != 4 {
			t.Errorf("the files that are still there are not listed: %+v", got)
		}
	})
	t.Run("the program cannot be moved", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write anywhere")
		}
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		f.go_.afterInstall = func(dir string) { _ = os.Chmod(filepath.Dir(dir), 0o555) }
		a := f.open(t, nil)
		t.Cleanup(func() { _ = os.Chmod(f.iso.Dirs.Bin, 0o755) })
		_, err := a.Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.place.InstallMoveFailed")
	})
	t.Run("the programs folder cannot be made", func(t *testing.T) {
		f := newFixture(t)
		if err := os.WriteFile(f.iso.Dirs.Bin, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		f.appModule(t, "v1.0.0")
		_, err := f.open(t, nil).Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installSteps.InstallBinDirFailed")
	})
	t.Run("the staging folder cannot be made", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write anywhere")
		}
		f := newFixture(t)
		if err := os.MkdirAll(f.iso.Dirs.Bin, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f.iso.Dirs.Bin, 0o755) })
		f.appModule(t, "v1.0.0")
		_, err := f.open(t, nil).Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installSteps.InstallStagingFailed")
	})
	t.Run("the staging folder cannot be listed", func(t *testing.T) {
		f := newFixture(t)
		f.appModule(t, "v1.0.0")
		f.go_.afterInstall = func(dir string) { _ = os.RemoveAll(dir) }
		_, err := f.open(t, nil).Install(ctx, []string{"github.com/someone/app/cmd/app"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installSteps->App.readBuilt.InstallListFailed")
	})
}

func TestOpen(t *testing.T) {
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := Open(errtest.Cancelled(), Options{})
		errtest.Route(t, err, "Open.AppOpenCancelled")
	})
	t.Run("no HOME", func(t *testing.T) {
		_, err := Open(context.Background(), Options{Env: storage.Env{}})
		errtest.Route(t, err, "Open->Resolve.StorageHomeUnknown")
	})
	t.Run("the log file of the state folder", func(t *testing.T) {
		f := newFixture(t)
		a, err := Open(context.Background(), Options{Program: "soft", Env: f.iso.Env, LogLevel: -4, Go: f.go_, Desktop: f.desk, ReadInfo: fakeReadInfo})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(f.iso.Dirs.LogFile())
		if err != nil || !strings.Contains(string(data), `"msg":"opened"`) {
			t.Errorf("log = %s, %v", data, err)
		}
	})
	t.Run("a database that cannot be read", func(t *testing.T) {
		f := newFixture(t)
		if err := os.WriteFile(f.iso.Dirs.DatabaseFile(), []byte("not a database, but text that is long enough to look like a header"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Open(context.Background(), Options{Program: "soft", Env: f.iso.Env, Go: f.go_})
		errtest.Route(t, err, "Open->Open->open->Store.conn.StoreOpenFailed")
	})
	t.Run("the Go command is found in PATH", func(t *testing.T) {
		f := newFixture(t)
		env := f.iso.Env.With(storage.Env{"PATH": t.TempDir()})
		a := f.open(t, func(o *Options) { o.Go, o.Env = nil, env })
		_, err := a.Install(context.Background(), []string{"example.com/x"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.Install->App.goTool->App.baseTool->Find.GoNotInPath")
	})
}
