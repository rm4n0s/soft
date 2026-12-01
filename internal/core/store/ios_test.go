package store

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// iosApp is an app of an iPhone, signed by a team, installed at when.
func iosApp(device, appID, name string) IOSApp {
	return IOSApp{Device: device, AppID: appID, Name: name, Label: "Label of " + name, Model: "iPhone 12",
		Package: "github.com/someone/" + name + "/cmd/" + name, Module: "github.com/someone/" + name, Version: "v1.0.0", Query: "latest",
		Toolchain: "go1.27.4", Tool: "glutter-ios v1.17.16", Team: "ABCDE12345", ExpiresAt: when.Add(7 * 24 * time.Hour),
		InstalledAt: when, UpdatedAt: when}
}

// simApp is an app of a Simulator.
func simApp(device, appID, name string) IOSApp {
	a := iosApp(device, appID, name)
	a.Simulator, a.Team, a.ExpiresAt, a.Model = true, "", time.Time{}, "iPhone 17 Simulator"
	return a
}

// version5 is version 4 with the table of profiles and its first row, as Soft 0.17 wrote it.
const version5 = version4 + profilesTable + `
PRAGMA user_version = 5;
`

func TestVersion5IsBroughtToTheLatest(t *testing.T) {
	ctx := context.Background()
	d := dirs(t)
	if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	exec(t, raw(t, d), version5)
	s := openStore(t, d)
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || len(apps) != 1 {
		t.Errorf("the phone's apps after the migration: %+v, %v", apps, err)
	}
	if got, err := s.Profiles(ctx); err != nil || len(got) != 1 {
		t.Errorf("Profiles() after the migration = %+v, %v", got, err)
	}
	if apps, err := s.IOSApps(ctx, "UDID1"); err != nil || apps != nil {
		t.Errorf("IOSApps() after the migration = %+v, %v", apps, err)
	}
	if err := s.PutIOSApp(ctx, iosApp("UDID1", "io.example.notes", "notes")); err != nil {
		t.Fatalf("the new table: %v", err)
	}
	var version int
	if err := raw(t, d).QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion {
		t.Errorf("user_version = %d, %v", version, err)
	}
}

// version6 is version 5 with the table of the iOS apps, as Soft 0.19 and 0.20 wrote it.
const version6 = version5 + iosAppsTable + `
PRAGMA user_version = 6;
`

func TestVersion6IsBroughtTo7(t *testing.T) {
	ctx := context.Background()
	d := dirs(t)
	if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	exec(t, raw(t, d), version6)
	s := openStore(t, d)
	// The program that was there requires nothing, and keeps everything else.
	before, ok, err := s.Get(ctx, "viewer")
	if err != nil || !ok || before.Requires != nil || before.Module != "github.com/someone/viewer" || before.Desktop == nil {
		t.Fatalf("the program after the migration: %+v, %v, %v", before, ok, err)
	}
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || len(apps) != 1 {
		t.Errorf("the phone's apps after the migration: %+v, %v", apps, err)
	}
	// The new column takes what a program requires, and gives it back in its order.
	p := program("gapp", true)
	p.Requires = []string{"github.com/someone/gapp/cmd/app", "github.com/someone/gapp"}
	if err := s.Put(ctx, p); err != nil {
		t.Fatalf("the new column: %v", err)
	}
	if got, ok, err := s.Get(ctx, "gapp"); err != nil || !ok || !reflect.DeepEqual(got, p) {
		t.Errorf("Get() = %+v, %v, %v", got, ok, err)
	}
	// A program that is put again without them requires nothing.
	p.Requires = nil
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got, _, err := s.Get(ctx, "gapp"); err != nil || got.Requires != nil {
		t.Errorf("Requires after a put without them = %q, %v", got.Requires, err)
	}
	var version int
	if err := raw(t, d).QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 7 {
		t.Errorf("user_version = %d, %v", version, err)
	}
}

func TestAnIOSDevicesApps(t *testing.T) {
	ctx := context.Background()
	s := openStore(t, dirs(t))
	if apps, err := s.IOSApps(ctx, "UDID1"); err != nil || apps != nil {
		t.Fatalf("IOSApps() without a database = %+v, %v", apps, err)
	}
	if devices, err := s.IOSDevices(ctx); err != nil || devices != nil {
		t.Fatalf("IOSDevices() without a database = %+v, %v", devices, err)
	}
	notes := iosApp("UDID1", "io.example.notes", "notes")
	viewer := iosApp("UDID1", "io.example.viewer", "viewer")
	sim := simApp("SIM-UDID", "io.example.notes", "notes")
	for _, a := range []IOSApp{viewer, notes, sim} {
		if err := s.PutIOSApp(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	apps, err := s.IOSApps(ctx, "UDID1")
	if err != nil || !reflect.DeepEqual(apps, []IOSApp{notes, viewer}) {
		t.Fatalf("IOSApps(UDID1) = %+v, %v", apps, err)
	}
	if apps, err := s.IOSApps(ctx, "SIM-UDID"); err != nil || !reflect.DeepEqual(apps, []IOSApp{sim}) {
		t.Fatalf("IOSApps(SIM-UDID) = %+v, %v", apps, err)
	}
	// Replaced: renewed with a new profile, seen under a new name.
	renewed := notes
	renewed.ExpiresAt, renewed.UpdatedAt, renewed.Model = when.Add(9*24*time.Hour), when.Add(time.Hour), "Alex's iPhone 12"
	if err := s.PutIOSApp(ctx, renewed); err != nil {
		t.Fatal(err)
	}
	if apps, err := s.IOSApps(ctx, "UDID1"); err != nil || len(apps) != 2 || !reflect.DeepEqual(apps[0], renewed) {
		t.Fatalf("IOSApps(UDID1) after the renewal = %+v, %v", apps, err)
	}
	devices, err := s.IOSDevices(ctx)
	want := []IOSDevice{{UDID: "SIM-UDID", Model: "iPhone 17 Simulator", Simulator: true}, {UDID: "UDID1", Model: "Alex's iPhone 12"}}
	if err != nil || !reflect.DeepEqual(devices, want) {
		t.Errorf("IOSDevices() = %+v, %v; want %+v", devices, err, want)
	}
	// The check's record is per device.
	if err := s.SetIOSChecked(ctx, "SIM-UDID", "io.example.notes", "v1.2.0", when.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetIOSChecked(ctx, "UDID3", "io.example.notes", "v9", when); err != nil {
		t.Fatalf("a check of an app that is not there: %v", err)
	}
	got, err := s.IOSApps(ctx, "SIM-UDID")
	if err != nil || len(got) != 1 || got[0].AvailableVersion != "v1.2.0" || !got[0].CheckedAt.Equal(when.Add(2*time.Hour)) {
		t.Errorf("the Simulator's app after its check: %+v, %v", got, err)
	}
	if one, err := s.IOSApps(ctx, "UDID1"); err != nil || one[0].AvailableVersion != "" || !one[0].CheckedAt.IsZero() {
		t.Errorf("the check of the Simulator changed the iPhone: %+v, %v", one, err)
	}
	if err := s.SetIOSChecked(ctx, "SIM-UDID", "io.example.notes", "", when.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.IOSApps(ctx, "SIM-UDID"); err != nil || got[0].AvailableVersion != "" {
		t.Errorf("an app up to date still has %q, %v", got[0].AvailableVersion, err)
	}
	// Removed from one device only; removing it again is no error.
	for range 2 {
		if err := s.RemoveIOSApp(ctx, "UDID1", "io.example.notes"); err != nil {
			t.Fatal(err)
		}
	}
	if apps, err := s.IOSApps(ctx, "UDID1"); err != nil || len(apps) != 1 || apps[0].AppID != "io.example.viewer" {
		t.Errorf("IOSApps(UDID1) after the removal = %+v, %v", apps, err)
	}
	if apps, err := s.IOSApps(ctx, "SIM-UDID"); err != nil || len(apps) != 1 {
		t.Errorf("the removal on one device changed the other: %+v, %v", apps, err)
	}
	// They are not a phone's apps, nor programs of the computer.
	if devices, err := s.AndroidDevices(ctx); err != nil || len(devices) != 0 {
		t.Errorf("AndroidDevices() = %+v, %v", devices, err)
	}
	if programs, err := s.Programs(ctx); err != nil || len(programs) != 0 {
		t.Errorf("Programs() = %+v, %v", programs, err)
	}
}

func TestIOSFailures(t *testing.T) {
	ctx := context.Background()
	t.Run("an app that is not whole", func(t *testing.T) {
		s := openStore(t, dirs(t))
		for _, change := range []func(*IOSApp){
			func(a *IOSApp) { a.Device = "" }, func(a *IOSApp) { a.AppID = "" }, func(a *IOSApp) { a.Name = "" },
			func(a *IOSApp) { a.Label = "" }, func(a *IOSApp) { a.Package = "" }, func(a *IOSApp) { a.Module = "" },
			func(a *IOSApp) { a.Version = "" }, func(a *IOSApp) { a.Query = "" }, func(a *IOSApp) { a.Tool = "" },
			func(a *IOSApp) { a.InstalledAt = time.Time{} }, func(a *IOSApp) { a.UpdatedAt = time.Time{} },
			func(a *IOSApp) { a.Team = "" }, func(a *IOSApp) { a.ExpiresAt = time.Time{} },
			func(a *IOSApp) { a.Simulator = true },
		} {
			a := iosApp("UDID1", "io.example.notes", "notes")
			change(&a)
			errtest.Route(t, s.PutIOSApp(ctx, a), "Store.PutIOSApp.StoreIOSAppInvalid")
		}
		for _, change := range []func(*IOSApp){
			func(a *IOSApp) { a.Team = "ABCDE12345" }, func(a *IOSApp) { a.ExpiresAt = when },
		} {
			a := simApp("SIM-UDID", "io.example.notes", "notes")
			change(&a)
			errtest.Route(t, s.PutIOSApp(ctx, a), "Store.PutIOSApp.StoreIOSAppInvalid")
		}
		errtest.Route(t, s.RemoveIOSApp(ctx, "", "io.example.notes"), "Store.RemoveIOSApp.StoreRemoveIOSAppIDInvalid")
		errtest.Route(t, s.RemoveIOSApp(ctx, "UDID1", ""), "Store.RemoveIOSApp.StoreRemoveIOSAppIDInvalid")
		errtest.Route(t, s.SetIOSChecked(ctx, "UDID1", "", "v2", when), "Store.SetIOSChecked.StoreIOSCheckedAppInvalid")
	})
	t.Run("the table is gone", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := s.PutIOSApp(ctx, iosApp("UDID1", "io.example.notes", "notes")); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "DROP TABLE ios_apps")
		errtest.Route(t, s.PutIOSApp(ctx, iosApp("UDID1", "io.example.notes", "notes")), "Store.PutIOSApp.StorePutIOSAppFailed")
		errtest.Route(t, s.RemoveIOSApp(ctx, "UDID1", "io.example.notes"), "Store.RemoveIOSApp.StoreRemoveIOSAppFailed")
		errtest.Route(t, s.SetIOSChecked(ctx, "UDID1", "io.example.notes", "v2", when), "Store.SetIOSChecked.StoreIOSCheckedFailed")
		_, err := s.IOSApps(ctx, "UDID1")
		errtest.Route(t, err, "Store.IOSApps.StoreIOSAppsFailed")
		_, err = s.IOSDevices(ctx)
		errtest.Route(t, err, "Store.IOSDevices.StoreIOSDevicesFailed")
	})
	t.Run("a row Soft cannot read", func(t *testing.T) {
		for _, column := range []string{"installed_at", "updated_at", "expires_at", "checked_at"} {
			d := dirs(t)
			s := openStore(t, d)
			if err := s.PutIOSApp(ctx, iosApp("UDID1", "io.example.notes", "notes")); err != nil {
				t.Fatal(err)
			}
			exec(t, raw(t, d), "UPDATE ios_apps SET "+column+" = 'yesterday'")
			_, err := s.IOSApps(ctx, "UDID1")
			errtest.Route(t, err, "Store.IOSApps.StoreIOSAppRowInvalid")
		}
	})
}
