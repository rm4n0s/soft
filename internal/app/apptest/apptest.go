// Package apptest is test support for the UIs (docs/SPEC.md §4.1): a fake application with
// fixed content, for golden files and for driving a UI without building anything.
package apptest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// Now is the time the fixed content is relative to.
var Now = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

// Programs returns a fixed list of installed programs, sorted by name, that shows every state:
// an application with an update available, one up to date, one whose file is missing, a pinned
// command line program, and one that was never checked.
func Programs() []app.Program {
	day := 24 * time.Hour
	return []app.Program{
		{Program: store.Program{
			Name: "editor", Package: "example.com/editor/cmd/editor", Module: "example.com/editor", Version: "v2.3.0",
			Query: "latest", GoVersion: "go1.27.4", Path: "/home/user/go/bin/editor",
			InstalledAt: Now.Add(-40 * day), UpdatedAt: Now.Add(-3 * day), CheckedAt: Now.Add(-2 * time.Hour),
			Desktop: &store.Desktop{ID: "io.example.Editor", Name: "Editor", Comment: "Writes text", Icon: "io.example.Editor"},
			Files: []string{
				"/home/user/.local/share/applications/io.example.Editor.desktop",
				"/home/user/.local/share/icons/hicolor/scalable/apps/io.example.Editor.svg",
			},
		}},
		{Program: store.Program{
			Name: "lint", Package: "example.com/lint/cmd/lint", Module: "example.com/lint", Version: "v0.9.1",
			Query: "v0.9.1", GoVersion: "go1.26.2", Path: "/home/user/go/bin/lint",
			InstalledAt: Now.Add(-90 * day), UpdatedAt: Now.Add(-90 * day), CheckedAt: Now.Add(-2 * time.Hour),
			NoDesktop: true,
		}},
		{Program: store.Program{
			Name: "notes", Package: "example.com/notes", Module: "example.com/notes", Version: "v1.2.0",
			Query: "v1", GoVersion: "go1.27.4", Path: "/home/user/go/bin/notes",
			InstalledAt: Now.Add(-10 * day), UpdatedAt: Now.Add(-10 * day),
			Desktop: &store.Desktop{ID: "notes", Name: "Notes", Icon: "notes"},
			Files: []string{
				"/home/user/.local/share/applications/notes.desktop",
				"/home/user/.local/share/icons/hicolor/48x48/apps/notes.png",
			},
		}, Missing: true},
		{Program: store.Program{
			Name: "tool", Package: "example.com/tool/cmd/tool", Module: "example.com/tool", Version: "v0.1.0",
			Query: "latest", GoVersion: "go1.27.4", Path: "/home/user/go/bin/tool",
			InstalledAt: Now.Add(-1 * day), UpdatedAt: Now.Add(-1 * day),
		}},
		{Program: store.Program{
			Name: "viewer", Package: "example.com/viewer/cmd/viewer", Module: "example.com/viewer", Version: "v1.0.0",
			Query: "latest", GoVersion: "go1.27.4", Path: "/home/user/go/bin/viewer",
			InstalledAt: Now.Add(-20 * day), UpdatedAt: Now.Add(-20 * day), CheckedAt: Now.Add(-2 * time.Hour),
			AvailableVersion: "v1.1.0",
			Desktop:          &store.Desktop{ID: "viewer", Name: "Viewer", Comment: "Looks at pictures", Icon: "viewer"},
			Files: []string{
				"/home/user/.local/share/applications/viewer.desktop",
				"/home/user/.local/share/icons/hicolor/256x256/apps/viewer.png",
				"/home/user/.local/share/icons/hicolor/scalable/apps/viewer.svg",
			},
		}},
	}
}

// Fake is an application with content that a test sets. It is safe for concurrent use: the UIs
// call it from their operations' goroutines.
type Fake struct {
	mu          sync.Mutex
	programs    []app.Program
	programsErr func() error
	calls       []string
}

// NewFake returns a fake application that lists programs.
func NewFake(programs []app.Program) *Fake {
	return &Fake{programs: slices.Clone(programs)}
}

// SetPrograms changes what the fake lists.
func (f *Fake) SetPrograms(programs []app.Program) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.programs = slices.Clone(programs)
}

// FailPrograms makes Programs return what fail returns, called inside Programs, so that the
// error's route goes through it (nil makes it list again).
func (f *Fake) FailPrograms(fail func() error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.programsErr = fail
}

// Calls returns the names of the methods called so far, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Programs returns the programs the fake was given, or the error it was told to fail with.
func (f *Fake) Programs(ctx context.Context) ([]app.Program, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "Programs")
	if f.programsErr != nil {
		if err := f.programsErr(); err != nil {
			return nil, err
		}
	}
	return slices.Clone(f.programs), nil
}
