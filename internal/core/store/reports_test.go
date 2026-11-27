package store

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// version1 is the schema of version 1, as Soft 0.6 wrote it.
const version1 = `
CREATE TABLE programs (
  name TEXT PRIMARY KEY, package TEXT NOT NULL, module TEXT NOT NULL, version TEXT NOT NULL, query TEXT NOT NULL,
  go_version TEXT NOT NULL, path TEXT NOT NULL, installed_at TEXT NOT NULL, updated_at TEXT NOT NULL,
  no_desktop INTEGER NOT NULL DEFAULT 0, desktop_id TEXT, desktop_name TEXT, desktop_comment TEXT, desktop_terminal INTEGER,
  desktop_icon TEXT, available_version TEXT, checked_at TEXT
) STRICT;
CREATE TABLE files (program TEXT NOT NULL REFERENCES programs(name) ON DELETE CASCADE, path TEXT NOT NULL, PRIMARY KEY (program, path)) STRICT, WITHOUT ROWID;
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT, WITHOUT ROWID;
INSERT INTO programs VALUES ('viewer', 'example.com/viewer/cmd/viewer', 'example.com/viewer', 'v1.0.0', 'latest', 'go1.26.1',
  '/home/someone/go/bin/viewer', '2026-11-01T10:00:00Z', '2026-11-02T10:00:00Z', 0, 'com.example.viewer', 'Viewer', NULL, 0,
  '/d/icons/viewer.svg', 'v1.1.0', '2026-11-03T10:00:00Z');
INSERT INTO files VALUES ('viewer', '/d/applications/com.example.viewer.desktop');
INSERT INTO settings VALUES ('updates.check', '"daily"');
PRAGMA user_version = 1;
`

// review is a report of the viewer.
func review(at time.Time, version, text string) Report {
	return Report{Program: "viewer", Kind: ReportReview, Version: version, Model: "claude-opus-5-5", CreatedAt: at, JSON: text}
}

func TestVersion1IsBroughtTo2(t *testing.T) {
	ctx := context.Background()
	d := dirs(t)
	if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	exec(t, raw(t, d), version1)
	s := openStore(t, d)
	p, ok, err := s.Get(ctx, "viewer")
	if err != nil || !ok {
		t.Fatalf("Get() = %v, %v", ok, err)
	}
	if p.Toolchain != "go1.26.1" || p.Kind != KindGo || p.AvailableVersion != "v1.1.0" || p.Desktop == nil || p.Desktop.Name != "Viewer" ||
		!reflect.DeepEqual(p.Files, []string{"/d/applications/com.example.viewer.desktop"}) {
		t.Errorf("the program after the migration: %+v", p)
	}
	settings, err := s.Settings(ctx)
	if err != nil || settings["updates.check"] != `"daily"` {
		t.Errorf("Settings() = %v, %v", settings, err)
	}
	if err := s.PutReport(ctx, review(when, "v1.0.0", `{"verdict":"no-concerns"}`)); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := raw(t, d).QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 2 {
		t.Errorf("user_version = %d, %v", version, err)
	}
}

func TestAMigrationThatFailsChangesNothing(t *testing.T) {
	d := dirs(t)
	if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A version 1 that lost its go_version column: the rename fails.
	exec(t, raw(t, d), "CREATE TABLE programs (name TEXT PRIMARY KEY) STRICT; PRAGMA user_version = 1;")
	_, err := Open(context.Background(), d)
	errtest.Route(t, err, "Open->open->Store.conn.StoreMigrateFailed")
	var version int
	if err := raw(t, d).QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 1 {
		t.Errorf("user_version = %d, %v", version, err)
	}
	var reports int
	if err := raw(t, d).QueryRow("SELECT count(*) FROM sqlite_master WHERE name = 'reports'").Scan(&reports); err != nil || reports != 0 {
		t.Errorf("the reports table was made: %d, %v", reports, err)
	}
}

func TestReports(t *testing.T) {
	ctx := context.Background()
	s := openStore(t, dirs(t))
	if reports, err := s.Reports(ctx, "viewer"); err != nil || reports != nil {
		t.Fatalf("Reports() of a store without a file = %v, %v", reports, err)
	}
	p := program("viewer", true)
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	about := Report{Program: "viewer", Kind: ReportAbout, Version: "v1.4.2", Model: "claude-haiku-5-5", CreatedAt: when, JSON: `{"summary":"x"}`}
	for _, r := range []Report{review(when, "v1.4.2", `{"verdict":"concerns"}`), about, review(when.Add(time.Hour), "v1.4.2", `{"verdict":"no-concerns"}`)} {
		if err := s.PutReport(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	want := []Report{about, review(when.Add(time.Hour), "v1.4.2", `{"verdict":"no-concerns"}`)}
	if got, err := s.Reports(ctx, "viewer"); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Reports() = %+v, %v\nwant %+v", got, err, want)
	}
	// An update keeps the reports; the files are what the update says.
	p.Version, p.Files = "v1.5.0", []string{"/d/applications/viewer.desktop"}
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Reports(ctx, "viewer"); err != nil || len(got) != 2 {
		t.Errorf("Reports() after an update = %+v, %v", got, err)
	}
	if got, _, err := s.Get(ctx, "viewer"); err != nil || !reflect.DeepEqual(got.Files, p.Files) || got.Version != "v1.5.0" {
		t.Errorf("Get() after an update = %+v, %v", got, err)
	}
	// Removing the program removes its reports.
	if err := s.Delete(ctx, "viewer"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Reports(ctx, "viewer"); err != nil || len(got) != 0 {
		t.Errorf("Reports() after the remove = %+v, %v", got, err)
	}
}

func TestReportFailures(t *testing.T) {
	ctx := context.Background()
	t.Run("a report that is not whole", func(t *testing.T) {
		s := openStore(t, dirs(t))
		for _, r := range []Report{
			{}, review(when, "", "{}"), review(time.Time{}, "v1", "{}"), review(when, "v1", ""),
			{Program: "viewer", Kind: "opinion", Version: "v1", Model: "m", CreatedAt: when, JSON: "{}"},
			{Program: "viewer", Kind: ReportReview, Version: "v1", CreatedAt: when, JSON: "{}"},
		} {
			errtest.Route(t, s.PutReport(ctx, r), "Store.PutReport.StoreReportInvalid")
		}
	})
	t.Run("a program that is not in the list", func(t *testing.T) {
		s := openStore(t, dirs(t))
		errtest.Route(t, s.PutReport(ctx, review(when, "v1", "{}")), "Store.PutReport.StorePutReportFailed")
	})
	t.Run("the table cannot be read", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := s.Put(ctx, program("viewer", false)); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "DROP TABLE reports")
		_, err := s.Reports(ctx, "viewer")
		errtest.Route(t, err, "Store.Reports.StoreReportsFailed")
	})
	t.Run("a row with a time that is not one", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := s.Put(ctx, program("viewer", false)); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "INSERT INTO reports VALUES ('viewer', 'review', 'v1', 'm', 'yesterday', '{}')")
		_, err := s.Reports(ctx, "viewer")
		errtest.Route(t, err, "Store.Reports.StoreReportRowInvalid")
	})
	t.Run("the files cannot be replaced", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := s.Put(ctx, program("viewer", true)); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "PRAGMA foreign_keys = OFF; DROP TABLE files")
		errtest.Route(t, s.Put(ctx, program("viewer", true)), "Store.Put.StoreFilesClearFailed")
	})
	t.Run("a kind Soft does not know", func(t *testing.T) {
		s := openStore(t, dirs(t))
		p := program("viewer", false)
		p.Kind = "python"
		errtest.Route(t, s.Put(ctx, p), "Store.Put.StoreProgramInvalid")
	})
}

func TestKinds(t *testing.T) {
	ctx := context.Background()
	s := openStore(t, dirs(t))
	p := program("rg", false)
	p.Kind, p.Toolchain = KindRust, "rustc 1.100.0"
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	q := program("app", false)
	q.Kind = ""
	if err := s.Put(ctx, q); err != nil {
		t.Fatal(err)
	}
	programs, err := s.Programs(ctx)
	if err != nil || len(programs) != 2 || programs[0].Kind != KindGo || programs[1].Kind != KindRust || programs[1].Toolchain != "rustc 1.100.0" {
		t.Errorf("Programs() = %+v, %v", programs, err)
	}
	if (Program{}).KindOrGo() != KindGo || p.KindOrGo() != KindRust {
		t.Error("KindOrGo")
	}
}
