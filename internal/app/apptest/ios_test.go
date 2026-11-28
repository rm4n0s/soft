package apptest

import (
	"context"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
)

// iosFake is a fake with the fixed iOS devices, an unpaired and a disconnected one, and the
// fixed apps on each.
func iosFake() *Fake {
	f := NewFake(nil)
	f.SetIOSDevices(append(IOSDevices(),
		ios.Device{UDID: "00008110-0001020304050607", Name: "New iPhone", State: ios.StateUnpaired},
		ios.Device{UDID: "00008120-0001020304050607", Name: "Old iPhone", State: ios.StateDisconnected}))
	for _, d := range IOSDevices() {
		f.SetIOSApps(d.UDID, IOSDeviceApps(d.UDID, d.Name, d.Simulator))
	}
	return f
}

func TestTheFakesIOSDevices(t *testing.T) {
	ctx := context.Background()
	var asked []app.IOSQuestion
	yes := func(_ context.Context, q app.IOSQuestion) (bool, error) { asked = append(asked, q); return true, nil }
	no := func(context.Context, app.IOSQuestion) (bool, error) { return false, nil }
	f := iosFake()
	if devices, err := f.IOSDevices(ctx); err != nil || len(devices) != 6 {
		t.Fatalf("devices: %v, %v", devices, err)
	}
	results, err := f.IOSInstall(ctx, IPhoneUDID, []string{"example.com/maps/cmd/maps"}, app.IOSInstallOptions{Confirm: yes}, nil)
	if err != nil || len(results) != 1 || results[0].Name != "maps" || results[0].Device != "Alex’s iPhone" || results[0].Expires.IsZero() {
		t.Fatalf("install: %+v, %v", results, err)
	}
	if asked[0].Team != FakeTeam || asked[0].Simulator {
		t.Errorf("the question of a device: %+v", asked[0])
	}
	checked, err := f.IOSCheck(ctx, IPhoneUDID, nil, nil)
	if err != nil || len(checked) != 5 {
		t.Fatalf("check: %+v, %v", checked, err)
	}
	want := map[string]app.State{"clock": app.Expired, "editor": app.Expiring, "notes": app.UpToDate, "viewer": app.Outdated, "maps": app.UpToDate}
	for _, c := range checked {
		if c.State != want[c.Name] {
			t.Errorf("check of %s: %s, want %s", c.Name, c.State, want[c.Name])
		}
	}
	asked = nil
	updated, err := f.IOSUpdate(ctx, IPhoneUDID, []string{"clock", "viewer"}, yes, nil)
	if err != nil || len(updated) != 2 || !updated[0].Updated || !updated[1].Updated || updated[1].After != "v1.1.0" {
		t.Errorf("update: %+v, %v", updated, err)
	}
	if len(asked) != 2 || !asked[0].Renewal || asked[1].Renewal {
		t.Errorf("the questions of the update: %+v", asked)
	}
	if err := f.IOSOpen(ctx, IPhoneUDID, "clock"); err != nil {
		t.Errorf("open of a renewed app: %v", err)
	}
	removed, err := f.IOSRemove(ctx, IPhoneUDID, []string{"maps"}, nil)
	if err != nil || len(removed) != 1 {
		t.Errorf("remove: %v, %v", removed, err)
	}
	asked = nil
	if _, err := f.IOSInstall(ctx, SimulatorUDID, []string{"example.com/maps/cmd/maps"}, app.IOSInstallOptions{Confirm: yes}, nil); err != nil || !asked[0].Simulator || asked[0].Team != "" {
		t.Errorf("install on the Simulator: %v, %+v", err, asked)
	}
	if _, err := f.IOSTeam(ctx); err == nil {
		t.Error("a team without one")
	}
	f.SetIOSTeam(app.IOSTeamInfo{Team: FakeTeam, Found: []string{FakeTeam}})
	if team, err := f.IOSTeam(ctx); err != nil || team.Team != FakeTeam {
		t.Errorf("team: %+v, %v", team, err)
	}
	tests := []struct {
		name  string
		run   func() error
		route string
	}{
		{"install without a question", func() error {
			_, err := f.IOSInstall(ctx, IPhoneUDID, []string{"example.com/maps"}, app.IOSInstallOptions{}, nil)
			return err
		}, "Fake.IOSInstall.FakeIOSNotConfirmed"},
		{"install declined", func() error {
			_, err := f.IOSInstall(ctx, IPhoneUDID, []string{"example.com/maps"}, app.IOSInstallOptions{Confirm: no}, nil)
			return err
		}, "Fake.IOSInstall.FakeIOSDeclined"},
		{"update without a question", func() error {
			_, err := f.IOSUpdate(ctx, IPhoneUDID, []string{"editor"}, nil, nil)
			return err
		}, "Fake.IOSUpdate.FakeIOSUpdateNotConfirmed"},
		{"update declined", func() error {
			_, err := f.IOSUpdate(ctx, IPhoneUDID, []string{"editor"}, no, nil)
			return err
		}, "Fake.IOSUpdate.FakeIOSUpdateDeclined"},
		{"open of an app not in the list", func() error {
			return f.IOSOpen(ctx, IPhoneUDID, "nothing")
		}, "Fake.IOSOpen.FakeIOSOpenNotInList"},
		{"open of an expired app", func() error {
			f.SetIOSApps(IPhoneUDID, IOSDeviceApps(IPhoneUDID, "Alex’s iPhone", false))
			return f.IOSOpen(ctx, IPhoneUDID, "clock")
		}, "Fake.IOSOpen.FakeIOSAppExpired"},
		{"a device not found", func() error {
			return f.IOSOpen(ctx, "GONE", "notes")
		}, "Fake.IOSOpen->Fake.iosDevice.FakeIOSDeviceNotFound"},
		{"Developer Mode off", func() error {
			_, err := f.IOSRemove(ctx, IPadUDID, []string{"notes"}, nil)
			return err
		}, "Fake.IOSRemove->Fake.iosDevice.FakeIOSDeveloperModeOff"},
		{"an unpaired device", func() error {
			_, err := f.IOSUpdate(ctx, "00008110-0001020304050607", nil, yes, nil)
			return err
		}, "Fake.IOSUpdate->Fake.iosDevice.FakeIOSDeviceUnpaired"},
		{"a disconnected device", func() error {
			_, err := f.IOSInstall(ctx, "00008120-0001020304050607", []string{"example.com/maps"}, app.IOSInstallOptions{Confirm: yes}, nil)
			return err
		}, "Fake.IOSInstall->Fake.iosDevice.FakeIOSDeviceDisconnected"},
		{"no team", func() error {
			f.SetIOSTeam(app.IOSTeamInfo{})
			_, err := f.IOSTeam(ctx)
			return err
		}, "Fake.IOSTeam.FakeIOSNoTeam"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, tt.run(), tt.route)
		})
	}
}
