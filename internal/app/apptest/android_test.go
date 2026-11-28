package apptest

import (
	"context"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// phoneFake is a fake with the fixed phones, an offline one, and the fixed apps on each.
func phoneFake() *Fake {
	f := NewFake(nil)
	f.SetPhones(append(Phones(), android.Phone{Serial: "OFF1", State: android.StateOffline}))
	for _, p := range Phones() {
		f.SetPhoneApps(p.Serial, PhoneApps(p.Serial, p.Model))
	}
	return f
}

func TestTheFakesPhones(t *testing.T) {
	ctx := context.Background()
	yes := func(context.Context, app.AndroidQuestion) (bool, error) { return true, nil }
	no := func(context.Context, app.AndroidQuestion) (bool, error) { return false, nil }
	f := phoneFake()
	results, err := f.AndroidInstall(ctx, PixelSerial, []string{"example.com/clock/cmd/clock"}, app.AndroidInstallOptions{Confirm: yes}, nil)
	if err != nil || len(results) != 1 || results[0].Name != "clock" || results[0].Phone != "Pixel 9" {
		t.Fatalf("install: %+v, %v", results, err)
	}
	checked, err := f.AndroidCheck(ctx, PixelSerial, []string{"viewer"}, nil)
	if err != nil || len(checked) != 1 || checked[0].State != app.Outdated {
		t.Errorf("check: %+v, %v", checked, err)
	}
	updated, err := f.AndroidUpdate(ctx, PixelSerial, []string{"viewer"}, yes, nil)
	if err != nil || len(updated) != 1 || !updated[0].Updated || updated[0].After != "v1.1.0" {
		t.Errorf("update: %+v, %v", updated, err)
	}
	removed, err := f.AndroidRemove(ctx, PixelSerial, []string{"clock"}, nil)
	if err != nil || len(removed) != 1 {
		t.Errorf("remove: %v, %v", removed, err)
	}
	if err := f.AndroidOpen(ctx, PixelSerial, "notes"); err != nil {
		t.Errorf("open: %v", err)
	}
	tests := []struct {
		name  string
		run   func() error
		route string
	}{
		{"install without a question", func() error {
			_, err := f.AndroidInstall(ctx, PixelSerial, []string{"example.com/clock"}, app.AndroidInstallOptions{}, nil)
			return err
		}, "Fake.AndroidInstall.FakeAndroidNotConfirmed"},
		{"install declined", func() error {
			_, err := f.AndroidInstall(ctx, PixelSerial, []string{"example.com/clock"}, app.AndroidInstallOptions{Confirm: no}, nil)
			return err
		}, "Fake.AndroidInstall.FakeAndroidDeclined"},
		{"update without a question", func() error {
			_, err := f.AndroidUpdate(ctx, PixelSerial, []string{"editor"}, nil, nil)
			return err
		}, "Fake.AndroidUpdate.FakeAndroidUpdateNotConfirmed"},
		{"update declined", func() error {
			_, err := f.AndroidUpdate(ctx, PixelSerial, []string{"editor"}, no, nil)
			return err
		}, "Fake.AndroidUpdate.FakeAndroidUpdateDeclined"},
		{"open of an app not in the list", func() error {
			return f.AndroidOpen(ctx, PixelSerial, "nothing")
		}, "Fake.AndroidOpen.FakeAndroidOpenNotInList"},
		{"a phone not connected", func() error {
			return f.AndroidOpen(ctx, "GONE", "notes")
		}, "Fake.AndroidOpen->Fake.phone.FakeAndroidPhoneNotConnected"},
		{"a phone not allowed", func() error {
			_, err := f.AndroidRemove(ctx, LockedSerial, []string{"notes"}, nil)
			return err
		}, "Fake.AndroidRemove->Fake.phone.FakeAndroidPhoneUnauthorized"},
		{"a phone offline", func() error {
			_, err := f.AndroidUpdate(ctx, "OFF1", nil, yes, nil)
			return err
		}, "Fake.AndroidUpdate->Fake.phone.FakeAndroidPhoneOffline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, tt.run(), tt.route)
		})
	}
}

func TestTheFakesSigningKey(t *testing.T) {
	ctx := context.Background()
	f := NewFake(nil)
	errtest.Route(t, f.ExportSigningKey(ctx, "/backup/key.pem"), "Fake.ExportSigningKey.FakeSigningKeyMissing")
	if err := f.ImportSigningKey(ctx, "/backup/key.pem", false); err != nil {
		t.Fatal(err)
	}
	if stored, err := f.SigningKeyStatus(ctx); !stored || err != nil {
		t.Errorf("status %v, %v", stored, err)
	}
	errtest.Route(t, f.ImportSigningKey(ctx, "/backup/other.pem", false), "Fake.ImportSigningKey.FakeSigningKeyExists")
	if err := f.ImportSigningKey(ctx, "/backup/other.pem", true); err != nil {
		t.Error(err)
	}
	if err := f.ExportSigningKey(ctx, "/backup/key.pem"); err != nil {
		t.Error(err)
	}
}
