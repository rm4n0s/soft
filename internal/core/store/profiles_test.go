package store

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestTheProfiles(t *testing.T) {
	ctx := context.Background()
	d := dirs(t)
	s := openStore(t, d)
	if got, err := s.Profiles(ctx); err != nil || !reflect.DeepEqual(got, []Profile{{Login: DefaultProfile}}) {
		t.Fatalf("Profiles() without a database = %+v, %v", got, err)
	}
	if err := s.SetSetting(ctx, "ui.theme", `"dark"`); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Profiles(ctx); err != nil || !reflect.DeepEqual(got, []Profile{{Login: DefaultProfile}}) {
		t.Fatalf("Profiles() of a new database = %+v, %v", got, err)
	}
	tests := []struct {
		name string
		list []Profile
	}{
		{"added", []Profile{{Login: DefaultProfile}, {Login: "acme", Token: true}}},
		{"reordered", []Profile{{Login: "acme", Token: true}, {Login: "someone"}, {Login: DefaultProfile}}},
		{"emptied", nil},
		{"one again", []Profile{{Login: "Someone-Else", Token: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := s.PutProfiles(ctx, tt.list); err != nil {
				t.Fatal(err)
			}
			if got, err := s.Profiles(ctx); err != nil || !reflect.DeepEqual(got, tt.list) {
				t.Errorf("Profiles() = %+v, %v; want %+v", got, err, tt.list)
			}
		})
	}
}

func TestProfilesThatAreRefused(t *testing.T) {
	ctx := context.Background()
	s := openStore(t, dirs(t))
	tests := []struct {
		name  string
		list  []Profile
		route string
	}{
		{"no login", []Profile{{Login: ""}}, "Store.PutProfiles.StoreProfileInvalid"},
		{"too long", []Profile{{Login: strings.Repeat("a", 101)}}, "Store.PutProfiles.StoreProfileInvalid"},
		{"twice in other cases", []Profile{{Login: "acme"}, {Login: "ACME"}}, "Store.PutProfiles.StoreProfileDouble"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, s.PutProfiles(ctx, tt.list), tt.route)
		})
	}
	if got, err := s.Profiles(ctx); err != nil || !reflect.DeepEqual(got, []Profile{{Login: DefaultProfile}}) {
		t.Errorf("a refused list changed the profiles: %+v, %v", got, err)
	}
}

func TestProfilesThatTheDatabaseRefuses(t *testing.T) {
	ctx := context.Background()
	t.Run("an insert refused rolls the list back", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := s.PutProfiles(ctx, []Profile{{Login: "acme"}}); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "CREATE TRIGGER refuse BEFORE INSERT ON profiles WHEN NEW.login = 'bad' BEGIN SELECT RAISE(ABORT, 'refused'); END;")
		errtest.Route(t, s.PutProfiles(ctx, []Profile{{Login: "someone"}, {Login: "bad"}}), "Store.PutProfiles.StorePutProfileFailed")
		if got, err := s.Profiles(ctx); err != nil || !reflect.DeepEqual(got, []Profile{{Login: "acme"}}) {
			t.Errorf("Profiles() after a refused put = %+v, %v", got, err)
		}
	})
	t.Run("no table", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := s.PutProfiles(ctx, nil); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "DROP TABLE profiles")
		errtest.Route(t, s.PutProfiles(ctx, nil), "Store.PutProfiles.StoreClearProfilesFailed")
		_, err := s.Profiles(ctx)
		errtest.Route(t, err, "Store.Profiles.StoreProfilesFailed")
	})
}

// version4 is version 3 with the table of the phones' apps, as Soft 0.11 wrote it.
const version4 = version3 + androidAppsTable + `
INSERT INTO android_apps (device, app_id, name, label, model, package, module, version, query, toolchain, tool, installed_at, updated_at)
  VALUES ('SERIAL1', 'io.example.viewer', 'viewer', 'Viewer', 'Pixel 9', 'github.com/someone/viewer/cmd/viewer', 'github.com/someone/viewer',
  'v1.0.0', 'latest', 'go1.27.4', 'glutter-android v1.17.16', '2026-11-01T10:00:00Z', '2026-11-01T10:00:00Z');
PRAGMA user_version = 4;
`

func TestVersion4IsBroughtToTheLatest(t *testing.T) {
	ctx := context.Background()
	d := dirs(t)
	if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	exec(t, raw(t, d), version4)
	s := openStore(t, d)
	if p, ok, err := s.Get(ctx, "viewer"); err != nil || !ok || p.Desktop == nil || p.Desktop.Name != "Viewer" {
		t.Errorf("the program after the migration: %+v, %v, %v", p, ok, err)
	}
	if reports, err := s.Reports(ctx, viewerModule); err != nil || len(reports) != 1 {
		t.Errorf("the reports after the migration: %+v, %v", reports, err)
	}
	if settings, err := s.Settings(ctx); err != nil || settings["llm.model"] != `"claude-opus-5-5"` {
		t.Errorf("the settings after the migration: %v, %v", settings, err)
	}
	if apps, err := s.AndroidApps(ctx, "SERIAL1"); err != nil || len(apps) != 1 || apps[0].Label != "Viewer" {
		t.Errorf("the phone's apps after the migration: %+v, %v", apps, err)
	}
	if got, err := s.Profiles(ctx); err != nil || !reflect.DeepEqual(got, []Profile{{Login: DefaultProfile}}) {
		t.Errorf("Profiles() after the migration = %+v, %v", got, err)
	}
	var version int
	if err := raw(t, d).QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion {
		t.Errorf("user_version = %d, %v", version, err)
	}
}
