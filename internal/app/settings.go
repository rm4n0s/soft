package app

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/desktop"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// The Tags of the errors of the settings.
const (
	TagExecutableUnknown = "AppExecutableUnknown"
)

// gsoftName is the name of the desktop app's program.
const gsoftName = "gsoft"

// Settings reads the settings from the database. A saved value that does not fit follows its
// default and is logged (docs/SPEC.md §13.1).
func (a *App) Settings(ctx context.Context) (settings.Snapshot, error) {
	saved, err := a.store.Settings(ctx)
	if err != nil {
		return settings.Snapshot{}, err
	}
	snap, problems := settings.FromSaved(saved)
	for _, p := range problems {
		a.log.Warn("a saved setting does not fit and follows its default", "key", p.Key, "saved", p.Saved)
	}
	return snap, nil
}

// Set checks a setting's value, does what the change asks for, and saves it (docs/SPEC.md
// §13.1). A value the setting already has changes nothing. When the change's effect fails
// (login.start cannot write its entry), the setting is not saved.
func (a *App) Set(ctx context.Context, key string, value any) error {
	text, err := settings.Encode(key, value)
	if err != nil {
		return err
	}
	current, err := a.Settings(ctx)
	if err != nil {
		return err
	}
	if current.Value(key) == value {
		return nil
	}
	if key == settings.LoginStart {
		if err := a.applyLoginStart(ctx, value.(bool)); err != nil {
			return err
		}
	}
	if err := a.store.SetSetting(ctx, key, text); err != nil {
		return err
	}
	a.log.Info("setting changed", "key", key, "value", settings.Format(value))
	return nil
}

// SetLastCheck records when a check that updates.check started ran.
func (a *App) SetLastCheck(ctx context.Context, t time.Time) error {
	return a.store.SetSetting(ctx, settings.LastCheck, settings.EncodeLastCheck(t))
}

// autostart is the autostart entry of the user's desktop.
func (a *App) autostart() desktop.Autostart {
	return desktop.Autostart{Dir: a.Dirs().Autostart}
}

// applyLoginStart writes or removes the autostart entry.
func (a *App) applyLoginStart(ctx context.Context, on bool) error {
	if !on {
		return a.autostart().Remove(ctx)
	}
	program, icon, err := a.gsoft(ctx)
	if err != nil {
		return err
	}
	return a.autostart().Write(ctx, program, icon)
}

// gsoft returns the path of the desktop app that the autostart entry starts, and the name of
// Soft's own icon when gsoft is installed with a menu entry: the running program itself when it
// is gsoft, else gsoft in the programs folder (docs/SPEC.md §10.1).
func (a *App) gsoft(ctx context.Context) (program, icon string, err error) {
	if p, ok, err := a.store.Get(ctx, gsoftName); err != nil {
		return "", "", err
	} else if ok && p.Desktop != nil && p.Desktop.Icon != "" {
		icon = p.Desktop.ID
	}
	if a.program == gsoftName {
		exe := a.executable
		if exe == "" {
			if exe, err = os.Executable(); err != nil {
				return "", "", errors.NewErr(TagExecutableUnknown, err)
			}
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		return filepath.Clean(exe), icon, nil
	}
	bin, err := a.binDir(ctx)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(bin, gsoftName), icon, nil
}

// EnsureAutostart writes the autostart entry again when login.start is on and the entry is
// missing or starts another program (docs/SPEC.md §10.1). gsoft calls it when it starts.
func (a *App) EnsureAutostart(ctx context.Context) error {
	snap, err := a.Settings(ctx)
	if err != nil || !snap.Bool(settings.LoginStart) {
		return err
	}
	program, icon, err := a.gsoft(ctx)
	if err != nil {
		return err
	}
	ok, err := a.autostart().UpToDate(ctx, program, icon)
	if err != nil || ok {
		return err
	}
	return a.autostart().Write(ctx, program, icon)
}
