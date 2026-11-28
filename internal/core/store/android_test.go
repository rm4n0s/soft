package store

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// androidApp is an app of a phone, installed at when.
func androidApp(device, appID, name string) AndroidApp {
	return AndroidApp{Device: device, AppID: appID, Name: name, Label: "Label of " + name, Model: "Pixel 9",
		Package: "github.com/someone/" + name + "/cmd/" + name, Module: "github.com/someone/" + name, Version: "v1.0.0", Query: "latest",
		Toolchain: "go1.27.4", Tool: "glutter-android v1.17.16", InstalledAt: when, UpdatedAt: when}
}

// version3 is the schema of version 3, as Soft 0.10 wrote it, with a program, its menu file, a
// setting and a report.
const version3 = `
CREATE TABLE programs (
  name TEXT PRIMARY KEY, package TEXT NOT NULL, module TEXT NOT NULL, version TEXT NOT NULL, query TEXT NOT NULL,
  toolchain TEXT NOT NULL, path TEXT NOT NULL, installed_at TEXT NOT NULL, updated_at TEXT NOT NULL,
  no_desktop INTEGER NOT NULL DEFAULT 0, desktop_id TEXT, desktop_name TEXT, desktop_comment TEXT, desktop_terminal INTEGER,
  desktop_icon TEXT, available_version TEXT, checked_at TEXT, kind TEXT NOT NULL DEFAULT 'go'
) STRICT;
CREATE TABLE files (program TEXT NOT NULL REFERENCES programs(name) ON DELETE CASCADE, path TEXT NOT NULL, PRIMARY KEY (program, path)) STRICT, WITHOUT ROWID;
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT, WITHOUT ROWID;
CREATE TABLE reports (
  module TEXT NOT NULL, kind TEXT NOT NULL, version TEXT NOT NULL, model TEXT NOT NULL, created_at TEXT NOT NULL,
  report TEXT NOT NULL, PRIMARY KEY (module, kind)
) STRICT, WITHOUT ROWID;
INSERT INTO programs (name, package, module, version, query, toolchain, path, installed_at, updated_at, desktop_id, desktop_name)
  VALUES ('viewer', 'github.com/someone/viewer/cmd/viewer', 'github.com/someone/viewer', 'v1.0.0', 'latest', 'go1.27.4', '/b/viewer',
  '2026-11-01T10:00:00Z', '2026-11-01T10:00:00Z', 'com.example.viewer', 'Viewer');
INSERT INTO files VALUES ('viewer', '/d/applications/com.example.viewer.desktop');
INSERT INTO settings VALUES ('llm.model', '"claude-opus-5-5"');
INSERT INTO reports VALUES ('github.com/someone/viewer', 'review', 'v1.0.0', 'claude-opus-5-5', '2026-11-02T10:00:00Z', '{"viewer":true}');
PRAGMA user_version = 3;
`

func TestVersion3IsBroughtToTheLatest(t *testing.T) {
	ctx := context.Background()
	d := dirs(t)
	if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	exec(t, raw(t, d), version3)
	s := openStore(t, d)
	p, ok, err := s.Get(ctx, "viewer")
	if err != nil || !ok || p.Desktop == nil || p.Desktop.Name != "Viewer" || !reflect.DeepEqual(p.Files, []string{"/d/applications/com.example.viewer.desktop"}) {
		t.Errorf("the program after the migration: %+v, %v, %v", p, ok, err)
	}
	if reports, err := s.Reports(ctx, viewerModule); err != nil || len(reports) != 1 || reports[0].JSON != `{"viewer":true}` {
		t.Errorf("the reports after the migration: %+v, %v", reports, err)
	}
	if settings, err := s.Settings(ctx); err != nil || settings["llm.model"] != `"claude-opus-5-5"` {
		t.Errorf("the settings after the migration: %v, %v", settings, err)
	}
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || len(apps) != 0 {
		t.Errorf("AndroidApps() = %+v, %v", apps, err)
	}
	if err := s.PutAndroidApp(ctx, androidApp("SERIAL1", "io.example.viewer", "viewer")); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := raw(t, d).QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion {
		t.Errorf("user_version = %d, %v", version, err)
	}
}

func TestAPhonesApps(t *testing.T) {
	ctx := context.Background()
	s := openStore(t, dirs(t))
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || apps != nil {
		t.Fatalf("AndroidApps() without a database = %+v, %v", apps, err)
	}
	if devices, err := s.AndroidDevices(ctx); err != nil || devices != nil {
		t.Fatalf("AndroidDevices() without a database = %+v, %v", devices, err)
	}
	notes := androidApp("SERIAL1", "io.example.notes", "notes")
	viewer := androidApp("SERIAL1", "io.example.viewer", "viewer")
	other := androidApp("SERIAL2", "io.example.notes", "notes")
	other.Model = "Galaxy S30"
	for _, a := range []AndroidApp{viewer, notes, other} {
		if err := s.PutAndroidApp(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	apps, err := s.AndroidApps(ctx, "SERIAL1")
	if err != nil || !reflect.DeepEqual(apps, []AndroidApp{notes, viewer}) {
		t.Fatalf("AndroidApps(SERIAL1) = %+v, %v", apps, err)
	}
	// Replaced: a newer version, seen on the phone under a new model name.
	updated := notes
	updated.Version, updated.UpdatedAt, updated.Model, updated.Tool = "v1.1.0", when.Add(time.Hour), "Pixel 9 Pro", "gomobile v0.0.0-20261101000000-abcdef123456"
	if err := s.PutAndroidApp(ctx, updated); err != nil {
		t.Fatal(err)
	}
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || len(apps) != 2 || !reflect.DeepEqual(apps[0], updated) {
		t.Fatalf("AndroidApps(SERIAL1) after the update = %+v, %v", apps, err)
	}
	devices, err := s.AndroidDevices(ctx)
	if want := []AndroidDevice{{"SERIAL1", "Pixel 9 Pro"}, {"SERIAL2", "Galaxy S30"}}; err != nil || !reflect.DeepEqual(devices, want) {
		t.Errorf("AndroidDevices() = %+v, %v; want %+v", devices, err, want)
	}
	// The check's record is per phone.
	if err := s.SetAndroidChecked(ctx, "SERIAL2", "io.example.notes", "v1.2.0", when.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAndroidChecked(ctx, "SERIAL3", "io.example.notes", "v9", when); err != nil {
		t.Fatalf("a check of an app that is not there: %v", err)
	}
	two, err := s.AndroidApps(ctx, "SERIAL2")
	if err != nil || len(two) != 1 || two[0].AvailableVersion != "v1.2.0" || !two[0].CheckedAt.Equal(when.Add(2*time.Hour)) {
		t.Errorf("the second phone's app after its check: %+v, %v", two, err)
	}
	if one, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || one[0].AvailableVersion != "" || !one[0].CheckedAt.IsZero() {
		t.Errorf("the check of the second phone changed the first: %+v, %v", one, err)
	}
	if err := s.SetAndroidChecked(ctx, "SERIAL2", "io.example.notes", "", when.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if two, err := s.AndroidApps(ctx, "SERIAL2"); err != nil || two[0].AvailableVersion != "" {
		t.Errorf("an app up to date still has %q, %v", two[0].AvailableVersion, err)
	}
	// Removed from one phone only; removing it again is no error.
	for range 2 {
		if err := s.RemoveAndroidApp(ctx, "SERIAL1", "io.example.notes"); err != nil {
			t.Fatal(err)
		}
	}
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || len(apps) != 1 || apps[0].AppID != "io.example.viewer" {
		t.Errorf("AndroidApps(SERIAL1) after the removal = %+v, %v", apps, err)
	}
	if apps, err := s.AndroidApps(ctx, "SERIAL2"); err != nil || len(apps) != 1 {
		t.Errorf("the removal on one phone changed the other: %+v, %v", apps, err)
	}
	// A phone's apps are not programs of the computer.
	if programs, err := s.Programs(ctx); err != nil || len(programs) != 0 {
		t.Errorf("Programs() = %+v, %v", programs, err)
	}
}

func TestAndroidFailures(t *testing.T) {
	ctx := context.Background()
	t.Run("an app that is not whole", func(t *testing.T) {
		s := openStore(t, dirs(t))
		for _, change := range []func(*AndroidApp){
			func(a *AndroidApp) { a.Device = "" }, func(a *AndroidApp) { a.AppID = "" }, func(a *AndroidApp) { a.Name = "" },
			func(a *AndroidApp) { a.Label = "" }, func(a *AndroidApp) { a.Package = "" }, func(a *AndroidApp) { a.Module = "" },
			func(a *AndroidApp) { a.Version = "" }, func(a *AndroidApp) { a.Query = "" }, func(a *AndroidApp) { a.Tool = "" },
			func(a *AndroidApp) { a.InstalledAt = time.Time{} }, func(a *AndroidApp) { a.UpdatedAt = time.Time{} },
		} {
			a := androidApp("SERIAL1", "io.example.notes", "notes")
			change(&a)
			errtest.Route(t, s.PutAndroidApp(ctx, a), "Store.PutAndroidApp.StoreAndroidAppInvalid")
		}
		errtest.Route(t, s.RemoveAndroidApp(ctx, "", "io.example.notes"), "Store.RemoveAndroidApp.StoreRemoveAndroidAppIDInvalid")
		errtest.Route(t, s.RemoveAndroidApp(ctx, "SERIAL1", ""), "Store.RemoveAndroidApp.StoreRemoveAndroidAppIDInvalid")
		errtest.Route(t, s.SetAndroidChecked(ctx, "SERIAL1", "", "v2", when), "Store.SetAndroidChecked.StoreAndroidCheckedAppInvalid")
	})
	// gone makes a store with an app of a phone, then drops the table behind it.
	gone := func(t *testing.T) *Store {
		t.Helper()
		d := dirs(t)
		s := openStore(t, d)
		if err := s.PutAndroidApp(ctx, androidApp("SERIAL1", "io.example.notes", "notes")); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "DROP TABLE android_apps")
		return s
	}
	t.Run("the table is gone", func(t *testing.T) {
		s := gone(t)
		errtest.Route(t, s.PutAndroidApp(ctx, androidApp("SERIAL1", "io.example.notes", "notes")), "Store.PutAndroidApp.StorePutAndroidAppFailed")
		errtest.Route(t, s.RemoveAndroidApp(ctx, "SERIAL1", "io.example.notes"), "Store.RemoveAndroidApp.StoreRemoveAndroidAppFailed")
		errtest.Route(t, s.SetAndroidChecked(ctx, "SERIAL1", "io.example.notes", "v2", when), "Store.SetAndroidChecked.StoreAndroidCheckedFailed")
		_, err := s.AndroidApps(ctx, "SERIAL1")
		errtest.Route(t, err, "Store.AndroidApps.StoreAndroidAppsFailed")
		_, err = s.AndroidDevices(ctx)
		errtest.Route(t, err, "Store.AndroidDevices.StoreAndroidDevicesFailed")
	})
	t.Run("a row Soft cannot read", func(t *testing.T) {
		for _, column := range []string{"installed_at", "updated_at", "checked_at"} {
			d := dirs(t)
			s := openStore(t, d)
			if err := s.PutAndroidApp(ctx, androidApp("SERIAL1", "io.example.notes", "notes")); err != nil {
				t.Fatal(err)
			}
			exec(t, raw(t, d), "UPDATE android_apps SET "+column+" = 'yesterday'")
			_, err := s.AndroidApps(ctx, "SERIAL1")
			errtest.Route(t, err, "Store.AndroidApps.StoreAndroidAppRowInvalid")
		}
	})
}
