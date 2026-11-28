package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/rm4n0s/errors"
)

// The Tags of the phones' lists.
const (
	TagAndroidAppInvalid         = "StoreAndroidAppInvalid"
	TagPutAndroidAppFailed       = "StorePutAndroidAppFailed"
	TagRemoveAndroidAppFailed    = "StoreRemoveAndroidAppFailed"
	TagAndroidAppsFailed         = "StoreAndroidAppsFailed"
	TagAndroidAppRowInvalid      = "StoreAndroidAppRowInvalid"
	TagAndroidAppsReadFailed     = "StoreAndroidAppsReadFailed"
	TagAndroidDevicesFailed      = "StoreAndroidDevicesFailed"
	TagAndroidDeviceRowInvalid   = "StoreAndroidDeviceRowInvalid"
	TagAndroidDevicesReadFailed  = "StoreAndroidDevicesReadFailed"
	TagAndroidCheckedFailed      = "StoreAndroidCheckedFailed"
	TagAndroidCheckedAppInvalid  = "StoreAndroidCheckedAppInvalid"
	TagRemoveAndroidAppIDInvalid = "StoreRemoveAndroidAppIDInvalid"
)

// androidAppsTable is the table of what Soft installed on each phone (docs/SPEC.md §11, §21),
// which version 4 added.
const androidAppsTable = `
CREATE TABLE android_apps (
  device            TEXT NOT NULL,
  app_id            TEXT NOT NULL,
  name              TEXT NOT NULL,
  label             TEXT NOT NULL,
  model             TEXT NOT NULL,
  package           TEXT NOT NULL,
  module            TEXT NOT NULL,
  version           TEXT NOT NULL,
  query             TEXT NOT NULL,
  toolchain         TEXT NOT NULL,
  tool              TEXT NOT NULL,
  installed_at      TEXT NOT NULL,
  updated_at        TEXT NOT NULL,
  available_version TEXT,
  checked_at        TEXT,
  PRIMARY KEY (device, app_id)
) STRICT, WITHOUT ROWID;`

// AndroidApp is an app that Soft installed on a phone: a row of android_apps.
type AndroidApp struct {
	// Device is the phone's serial, as adb says it.
	Device string
	// AppID is the Android application ID.
	AppID string
	// Name is the program's name: the last element of its package.
	Name string
	// Label is the name under the icon.
	Label string
	// Model is the phone's model when it was last seen.
	Model string
	// Package, Module, Version, Query and Toolchain are as in Program.
	Package, Module, Version, Query, Toolchain string
	// Tool is the Android tool and its version that built the app: "glutter-android v1.17.16".
	Tool string
	// InstalledAt and UpdatedAt are when it was first installed and last changed.
	InstalledAt, UpdatedAt time.Time
	// AvailableVersion is what the last check found; empty when up to date or never checked.
	AvailableVersion string
	// CheckedAt is when the app was last checked; zero when never.
	CheckedAt time.Time
}

// AndroidDevice is a phone that Soft installed apps on.
type AndroidDevice struct {
	// Serial is the phone's serial; Model its model when it was last seen.
	Serial, Model string
}

// androidColumns are the columns of android_apps, in the order scanAndroidApp reads them.
const androidColumns = `device, app_id, name, label, model, package, module, version, query, toolchain, tool,
  installed_at, updated_at, available_version, checked_at`

// scanAndroidApp reads a row of android_apps.
func scanAndroidApp(row scanner) (AndroidApp, error) {
	var a AndroidApp
	var installed, updated string
	var available, checked sql.NullString
	if err := row.Scan(&a.Device, &a.AppID, &a.Name, &a.Label, &a.Model, &a.Package, &a.Module, &a.Version, &a.Query,
		&a.Toolchain, &a.Tool, &installed, &updated, &available, &checked); err != nil {
		return AndroidApp{}, err
	}
	var err error
	if a.InstalledAt, err = time.Parse(time.RFC3339Nano, installed); err != nil {
		return AndroidApp{}, err
	}
	if a.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return AndroidApp{}, err
	}
	if checked.Valid {
		if a.CheckedAt, err = time.Parse(time.RFC3339Nano, checked.String); err != nil {
			return AndroidApp{}, err
		}
	}
	a.AvailableVersion = available.String
	return a, nil
}

// PutAndroidApp puts an app into its phone's list, replacing what was there under its ID.
func (s *Store) PutAndroidApp(ctx context.Context, a AndroidApp) error {
	if a.Device == "" || a.AppID == "" || a.Name == "" || a.Label == "" || a.Package == "" || a.Module == "" || a.Version == "" ||
		a.Query == "" || a.Tool == "" || a.InstalledAt.IsZero() || a.UpdatedAt.IsZero() {
		return errors.New(TagAndroidAppInvalid, "an app of a phone needs a phone, an ID, a name, a label, a package, module, version, query, tool and times",
			"device", a.Device, "appID", a.AppID)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO android_apps ("+androidColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		a.Device, a.AppID, a.Name, a.Label, a.Model, a.Package, a.Module, a.Version, a.Query, a.Toolchain, a.Tool,
		timeText(a.InstalledAt), timeText(a.UpdatedAt), nullText(a.AvailableVersion), timeText(a.CheckedAt)); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagPutAndroidAppFailed, err).SetMetadata("path", s.path, "device", a.Device, "appID", a.AppID)
	}
	return s.commit(tx)
}

// RemoveAndroidApp takes an app off its phone's list. An app that is not there is no error.
func (s *Store) RemoveAndroidApp(ctx context.Context, device, appID string) error {
	if device == "" || appID == "" {
		return errors.New(TagRemoveAndroidAppIDInvalid, "taking an app off a phone's list needs the phone and the app's ID", "device", device, "appID", appID)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM android_apps WHERE device = ? AND app_id = ?", device, appID); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagRemoveAndroidAppFailed, err).SetMetadata("path", s.path, "device", device, "appID", appID)
	}
	return s.commit(tx)
}

// AndroidApps returns the apps of a phone's list, in the order of their names, then their IDs.
func (s *Store) AndroidApps(ctx context.Context, device string) ([]AndroidApp, error) {
	db, err := s.conn(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT "+androidColumns+" FROM android_apps WHERE device = ? ORDER BY name, app_id", device)
	if err != nil {
		return nil, errors.NewErr(TagAndroidAppsFailed, err).SetMetadata("path", s.path, "device", device)
	}
	defer func() { _ = rows.Close() }()
	var apps []AndroidApp
	for rows.Next() {
		a, err := scanAndroidApp(rows)
		if err != nil {
			return nil, errors.NewErr(TagAndroidAppRowInvalid, err).SetMetadata("path", s.path, "device", device)
		}
		apps = append(apps, a)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagAndroidAppsReadFailed, err).SetMetadata("path", s.path, "device", device)
	}
	return apps, nil
}

// AndroidDevices returns the phones whose lists hold an app, in the order of their serials, each
// with the model of its most recently changed app.
func (s *Store) AndroidDevices(ctx context.Context) ([]AndroidDevice, error) {
	db, err := s.conn(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	// SQLite takes the bare column of a max() aggregate from the row of the max.
	rows, err := db.QueryContext(ctx, "SELECT device, model, max(updated_at) FROM android_apps GROUP BY device ORDER BY device")
	if err != nil {
		return nil, errors.NewErr(TagAndroidDevicesFailed, err).SetMetadata("path", s.path)
	}
	defer func() { _ = rows.Close() }()
	var devices []AndroidDevice
	for rows.Next() {
		var d AndroidDevice
		var updated string
		if err := rows.Scan(&d.Serial, &d.Model, &updated); err != nil {
			return nil, errors.NewErr(TagAndroidDeviceRowInvalid, err).SetMetadata("path", s.path)
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagAndroidDevicesReadFailed, err).SetMetadata("path", s.path)
	}
	return devices, nil
}

// SetAndroidChecked records what a check found for an app of a phone: the version found (empty
// when up to date) and when. An app that is not there is no error.
func (s *Store) SetAndroidChecked(ctx context.Context, device, appID, available string, at time.Time) error {
	if device == "" || appID == "" {
		return errors.New(TagAndroidCheckedAppInvalid, "a check of an app of a phone needs the phone and the app's ID", "device", device, "appID", appID)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE android_apps SET available_version = ?, checked_at = ? WHERE device = ? AND app_id = ?",
		nullText(available), timeText(at), device, appID); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagAndroidCheckedFailed, err).SetMetadata("path", s.path, "device", device, "appID", appID)
	}
	return s.commit(tx)
}
