package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/desktop"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// executable makes a file that stands for the running gsoft.
func executable(t *testing.T) string {
	t.Helper()
	// The folder without links: the app takes the program's real path (macOS's /var is a link).
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "gsoft")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSettingsSetAndReadBack(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.open(t, nil)
	snap, err := a.Settings(ctx)
	if err != nil || snap.String(settings.UpdatesCheck) != settings.CheckNever {
		t.Fatalf("Settings() = %+v, %v", snap, err)
	}
	for key, value := range map[string]any{settings.TrayEnabled: true, settings.UpdatesCheck: settings.CheckWeekly,
		settings.NotifyUpdates: false, settings.UITheme: settings.ThemeDark} {
		if err := a.Set(ctx, key, value); err != nil {
			t.Fatal(err)
		}
	}
	// Setting the value it has changes nothing.
	if err := a.Set(ctx, settings.UITheme, settings.ThemeDark); err != nil {
		t.Fatal(err)
	}
	snap, err = f.open(t, nil).Settings(ctx)
	if err != nil || !snap.Bool(settings.TrayEnabled) || snap.String(settings.UpdatesCheck) != settings.CheckWeekly ||
		snap.Bool(settings.NotifyUpdates) || snap.String(settings.UITheme) != settings.ThemeDark {
		t.Errorf("read back: %+v, %v", snap, err)
	}
	errtest.Route(t, a.Set(ctx, "nope", true), "App.Set->Encode.SettingUnknown")
	errtest.Route(t, a.Set(ctx, settings.UITheme, "pink"), "App.Set->Encode.SettingInvalid")
	if err := a.SetLastCheck(ctx, f.now); err != nil {
		t.Fatal(err)
	}
	if snap, _ := a.Settings(ctx); !snap.LastCheck().Equal(f.now) {
		t.Errorf("LastCheck() = %v", snap.LastCheck())
	}
}

func TestSettingsWrongSavedValueIsLogged(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.open(t, nil)
	if err := a.store.SetSetting(ctx, settings.UITheme, `"pink"`); err != nil {
		t.Fatal(err)
	}
	snap, err := a.Settings(ctx)
	if err != nil || snap.String(settings.UITheme) != settings.ThemeSystem {
		t.Errorf("Settings() = %+v, %v", snap, err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(f.iso.Dirs.LogFile())
	if !strings.Contains(string(data), "follows its default") {
		t.Errorf("the log has no word of it: %s", data)
	}
}

func TestLoginStart(t *testing.T) {
	ctx := context.Background()
	entryOf := func(f *fixture) string { return filepath.Join(f.iso.Dirs.Autostart, desktop.AutostartFile) }
	t.Run("from gsoft, the running program", func(t *testing.T) {
		f := newFixture(t)
		exe := executable(t)
		a := f.open(t, func(o *Options) { o.Program, o.Executable = "gsoft", exe })
		if err := a.Set(ctx, settings.LoginStart, true); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(entryOf(f))
		if err != nil || !autostartStarts(data, exe) || !autostartIcon(data, "") {
			t.Errorf("the entry: %s, %v", data, err)
		}
		if snap, _ := a.Settings(ctx); !snap.Bool(settings.LoginStart) {
			t.Error("the setting was not saved")
		}
		if err := a.Set(ctx, settings.LoginStart, false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(entryOf(f)); !os.IsNotExist(err) {
			t.Error("the entry was not removed")
		}
	})
	t.Run("from soft, gsoft in the programs folder, with Soft's own icon", func(t *testing.T) {
		f := newFixture(t)
		f.go_.add("github.com/rm4n0s/soft", "v0.5.0", []string{"cmd/gsoft"}, map[string]string{
			"go.mod":             "module github.com/rm4n0s/soft",
			"soft.toml":          "[[app]]\ncmd = \"./cmd/gsoft\"\nname = \"Soft\"\nid = \"io.github.rm4n0s.soft\"\nicon = \"packaging/logo.svg\"\n",
			"packaging/logo.svg": "<svg/>",
		})
		a := f.open(t, nil)
		install(t, a, InstallOptions{}, "github.com/rm4n0s/soft/cmd/gsoft")
		if err := a.Set(ctx, settings.LoginStart, true); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(entryOf(f))
		gsoft := filepath.Join(f.iso.Dirs.Bin, "gsoft")
		if !autostartStarts(data, gsoft) || !autostartIcon(data, "io.github.rm4n0s.soft") {
			t.Errorf("the entry: %s", data)
		}
	})
	t.Run("gsoft is not installed: nothing is saved", func(t *testing.T) {
		f := newFixture(t)
		a := f.open(t, nil)
		errtest.Route(t, a.Set(ctx, settings.LoginStart, true), "App.Set->App.applyLoginStart->Autostart.Write.AutostartProgramMissing")
		if snap, _ := a.Settings(ctx); snap.Bool(settings.LoginStart) {
			t.Error("the setting was saved although its effect failed")
		}
	})
	t.Run("EnsureAutostart writes the entry again", func(t *testing.T) {
		f := newFixture(t)
		exe := executable(t)
		a := f.open(t, func(o *Options) { o.Program, o.Executable = "gsoft", exe })
		if err := a.EnsureAutostart(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(entryOf(f)); !os.IsNotExist(err) {
			t.Error("an entry was written while the setting is off")
		}
		if err := a.Set(ctx, settings.LoginStart, true); err != nil {
			t.Fatal(err)
		}
		moved := executable(t)
		b := f.open(t, func(o *Options) { o.Program, o.Executable = "gsoft", moved })
		if err := b.EnsureAutostart(ctx); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(entryOf(f))
		if !autostartStarts(data, moved) {
			t.Errorf("the entry was not written again: %s", data)
		}
		if err := os.Remove(entryOf(f)); err != nil {
			t.Fatal(err)
		}
		if err := b.EnsureAutostart(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(entryOf(f)); err != nil {
			t.Error("a missing entry was not written again")
		}
	})
}
