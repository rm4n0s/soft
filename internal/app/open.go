package app

import (
	"context"
	"os"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// The Tags of opening a program.
const (
	TagOpenNotInstalled = "OpenProgramNotInstalled"
	TagOpenMissing      = "OpenProgramMissing"
)

// Launcher starts installed programs (launch.Launcher); tests give a fake.
type Launcher interface {
	// Start starts a program by its full path.
	Start(ctx context.Context, path string) error
	// StartInTerminal starts a program in a terminal that stays open until Enter is pressed;
	// terminal is the setting terminal.command.
	StartInTerminal(ctx context.Context, path, name, terminal string) error
}

// Opened says how a program was opened.
type Opened struct {
	// Name is the program's name.
	Name string
	// InTerminal says that it was opened in a terminal.
	InTerminal bool
}

// Open starts an installed program when the user asks (docs/SPEC.md §12.7): by its full path,
// with no arguments; in a terminal when its [[app]] says so or it has none.
func (a *App) Open(ctx context.Context, name string) (Opened, error) {
	p, ok, err := a.store.Get(ctx, name)
	if err != nil {
		return Opened{}, err
	}
	if !ok {
		return Opened{}, errors.New(TagOpenNotInstalled, "no program of that name is installed", "program", name)
	}
	if info, err := os.Stat(p.Path); err != nil || info.IsDir() {
		return Opened{}, errors.New(TagOpenMissing, "the program's file is gone", "program", name, "path", p.Path)
	}
	opened := Opened{Name: name, InTerminal: p.Desktop == nil || p.Desktop.Terminal}
	if opened.InTerminal {
		snap, err := a.Settings(ctx)
		if err != nil {
			return Opened{}, err
		}
		if err := a.launcher.StartInTerminal(ctx, p.Path, name, snap.String(settings.TerminalCommand)); err != nil {
			return Opened{}, err
		}
	} else if err := a.launcher.Start(ctx, p.Path); err != nil {
		return Opened{}, err
	}
	a.log.Info("a program was opened", "program", name, "terminal", opened.InTerminal)
	return opened, nil
}

// OpenWords says that a program was opened.
func OpenWords(o Opened) string {
	if o.InTerminal {
		return "opened " + safeValue(o.Name) + " in a terminal"
	}
	return "opened " + safeValue(o.Name)
}
