package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/rm4n0s/errors"
)

// The Tags of the iOS devices' lists.
const (
	TagIOSAppInvalid         = "StoreIOSAppInvalid"
	TagPutIOSAppFailed       = "StorePutIOSAppFailed"
	TagRemoveIOSAppIDInvalid = "StoreRemoveIOSAppIDInvalid"
	TagRemoveIOSAppFailed    = "StoreRemoveIOSAppFailed"
	TagIOSAppsFailed         = "StoreIOSAppsFailed"
	TagIOSAppRowInvalid      = "StoreIOSAppRowInvalid"
	TagIOSAppsReadFailed     = "StoreIOSAppsReadFailed"
	TagIOSDevicesFailed      = "StoreIOSDevicesFailed"
	TagIOSDeviceRowInvalid   = "StoreIOSDeviceRowInvalid"
	TagIOSDevicesReadFailed  = "StoreIOSDevicesReadFailed"
	TagIOSCheckedAppInvalid  = "StoreIOSCheckedAppInvalid"
	TagIOSCheckedFailed      = "StoreIOSCheckedFailed"
)

// iosAppsTable is the table of what Soft installed on each iOS device and Simulator
// (docs/SPEC.md §11, §23), which version 6 added.
const iosAppsTable = `
CREATE TABLE ios_apps (
  device            TEXT NOT NULL,
  simulator         INTEGER NOT NULL,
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
  team              TEXT NOT NULL,
  expires_at        TEXT,
  installed_at      TEXT NOT NULL,
  updated_at        TEXT NOT NULL,
  available_version TEXT,
  checked_at        TEXT,
  PRIMARY KEY (device, app_id)
) STRICT, WITHOUT ROWID;`

// IOSApp is an app that Soft installed on an iOS device or Simulator: a row of ios_apps.
type IOSApp struct {
	// Device is the device's or Simulator's UDID.
	Device string
	// Simulator says that Device is a Simulator.
	Simulator bool
	// AppID is the bundle identifier.
	AppID string
	// Name is the program's name: the last element of its package.
	Name string
	// Label is the name under the icon.
	Label string
	// Model is the device's name and model when it was last seen.
	Model string
	// Package, Module, Version, Query and Toolchain are as in Program.
	Package, Module, Version, Query, Toolchain string
	// Tool is the tool and its version that built the app: "glutter-ios v1.17.16".
	Tool string
	// Team is the Apple development team that signed it; empty for a Simulator.
	Team string
	// ExpiresAt is the end of its provisioning profile; zero for a Simulator.
	ExpiresAt time.Time
	// InstalledAt and UpdatedAt are when it was first installed and last changed.
	InstalledAt, UpdatedAt time.Time
	// AvailableVersion is what the last check found; empty when up to date or never checked.
	AvailableVersion string
	// CheckedAt is when the app was last checked; zero when never.
	CheckedAt time.Time
}

// IOSDevice is an iOS device or Simulator that Soft installed apps on.
type IOSDevice struct {
	// UDID is the device's; Model its name and model when it was last seen.
	UDID, Model string
	// Simulator says that it is a Simulator.
	Simulator bool
}

// iosColumns are the columns of ios_apps, in the order scanIOSApp reads them.
const iosColumns = `device, simulator, app_id, name, label, model, package, module, version, query, toolchain, tool, team,
  expires_at, installed_at, updated_at, available_version, checked_at`

// scanIOSApp reads a row of ios_apps.
func scanIOSApp(row scanner) (IOSApp, error) {
	var a IOSApp
	var installed, updated string
	var expires, available, checked sql.NullString
	if err := row.Scan(&a.Device, &a.Simulator, &a.AppID, &a.Name, &a.Label, &a.Model, &a.Package, &a.Module, &a.Version, &a.Query,
		&a.Toolchain, &a.Tool, &a.Team, &expires, &installed, &updated, &available, &checked); err != nil {
		return IOSApp{}, err
	}
	var err error
	if a.InstalledAt, err = time.Parse(time.RFC3339Nano, installed); err != nil {
		return IOSApp{}, err
	}
	if a.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return IOSApp{}, err
	}
	for _, f := range []struct {
		text sql.NullString
		to   *time.Time
	}{{expires, &a.ExpiresAt}, {checked, &a.CheckedAt}} {
		if f.text.Valid {
			if *f.to, err = time.Parse(time.RFC3339Nano, f.text.String); err != nil {
				return IOSApp{}, err
			}
		}
	}
	a.AvailableVersion = available.String
	return a, nil
}

// PutIOSApp puts an app into its device's list, replacing what was there under its bundle
// identifier.
func (s *Store) PutIOSApp(ctx context.Context, a IOSApp) error {
	if a.Device == "" || a.AppID == "" || a.Name == "" || a.Label == "" || a.Package == "" || a.Module == "" || a.Version == "" ||
		a.Query == "" || a.Tool == "" || a.InstalledAt.IsZero() || a.UpdatedAt.IsZero() || a.Simulator != (a.Team == "") ||
		a.Simulator != a.ExpiresAt.IsZero() {
		return errors.New(TagIOSAppInvalid, "an app of an iOS device needs a device, an ID, a name, a label, a package, module, version, query, tool and times, and a team and an end unless it is on a Simulator",
			"device", a.Device, "appID", a.AppID)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO ios_apps ("+iosColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		a.Device, a.Simulator, a.AppID, a.Name, a.Label, a.Model, a.Package, a.Module, a.Version, a.Query, a.Toolchain, a.Tool, a.Team,
		timeText(a.ExpiresAt), timeText(a.InstalledAt), timeText(a.UpdatedAt), nullText(a.AvailableVersion), timeText(a.CheckedAt)); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagPutIOSAppFailed, err).SetMetadata("path", s.path, "device", a.Device, "appID", a.AppID)
	}
	return s.commit(tx)
}

// RemoveIOSApp takes an app off its device's list. An app that is not there is no error.
func (s *Store) RemoveIOSApp(ctx context.Context, device, appID string) error {
	if device == "" || appID == "" {
		return errors.New(TagRemoveIOSAppIDInvalid, "taking an app off an iOS device's list needs the device and the app's ID", "device", device, "appID", appID)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM ios_apps WHERE device = ? AND app_id = ?", device, appID); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagRemoveIOSAppFailed, err).SetMetadata("path", s.path, "device", device, "appID", appID)
	}
	return s.commit(tx)
}

// IOSApps returns the apps of a device's list, in the order of their names, then their IDs.
func (s *Store) IOSApps(ctx context.Context, device string) ([]IOSApp, error) {
	db, err := s.conn(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT "+iosColumns+" FROM ios_apps WHERE device = ? ORDER BY name, app_id", device)
	if err != nil {
		return nil, errors.NewErr(TagIOSAppsFailed, err).SetMetadata("path", s.path, "device", device)
	}
	defer func() { _ = rows.Close() }()
	var apps []IOSApp
	for rows.Next() {
		a, err := scanIOSApp(rows)
		if err != nil {
			return nil, errors.NewErr(TagIOSAppRowInvalid, err).SetMetadata("path", s.path, "device", device)
		}
		apps = append(apps, a)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagIOSAppsReadFailed, err).SetMetadata("path", s.path, "device", device)
	}
	return apps, nil
}

// IOSDevices returns the devices and Simulators whose lists hold an app, in the order of their
// UDIDs, each with the model of its most recently changed app.
func (s *Store) IOSDevices(ctx context.Context) ([]IOSDevice, error) {
	db, err := s.conn(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	// SQLite takes the bare columns of a max() aggregate from the row of the max.
	rows, err := db.QueryContext(ctx, "SELECT device, model, simulator, max(updated_at) FROM ios_apps GROUP BY device ORDER BY device")
	if err != nil {
		return nil, errors.NewErr(TagIOSDevicesFailed, err).SetMetadata("path", s.path)
	}
	defer func() { _ = rows.Close() }()
	var devices []IOSDevice
	for rows.Next() {
		var d IOSDevice
		var updated string
		if err := rows.Scan(&d.UDID, &d.Model, &d.Simulator, &updated); err != nil {
			return nil, errors.NewErr(TagIOSDeviceRowInvalid, err).SetMetadata("path", s.path)
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagIOSDevicesReadFailed, err).SetMetadata("path", s.path)
	}
	return devices, nil
}

// SetIOSChecked records what a check found for an app of an iOS device: the version found
// (empty when up to date) and when. An app that is not there is no error.
func (s *Store) SetIOSChecked(ctx context.Context, device, appID, available string, at time.Time) error {
	if device == "" || appID == "" {
		return errors.New(TagIOSCheckedAppInvalid, "a check of an app of an iOS device needs the device and the app's ID", "device", device, "appID", appID)
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE ios_apps SET available_version = ?, checked_at = ? WHERE device = ? AND app_id = ?",
		nullText(available), timeText(at), device, appID); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagIOSCheckedFailed, err).SetMetadata("path", s.path, "device", device, "appID", appID)
	}
	return s.commit(tx)
}
