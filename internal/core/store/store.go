// Package store is Soft's database (docs/SPEC.md §11): the list of installed programs and the
// saved settings, in a SQLite file. It is the only package that knows that they are a database
// (docs/SPEC.md §4.2 rule 10); the rest of Soft gets Program values and setting texts.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
	"modernc.org/sqlite"
)

// The Tags of this package's errors.
const (
	TagOpenCancelled      = "StoreOpenCancelled"
	TagStatFailed         = "StoreStatFailed"
	TagCreateFailed       = "StoreCreateFailed"
	TagDriverFailed       = "StoreDriverFailed"
	TagOpenFailed         = "StoreOpenFailed"
	TagTablesReadFailed   = "StoreTablesReadFailed"
	TagProgramsReadFailed = "StoreProgramsReadFailed"
	TagFilesScanFailed    = "StoreFilesScanFailed"
	TagFilesReadFailed    = "StoreFilesReadFailed"
	TagGetFailed          = "StoreGetFailed"
	TagSettingsScanFailed = "StoreSettingsScanFailed"
	TagSettingsReadFailed = "StoreSettingsReadFailed"
	TagVersionUnsupported = "StoreVersionUnsupported"
	TagSchemaUnknown      = "StoreSchemaUnknown"
	TagSchemaFailed       = "StoreSchemaFailed"
	TagBusy               = "StoreBusy"
	TagBeginFailed        = "StoreBeginFailed"
	TagCommitFailed       = "StoreCommitFailed"
	TagProgramsFailed     = "StoreProgramsFailed"
	TagFilesFailed        = "StoreFilesFailed"
	TagRowInvalid         = "StoreRowInvalid"
	TagPutFailed          = "StorePutFailed"
	TagPutFilesFailed     = "StorePutFilesFailed"
	TagDeleteFailed       = "StoreDeleteFailed"
	TagCheckedFailed      = "StoreCheckedFailed"
	TagSettingsFailed     = "StoreSettingsFailed"
	TagSetSettingFailed   = "StoreSetSettingFailed"
	TagProgramInvalid     = "StoreProgramInvalid"
	TagSettingKeyInvalid  = "StoreSettingKeyInvalid"
	TagCloseFailed        = "StoreCloseFailed"
)

// SchemaVersion is the version of the schema this Soft writes (user_version).
const SchemaVersion = 1

// schema makes the tables of version 1.
const schema = `
CREATE TABLE programs (
  name              TEXT PRIMARY KEY,
  package           TEXT NOT NULL,
  module            TEXT NOT NULL,
  version           TEXT NOT NULL,
  query             TEXT NOT NULL,
  go_version        TEXT NOT NULL,
  path              TEXT NOT NULL,
  installed_at      TEXT NOT NULL,
  updated_at        TEXT NOT NULL,
  no_desktop        INTEGER NOT NULL DEFAULT 0,
  desktop_id        TEXT,
  desktop_name      TEXT,
  desktop_comment   TEXT,
  desktop_terminal  INTEGER,
  desktop_icon      TEXT,
  available_version TEXT,
  checked_at        TEXT
) STRICT;
CREATE TABLE files (
  program TEXT NOT NULL REFERENCES programs(name) ON DELETE CASCADE,
  path    TEXT NOT NULL,
  PRIMARY KEY (program, path)
) STRICT, WITHOUT ROWID;
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) STRICT, WITHOUT ROWID;
PRAGMA user_version = 1;
`

// busyTimeout is how long a busy database is waited for.
const busyTimeout = 5 * time.Second

// Program is an installed program.
type Program struct {
	// Name is the name of the program's file.
	Name string
	// Package is the import path of its main package.
	Package string
	// Module is the path of its module.
	Module string
	// Version is the module version that is installed.
	Version string
	// Query is the version query it was installed with.
	Query string
	// GoVersion is the Go version that built it.
	GoVersion string
	// Path is the program's file.
	Path string
	// InstalledAt and UpdatedAt are in UTC.
	InstalledAt, UpdatedAt time.Time
	// NoDesktop remembers --no-desktop.
	NoDesktop bool
	// Desktop is the menu entry; nil for a program without one.
	Desktop *Desktop
	// Files are everything Soft wrote for the menu entry, sorted.
	Files []string
	// AvailableVersion is what the last check found; empty when up to date or never checked.
	AvailableVersion string
	// CheckedAt is when the program was last checked; zero when never.
	CheckedAt time.Time
}

// Desktop is what the list keeps of a program's menu entry.
type Desktop struct {
	// ID names the menu entry and the icons.
	ID string
	// Name and Comment are the menu entry's.
	Name, Comment string
	// Terminal says that the program runs in a terminal.
	Terminal bool
	// Icon is the best icon file for a UI; empty for none.
	Icon string
}

// Store is the database of one state folder. It is safe for concurrent use.
type Store struct {
	path string
	// busy is how long a busy database is waited for.
	busy time.Duration

	mu sync.Mutex
	db *sql.DB // nil until the file exists
}

// Open returns the store of the state folder. It makes nothing: the file is made by the first
// change (docs/SPEC.md §11), and reads of a store without a file find nothing.
func Open(ctx context.Context, dirs storage.Dirs) (*Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagOpenCancelled, err)
	}
	return open(ctx, dirs, busyTimeout)
}

// open is Open with the time a busy database is waited for.
func open(ctx context.Context, dirs storage.Dirs, busy time.Duration) (*Store, error) {
	s := &Store{path: dirs.DatabaseFile(), busy: busy}
	if _, err := s.conn(ctx, false); err != nil {
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	db := s.db
	s.db = nil
	if err := db.Close(); err != nil {
		return errors.NewErr(TagCloseFailed, err).SetMetadata("path", s.path)
	}
	return nil
}

// uriPath escapes a path for a SQLite URI: every byte but letters, digits and "/._-~" as %HH.
func uriPath(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("/._-~", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// conn returns the database, opening it when the file exists, and making the file and its
// tables first when create is true. It returns nil, with no error, when there is no file and
// create is false.
func (s *Store) conn(ctx context.Context, create bool) (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db, nil
	}
	_, err := os.Stat(s.path)
	switch {
	case os.IsNotExist(err) && !create:
		return nil, nil
	case os.IsNotExist(err):
		f, err := os.OpenFile(s.path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil && !os.IsExist(err) {
			return nil, errors.NewErr(TagCreateFailed, err).SetMetadata("path", s.path)
		}
		if err == nil {
			_ = f.Close() // an empty file; SQLite writes its header
		}
	case err != nil:
		return nil, errors.NewErr(TagStatFailed, err).SetMetadata("path", s.path)
	}
	dsn := "file:" + uriPath(s.path) + "?mode=rw&_txlock=immediate" +
		"&_pragma=foreign_keys(1)&_pragma=busy_timeout(" + fmt.Sprint(s.busy.Milliseconds()) + ")&_pragma=journal_mode(DELETE)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, errors.NewErr(TagDriverFailed, err).SetMetadata("path", s.path)
	}
	db.SetMaxOpenConns(1)
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		_ = db.Close()
		return nil, errors.NewErr(TagOpenFailed, err).SetMetadata("path", s.path)
	}
	if version > SchemaVersion {
		_ = db.Close()
		return nil, errors.New(TagVersionUnsupported, "the database was written by a newer Soft", "path", s.path, "version", version)
	}
	if version == 0 {
		var tables int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&tables); err != nil {
			_ = db.Close()
			return nil, errors.NewErr(TagTablesReadFailed, err).SetMetadata("path", s.path)
		}
		if tables > 0 {
			_ = db.Close()
			return nil, errors.New(TagSchemaUnknown, "the database holds tables that are not Soft's", "path", s.path)
		}
		if !create {
			// An empty database: nothing is in it, and the tables are made at the first change.
			_ = db.Close()
			return nil, nil
		}
		if _, err := db.ExecContext(ctx, "BEGIN IMMEDIATE;"+schema+"COMMIT;"); err != nil {
			_ = db.Close()
			return nil, errors.NewErr(TagSchemaFailed, err).SetMetadata("path", s.path)
		}
	}
	s.db = db
	return db, nil
}

// busy says whether a SQLite error is SQLITE_BUSY.
func busy(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code()&0xff == 5
}

// begin starts a transaction that writes, making the database first when needed.
func (s *Store) begin(ctx context.Context) (*sql.Tx, error) {
	db, err := s.conn(ctx, true)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		if busy(err) {
			return nil, errors.NewErr(TagBusy, err).SetMetadata("path", s.path)
		}
		return nil, errors.NewErr(TagBeginFailed, err).SetMetadata("path", s.path)
	}
	return tx, nil
}

// commit ends a transaction.
func (s *Store) commit(tx *sql.Tx) error {
	if err := tx.Commit(); err != nil {
		return errors.NewErr(TagCommitFailed, err).SetMetadata("path", s.path)
	}
	return nil
}

// timeText writes a time as RFC 3339 in UTC; a zero time is NULL.
func timeText(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// nullText is a text column that may be NULL; an empty string is written as NULL.
func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// programColumns are the columns of programs, in the order scanProgram reads them.
const programColumns = `name, package, module, version, query, go_version, path, installed_at, updated_at, no_desktop,
  desktop_id, desktop_name, desktop_comment, desktop_terminal, desktop_icon, available_version, checked_at`

// scanner is a row or rows.
type scanner interface{ Scan(dest ...any) error }

// scanProgram reads a row of programs.
func scanProgram(row scanner) (Program, error) {
	var p Program
	var installed, updated string
	var noDesktop int
	var id, name, comment, icon, available, checked sql.NullString
	var terminal sql.NullInt64
	if err := row.Scan(&p.Name, &p.Package, &p.Module, &p.Version, &p.Query, &p.GoVersion, &p.Path, &installed, &updated,
		&noDesktop, &id, &name, &comment, &terminal, &icon, &available, &checked); err != nil {
		return Program{}, err
	}
	var err error
	if p.InstalledAt, err = time.Parse(time.RFC3339Nano, installed); err != nil {
		return Program{}, err
	}
	if p.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return Program{}, err
	}
	if checked.Valid {
		if p.CheckedAt, err = time.Parse(time.RFC3339Nano, checked.String); err != nil {
			return Program{}, err
		}
	}
	p.NoDesktop = noDesktop != 0
	p.AvailableVersion = available.String
	if id.Valid {
		p.Desktop = &Desktop{ID: id.String, Name: name.String, Comment: comment.String, Terminal: terminal.Int64 != 0, Icon: icon.String}
	}
	return p, nil
}

// Programs returns every installed program, in the order of their names.
func (s *Store) Programs(ctx context.Context) ([]Program, error) {
	db, err := s.conn(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT "+programColumns+" FROM programs ORDER BY name")
	if err != nil {
		return nil, errors.NewErr(TagProgramsFailed, err).SetMetadata("path", s.path)
	}
	var programs []Program
	for rows.Next() {
		p, err := scanProgram(rows)
		if err != nil {
			_ = rows.Close()
			return nil, errors.NewErr(TagRowInvalid, err).SetMetadata("path", s.path)
		}
		programs = append(programs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagProgramsReadFailed, err).SetMetadata("path", s.path)
	}
	files, err := s.files(ctx, db, "")
	if err != nil {
		return nil, err
	}
	for i := range programs {
		programs[i].Files = files[programs[i].Name]
	}
	return programs, nil
}

// files returns the files of every program (or of one, when name is not empty), sorted.
func (s *Store) files(ctx context.Context, db *sql.DB, name string) (map[string][]string, error) {
	query, args := "SELECT program, path FROM files ORDER BY program, path", []any{}
	if name != "" {
		query, args = "SELECT program, path FROM files WHERE program = ? ORDER BY path", []any{name}
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errors.NewErr(TagFilesFailed, err).SetMetadata("path", s.path)
	}
	defer func() { _ = rows.Close() }()
	out := map[string][]string{}
	for rows.Next() {
		var program, path string
		if err := rows.Scan(&program, &path); err != nil {
			return nil, errors.NewErr(TagFilesScanFailed, err).SetMetadata("path", s.path)
		}
		out[program] = append(out[program], path)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagFilesReadFailed, err).SetMetadata("path", s.path)
	}
	return out, nil
}

// Get returns one program; ok is false when it is not installed.
func (s *Store) Get(ctx context.Context, name string) (Program, bool, error) {
	db, err := s.conn(ctx, false)
	if err != nil || db == nil {
		return Program{}, false, err
	}
	p, err := scanProgram(db.QueryRowContext(ctx, "SELECT "+programColumns+" FROM programs WHERE name = ?", name))
	if errors.Is(err, sql.ErrNoRows) {
		return Program{}, false, nil
	}
	if err != nil {
		return Program{}, false, errors.NewErr(TagGetFailed, err).SetMetadata("path", s.path, "program", name)
	}
	files, err := s.files(ctx, db, name)
	if err != nil {
		return Program{}, false, err
	}
	p.Files = files[name]
	return p, true, nil
}

// Put puts a program into the list, with its files, replacing what was there under its name.
func (s *Store) Put(ctx context.Context, p Program) error {
	if p.Name == "" || p.Package == "" || p.Module == "" || p.Version == "" || p.Query == "" || p.Path == "" ||
		p.InstalledAt.IsZero() || p.UpdatedAt.IsZero() {
		return errors.New(TagProgramInvalid, "a program needs a name, package, module, version, query, path and times", "program", p.Name)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	var id, name, comment, icon, terminal any
	if p.Desktop != nil {
		id, name, comment, icon = p.Desktop.ID, p.Desktop.Name, p.Desktop.Comment, p.Desktop.Icon
		terminal = 0
		if p.Desktop.Terminal {
			terminal = 1
		}
	}
	noDesktop := 0
	if p.NoDesktop {
		noDesktop = 1
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO programs ("+programColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		p.Name, p.Package, p.Module, p.Version, p.Query, p.GoVersion, p.Path, timeText(p.InstalledAt), timeText(p.UpdatedAt),
		noDesktop, id, name, comment, terminal, icon, nullText(p.AvailableVersion), timeText(p.CheckedAt)); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagPutFailed, err).SetMetadata("path", s.path, "program", p.Name)
	}
	// INSERT OR REPLACE deleted the old row, and with it (ON DELETE CASCADE) its files.
	for _, f := range p.Files {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO files (program, path) VALUES (?, ?)", p.Name, f); err != nil {
			_ = tx.Rollback()
			return errors.NewErr(TagPutFilesFailed, err).SetMetadata("path", s.path, "program", p.Name)
		}
	}
	return s.commit(tx)
}

// Delete takes a program off the list, with its files. A program that is not there is no error.
func (s *Store) Delete(ctx context.Context, name string) error {
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM programs WHERE name = ?", name); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagDeleteFailed, err).SetMetadata("path", s.path, "program", name)
	}
	return s.commit(tx)
}

// SetChecked records what a check found for a program: the version found (empty when up to
// date) and when. A program that is not there is no error.
func (s *Store) SetChecked(ctx context.Context, name, available string, at time.Time) error {
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE programs SET available_version = ?, checked_at = ? WHERE name = ?",
		nullText(available), timeText(at), name); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagCheckedFailed, err).SetMetadata("path", s.path, "program", name)
	}
	return s.commit(tx)
}

// Settings returns the settings that were set: each value as the JSON text it was saved as.
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	db, err := s.conn(ctx, false)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if db == nil {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return nil, errors.NewErr(TagSettingsFailed, err).SetMetadata("path", s.path)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, errors.NewErr(TagSettingsScanFailed, err).SetMetadata("path", s.path)
		}
		out[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagSettingsReadFailed, err).SetMetadata("path", s.path)
	}
	return out, nil
}

// SetSetting saves a setting's value as JSON text.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	if key == "" {
		return errors.New(TagSettingKeyInvalid, "a setting needs a key")
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, value); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagSetSettingFailed, err).SetMetadata("path", s.path, "key", key)
	}
	return s.commit(tx)
}
