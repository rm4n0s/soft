package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// dirs returns a state folder of the test's own.
func dirs(t *testing.T) storage.Dirs {
	t.Helper()
	d := storage.Dirs{State: filepath.Join(t.TempDir(), "state")}
	if err := d.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	return d
}

// openStore opens a store and closes it when the test ends.
func openStore(t *testing.T, d storage.Dirs) *Store {
	t.Helper()
	s, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

// raw opens the database file directly, for a test to change it behind the store.
func raw(t *testing.T, d storage.Dirs) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+uriPath(d.DatabaseFile())+"?mode=rw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// exec runs statements on a database or fails the test.
func exec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

var when = time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)

func program(name string, withDesktop bool) Program {
	p := Program{
		Name: name, Package: "github.com/someone/" + name + "/cmd/" + name, Module: "github.com/someone/" + name,
		Version: "v1.4.2", Query: "latest", Toolchain: "go1.27.4", Kind: KindGo, Path: "/home/someone/go/bin/" + name,
		InstalledAt: when, UpdatedAt: when.Add(time.Hour),
	}
	if withDesktop {
		p.Desktop = &Desktop{ID: "io.github.someone." + name, Name: "App", Comment: "What it does", Terminal: true, Icon: "/d/icons/app.png"}
		p.Files = []string{"/d/applications/" + name + ".desktop", "/d/icons/a.png"}
	} else {
		p.NoDesktop = true
	}
	return p
}

func TestNoDatabase(t *testing.T) {
	d := dirs(t)
	s := openStore(t, d)
	programs, err := s.Programs(context.Background())
	if err != nil || len(programs) != 0 {
		t.Errorf("Programs() = %v, %v", programs, err)
	}
	if _, ok, err := s.Get(context.Background(), "app"); ok || err != nil {
		t.Errorf("Get() = %v, %v", ok, err)
	}
	settings, err := s.Settings(context.Background())
	if err != nil || len(settings) != 0 {
		t.Errorf("Settings() = %v, %v", settings, err)
	}
	if _, err := os.Stat(d.DatabaseFile()); !os.IsNotExist(err) {
		t.Error("reading made the database")
	}
}

func TestRoundTrip(t *testing.T) {
	d := dirs(t)
	ctx := context.Background()
	s := openStore(t, d)
	for _, p := range []Program{program("zed", false), program("app", true)} {
		if err := s.Put(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(d.DatabaseFile())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the database file: %v %v", info, err)
	}
	// A second store over the same file sees the same.
	other := openStore(t, d)
	programs, err := other.Programs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Program{program("app", true), program("zed", false)}
	if !reflect.DeepEqual(programs, want) {
		t.Errorf("Programs() =\n%+v\nwant\n%+v", programs, want)
	}
	got, ok, err := other.Get(ctx, "app")
	if err != nil || !ok || !reflect.DeepEqual(got, want[0]) {
		t.Errorf("Get() = %+v, %v, %v", got, ok, err)
	}
	if _, err := os.Stat(d.DatabaseFile() + "-journal"); !os.IsNotExist(err) {
		t.Error("a journal file is left while no operation runs")
	}
}

func TestPutReplacesAndDeleteTakesTheFiles(t *testing.T) {
	ctx := context.Background()
	s := openStore(t, dirs(t))
	p := program("app", true)
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	p.Version = "v1.5.0"
	p.Files = []string{"/d/applications/app.desktop"}
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.Get(ctx, "app")
	if err != nil || got.Version != "v1.5.0" || !reflect.DeepEqual(got.Files, p.Files) {
		t.Errorf("after the second Put: %+v, %v", got, err)
	}
	if err := s.SetChecked(ctx, "app", "v1.6.0", when.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.Get(ctx, "app")
	if got.AvailableVersion != "v1.6.0" || !got.CheckedAt.Equal(when.Add(2*time.Hour)) {
		t.Errorf("after SetChecked: %+v", got)
	}
	if err := s.SetChecked(ctx, "app", "", when.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ = s.Get(ctx, "app"); got.AvailableVersion != "" {
		t.Errorf("an empty version found is not recorded as up to date: %+v", got)
	}
	if err := s.SetChecked(ctx, "nobody", "v1", when); err != nil {
		t.Error(err)
	}
	if err := s.Delete(ctx, "app"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "app"); err != nil {
		t.Error(err)
	}
	if _, ok, _ := s.Get(ctx, "app"); ok {
		t.Error("the program is still there")
	}
	var files int
	if err := s.db.QueryRow("SELECT count(*) FROM files").Scan(&files); err != nil || files != 0 {
		t.Errorf("files left: %d %v", files, err)
	}
}

func TestSettings(t *testing.T) {
	d := dirs(t)
	ctx := context.Background()
	s := openStore(t, d)
	for key, value := range map[string]string{"updates.check": `"daily"`, "tray.enabled": "true", "from.a.newer.soft": `{"x":1}`} {
		if err := s.SetSetting(ctx, key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetSetting(ctx, "updates.check", `"weekly"`); err != nil {
		t.Fatal(err)
	}
	got, err := openStore(t, d).Settings(ctx)
	want := map[string]string{"updates.check": `"weekly"`, "tray.enabled": "true", "from.a.newer.soft": `{"x":1}`}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Settings() = %v, %v", got, err)
	}
	errtest.Route(t, s.SetSetting(ctx, "", "1"), "Store.SetSetting.StoreSettingKeyInvalid")
}

func TestOpenRefuses(t *testing.T) {
	ctx := context.Background()
	t.Run("a file that is not a database", func(t *testing.T) {
		d := dirs(t)
		if err := os.WriteFile(d.DatabaseFile(), []byte("this is not a SQLite database, it is text, long enough to have a header....."), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Open(ctx, d)
		errtest.Route(t, err, "Open->open->Store.conn.StoreOpenFailed")
	})
	t.Run("a newer schema", func(t *testing.T) {
		d := dirs(t)
		if err := openStore(t, d).Put(ctx, program("app", false)); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "PRAGMA user_version = "+strconv.Itoa(SchemaVersion+1))
		_, err := Open(ctx, d)
		meta := errtest.Route(t, err, "Store.conn.StoreVersionUnsupported")
		if meta["version"] != SchemaVersion+1 {
			t.Errorf("metadata = %v", meta)
		}
	})
	t.Run("somebody else's database", func(t *testing.T) {
		d := dirs(t)
		if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		exec(t, raw(t, d), "CREATE TABLE theirs (x)")
		_, err := Open(ctx, d)
		errtest.Route(t, err, "Store.conn.StoreSchemaUnknown")
	})
	t.Run("an empty file is an empty database", func(t *testing.T) {
		d := dirs(t)
		if err := os.WriteFile(d.DatabaseFile(), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		s := openStore(t, d)
		if programs, err := s.Programs(ctx); err != nil || len(programs) != 0 {
			t.Errorf("Programs() = %v, %v", programs, err)
		}
		if err := s.Put(ctx, program("app", false)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := Open(errtest.Cancelled(), dirs(t))
		errtest.Route(t, err, "Open.StoreOpenCancelled")
	})
}

func TestFileSystemFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	ctx := context.Background()
	t.Run("a state folder that cannot be looked into", func(t *testing.T) {
		d := dirs(t)
		if err := os.Chmod(d.State, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d.State, 0o700) })
		_, err := Open(ctx, d)
		errtest.Route(t, err, "Store.conn.StoreStatFailed")
	})
	t.Run("a state folder that cannot be written", func(t *testing.T) {
		d := dirs(t)
		s := openStore(t, d)
		if err := os.Chmod(d.State, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d.State, 0o700) })
		errtest.Route(t, s.Put(ctx, program("app", false)), "Store.Put->Store.begin->Store.conn.StoreCreateFailed")
	})
	t.Run("an empty database that cannot be written", func(t *testing.T) {
		d := dirs(t)
		if err := os.WriteFile(d.DatabaseFile(), nil, 0o400); err != nil {
			t.Fatal(err)
		}
		s := openStore(t, d)
		errtest.Route(t, s.Put(ctx, program("app", false)), "Store.Put->Store.begin->Store.conn.StoreSchemaFailed")
	})
}

func TestBusy(t *testing.T) {
	d := dirs(t)
	ctx := context.Background()
	if err := openStore(t, d).Put(ctx, program("app", false)); err != nil {
		t.Fatal(err)
	}
	holder := raw(t, d)
	conn, err := holder.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	s, err := open(ctx, d, 100*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	start := time.Now()
	errtest.Route(t, s.Put(ctx, program("other", false)), "Store.Put->Store.begin.StoreBusy")
	if waited := time.Since(start); waited < 100*time.Millisecond {
		t.Errorf("the busy database was waited for %v", waited)
	}
	if _, err := conn.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, program("other", false)); err != nil {
		t.Errorf("after the other transaction ended: %v", err)
	}
}

func TestQueryFailures(t *testing.T) {
	ctx := context.Background()
	// setup makes a store with one program, then changes the database behind it.
	setup := func(t *testing.T, statements ...string) *Store {
		t.Helper()
		d := dirs(t)
		s := openStore(t, d)
		if err := s.Put(ctx, program("app", true)); err != nil {
			t.Fatal(err)
		}
		if err := s.SetSetting(ctx, "k", "1"); err != nil {
			t.Fatal(err)
		}
		for _, st := range statements {
			exec(t, s.db, st)
		}
		return s
	}
	t.Run("programs cannot be read", func(t *testing.T) {
		s := setup(t, "PRAGMA foreign_keys = OFF", "DROP TABLE programs")
		_, err := s.Programs(ctx)
		errtest.Route(t, err, "Store.Programs.StoreProgramsFailed")
	})
	t.Run("a row with a bad time", func(t *testing.T) {
		s := setup(t, "UPDATE programs SET installed_at = 'yesterday'")
		_, err := s.Programs(ctx)
		errtest.Route(t, err, "Store.Programs.StoreRowInvalid")
		_, _, err = s.Get(ctx, "app")
		errtest.Route(t, err, "Store.Get.StoreGetFailed")
	})
	t.Run("a bad update time and a bad check time", func(t *testing.T) {
		for _, st := range []string{"UPDATE programs SET updated_at = 'x'", "UPDATE programs SET checked_at = 'x'"} {
			s := setup(t, st)
			_, err := s.Programs(ctx)
			errtest.Route(t, err, "Store.Programs.StoreRowInvalid")
		}
	})
	t.Run("files cannot be read", func(t *testing.T) {
		s := setup(t, "DROP TABLE files")
		_, err := s.Programs(ctx)
		errtest.Route(t, err, "Store.Programs->Store.files.StoreFilesFailed")
		_, _, err = s.Get(ctx, "app")
		errtest.Route(t, err, "Store.Get->Store.files.StoreFilesFailed")
	})
	t.Run("a program cannot be written", func(t *testing.T) {
		s := setup(t, "CREATE TRIGGER no BEFORE INSERT ON programs BEGIN SELECT RAISE(ABORT, 'no'); END")
		errtest.Route(t, s.Put(ctx, program("b", false)), "Store.Put.StorePutFailed")
	})
	t.Run("files cannot be written", func(t *testing.T) {
		s := setup(t, "CREATE TRIGGER no BEFORE INSERT ON files BEGIN SELECT RAISE(ABORT, 'no'); END")
		errtest.Route(t, s.Put(ctx, program("b", true)), "Store.Put.StorePutFilesFailed")
		// The transaction was rolled back: b is not there.
		if _, ok, _ := s.Get(ctx, "b"); ok {
			t.Error("a program whose files failed was kept")
		}
	})
	t.Run("a program cannot be deleted", func(t *testing.T) {
		s := setup(t, "CREATE TRIGGER no BEFORE DELETE ON programs BEGIN SELECT RAISE(ABORT, 'no'); END")
		errtest.Route(t, s.Delete(ctx, "app"), "Store.Delete.StoreDeleteFailed")
	})
	t.Run("a check cannot be recorded", func(t *testing.T) {
		s := setup(t, "CREATE TRIGGER no BEFORE UPDATE ON programs BEGIN SELECT RAISE(ABORT, 'no'); END")
		errtest.Route(t, s.SetChecked(ctx, "app", "v2", when), "Store.SetChecked.StoreCheckedFailed")
	})
	t.Run("settings cannot be read", func(t *testing.T) {
		s := setup(t, "DROP TABLE settings")
		_, err := s.Settings(ctx)
		errtest.Route(t, err, "Store.Settings.StoreSettingsFailed")
	})
	t.Run("a setting cannot be written", func(t *testing.T) {
		s := setup(t, "CREATE TRIGGER no BEFORE INSERT ON settings BEGIN SELECT RAISE(ABORT, 'no'); END")
		errtest.Route(t, s.SetSetting(ctx, "k", "2"), "Store.SetSetting.StoreSetSettingFailed")
	})
	t.Run("a closed database", func(t *testing.T) {
		s := setup(t)
		if err := s.db.Close(); err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, s.Put(ctx, program("b", false)), "Store.Put->Store.begin.StoreBeginFailed")
	})
	t.Run("a program without what it needs", func(t *testing.T) {
		s := setup(t)
		p := program("b", false)
		p.Module = ""
		errtest.Route(t, s.Put(ctx, p), "Store.Put.StoreProgramInvalid")
	})
	t.Run("a required package that would be read as two", func(t *testing.T) {
		s := setup(t)
		for _, requires := range [][]string{{"example.com/a\nexample.com/b"}, {"example.com/a", ""}} {
			p := program("b", false)
			p.Requires = requires
			errtest.Route(t, s.Put(ctx, p), "Store.Put.StoreProgramInvalid")
		}
	})
}

func TestURIPath(t *testing.T) {
	for in, want := range map[string]string{
		"/home/a/.local/state/soft/soft.db": "/home/a/.local/state/soft/soft.db",
		"/a b/c?d#e%f":                      "/a%20b/c%3Fd%23e%25f",
		"/Εφ":                               "/%CE%95%CF%86",
	} {
		if got := uriPath(in); got != want {
			t.Errorf("uriPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAPathThatNeedsEscaping(t *testing.T) {
	d := storage.Dirs{State: filepath.Join(t.TempDir(), "a b?c#d%e")}
	if err := d.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := openStore(t, d)
	if err := s.Put(context.Background(), program("app", false)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.DatabaseFile()); err != nil {
		t.Errorf("the database is not where it should be: %v", err)
	}
}
