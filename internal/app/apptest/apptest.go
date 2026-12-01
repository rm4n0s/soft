// Package apptest is test support for the UIs (docs/SPEC.md §4.1): a fake application with
// fixed content, for golden files and for driving a UI without building anything.
package apptest

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/storage"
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
			Query: "latest", Toolchain: "go1.27.4", Path: "/home/user/go/bin/editor",
			InstalledAt: Now.Add(-40 * day), UpdatedAt: Now.Add(-3 * day), CheckedAt: Now.Add(-2 * time.Hour),
			Desktop: &store.Desktop{ID: "io.example.Editor", Name: "Editor", Comment: "Writes text", Icon: "io.example.Editor"},
			Files: []string{
				"/home/user/.local/share/applications/io.example.Editor.desktop",
				"/home/user/.local/share/icons/hicolor/scalable/apps/io.example.Editor.svg",
			},
		}},
		{Program: store.Program{
			Name: "lint", Package: "example.com/lint/cmd/lint", Module: "example.com/lint", Version: "v0.9.1",
			Query: "v0.9.1", Toolchain: "go1.26.2", Path: "/home/user/go/bin/lint",
			InstalledAt: Now.Add(-90 * day), UpdatedAt: Now.Add(-90 * day), CheckedAt: Now.Add(-2 * time.Hour),
			NoDesktop: true,
		}},
		{Program: store.Program{
			Name: "notes", Package: "example.com/notes", Module: "example.com/notes", Version: "v1.2.0",
			Query: "v1", Toolchain: "go1.27.4", Path: "/home/user/go/bin/notes",
			InstalledAt: Now.Add(-10 * day), UpdatedAt: Now.Add(-10 * day),
			Desktop: &store.Desktop{ID: "notes", Name: "Notes", Icon: "notes"},
			Files: []string{
				"/home/user/.local/share/applications/notes.desktop",
				"/home/user/.local/share/icons/hicolor/48x48/apps/notes.png",
			},
		}, Missing: true},
		{Program: store.Program{
			Name: "tool", Package: "example.com/tool/cmd/tool", Module: "example.com/tool", Version: "v0.1.0",
			Query: "latest", Toolchain: "go1.27.4", Path: "/home/user/go/bin/tool",
			InstalledAt: Now.Add(-1 * day), UpdatedAt: Now.Add(-1 * day),
		}},
		{Program: store.Program{
			Name: "viewer", Package: "example.com/viewer/cmd/viewer", Module: "example.com/viewer", Version: "v1.0.0",
			Query: "latest", Toolchain: "go1.27.4", Path: "/home/user/go/bin/viewer",
			InstalledAt: Now.Add(-20 * day), UpdatedAt: Now.Add(-20 * day), CheckedAt: Now.Add(-2 * time.Hour),
			AvailableVersion: "v1.1.0",
			Requires:         []string{"example.com/viewer/cmd/viewer-thumbs"},
			Desktop:          &store.Desktop{ID: "viewer", Name: "Viewer", Comment: "Looks at pictures", Icon: "viewer"},
			Files: []string{
				"/home/user/.local/share/applications/viewer.desktop",
				"/home/user/.local/share/icons/hicolor/256x256/apps/viewer.png",
				"/home/user/.local/share/icons/hicolor/scalable/apps/viewer.svg",
			},
		}},
	}
}

// Fake is an application with content that a test sets. Its operations work on its own list
// and report progress like the real ones; a test replaces one with its On… field (set before the
// UI runs) to give other results or an error. It is safe for concurrent use: the UIs call it
// from their operations' goroutines.
type Fake struct {
	// OnInstall, OnCheck, OnUpdate and OnRemove, when set, run in place of the fake's own
	// operations.
	OnInstall func(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error)
	OnCheck   func(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error)
	OnUpdate  func(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error)
	OnRemove  func(ctx context.Context, names []string, progress app.Progress) ([]string, error)
	// OnSettings and OnSet, when set, run in place of the fake's own Settings and Set.
	OnSettings func(ctx context.Context) (settings.Snapshot, error)
	OnSet      func(ctx context.Context, key string, value any) error
	// OnReview and OnAbout, when set, run in place of the fake's own Review and About.
	OnReview func(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	OnAbout  func(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	// OnKeyStatus and OnSetKey, when set, run in place of the fake's own KeyStatus and SetKey.
	OnKeyStatus func(ctx context.Context) (bool, error)
	OnSetKey    func(ctx context.Context, key string) error
	// OnOpen, when set, runs in place of the fake's own Open.
	OnOpen func(ctx context.Context, name string) (app.Opened, error)
	// OnFromProfiles and OnSearch, when set, run in place of the fake's own Featured and Search.
	OnFromProfiles func(ctx context.Context) (app.Results, error)
	OnSearch       func(ctx context.Context, words string, all bool, page int) (app.Results, error)
	// OnAndroidPhones, OnAndroidInstall, OnAndroidCheck, OnAndroidUpdate, OnAndroidRemove and
	// OnAndroidOpen, when set, run in place of the fake's own.
	OnAndroidPhones  func(ctx context.Context) ([]android.Phone, error)
	OnAndroidInstall func(ctx context.Context, device string, args []string, opts app.AndroidInstallOptions, progress app.Progress) ([]app.AndroidResult, error)
	OnAndroidCheck   func(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error)
	OnAndroidUpdate  func(ctx context.Context, device string, names []string, confirm app.AndroidConfirm, progress app.Progress) ([]app.AndroidResult, error)
	OnAndroidRemove  func(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error)
	OnAndroidOpen    func(ctx context.Context, device, name string) error
	// OnIOSDevices and OnIOSOpen, when set, run in place of the fake's own.
	OnIOSDevices func(ctx context.Context) ([]ios.Device, error)
	OnIOSOpen    func(ctx context.Context, device, name string) error
	// OnIOSTeam, when set, answers IOSTeam instead of the team SetIOSTeam gave.
	OnIOSTeam func(ctx context.Context) (app.IOSTeamInfo, error)

	mu          sync.Mutex
	phones      []android.Phone
	phoneApps   map[string][]app.AndroidApp
	iosDevices  []ios.Device
	iosApps     map[string][]app.IOSApp
	iosTeam     app.IOSTeamInfo
	signingKey  bool
	programs    []app.Program
	programsErr func() error
	calls       []string
	hold        chan struct{}
	saved       map[string]string
	icons       map[string]app.Icon
	reports     []app.Report
	key         string
	modules     map[string]app.PickQuestion
	results     []app.Result
	token       string
	// profiles are the profiles, profileTokens their tokens by login in lower case; nil
	// profiles are the profile of a new Soft.
	profiles      []app.Profile
	profileTokens map[string]string
}

// NewFake returns a fake application that lists programs, with the default settings.
func NewFake(programs []app.Program) *Fake {
	return &Fake{programs: slices.Clone(programs), saved: map[string]string{}}
}

// SetIcon gives the program name an icon.
func (f *Fake) SetIcon(name string, icon app.Icon) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.icons == nil {
		f.icons = map[string]app.Icon{}
	}
	f.icons[name] = icon
}

// ProgramIcon returns the icon SetIcon gave the program.
func (f *Fake) ProgramIcon(ctx context.Context, p app.Program) (app.Icon, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	icon, ok := f.icons[p.Name]
	return icon, ok, nil
}

// Dirs returns fixed folders under /home/user.
func (f *Fake) Dirs() storage.Dirs {
	return storage.Dirs{
		State: "/home/user/.local/state/soft", Data: "/home/user/.local/share", Bin: "/home/user/go/bin",
		Autostart: "/home/user/.config/autostart", Runtime: "/run/user/1000/soft",
	}
}

// ProgramsDir returns the programs folder of Dirs.
func (f *Fake) ProgramsDir(ctx context.Context) (string, error) {
	return f.Dirs().Bin, nil
}

// Settings returns the settings set so far, the others at their defaults.
func (f *Fake) Settings(ctx context.Context) (settings.Snapshot, error) {
	f.record("Settings", nil)
	if f.OnSettings != nil {
		return f.OnSettings(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	snap, _ := settings.FromSaved(f.saved)
	return snap, nil
}

// Set checks and keeps a setting's value, like the real one, without its effects.
func (f *Fake) Set(ctx context.Context, key string, value any) error {
	f.record("Set", []string{key, settings.Format(value)})
	if f.OnSet != nil {
		return f.OnSet(ctx, key, value)
	}
	text, err := settings.Encode(key, value)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved[key] = text
	return nil
}

// SetLastCheck keeps when a check that updates.check started ran.
func (f *Fake) SetLastCheck(ctx context.Context, t time.Time) error {
	f.record("SetLastCheck", []string{t.UTC().Format(time.RFC3339)})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved[settings.LastCheck] = settings.EncodeLastCheck(t)
	return nil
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

// Hold makes the fake's own operations wait, after they reported their progress and before they
// change anything, until Release is called or their context ends.
func (f *Fake) Hold() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hold = make(chan struct{})
}

// Release lets the operations that Hold stopped go on.
func (f *Fake) Release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hold != nil {
		close(f.hold)
		f.hold = nil
	}
}

// Calls returns the calls made so far, in order: "Programs", "Install a b", "Check", "Update
// viewer", "Remove viewer", "Settings", "Set updates.check daily", "SetLastCheck <time>".
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// record adds a call and returns the channel of a Hold, nil when there is none.
func (f *Fake) record(call string, names []string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(names) > 0 {
		call += " " + strings.Join(names, " ")
	}
	f.calls = append(f.calls, call)
	return f.hold
}

// wait waits for a Hold to be released; it returns ctx's error when the context ends first.
func wait(ctx context.Context, hold chan struct{}) error {
	if hold == nil {
		return nil
	}
	select {
	case <-hold:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Programs returns the programs the fake was given, or the error it was told to fail with.
func (f *Fake) Programs(ctx context.Context) ([]app.Program, error) {
	f.record("Programs", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.programsErr != nil {
		if err := f.programsErr(); err != nil {
			return nil, err
		}
	}
	return slices.Clone(f.programs), nil
}

// emit reports a stage to a progress that may be nil.
func emit(progress app.Progress, e app.Event) {
	if progress != nil {
		progress(e)
	}
}

// Install installs every argument as a program named after the last element of its package, at
// v1.0.0, without a menu entry; a module that SetModule gave is picked from first. It reports
// building, a line of the Go command, installing and done for each.
func (f *Fake) Install(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
	call := "Install"
	if opts.NoDesktop {
		call += " --no-desktop"
	}
	hold := f.record(call, args)
	if f.OnInstall != nil {
		return f.OnInstall(ctx, args, opts, progress)
	}
	args, picked, err := f.expand(ctx, args, opts.Pick)
	if err != nil {
		return nil, err
	}
	if picked {
		f.record("Picked", args)
	}
	for _, arg := range args {
		emit(progress, app.Stage{Subject: arg, Stage: app.Building})
		emit(progress, app.Output{Subject: arg, Line: "go: downloading " + strings.Split(arg, "@")[0] + " v1.0.0"})
		emit(progress, app.Stage{Subject: arg, Stage: app.Installing})
	}
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	results := make([]app.InstallResult, 0, len(args))
	for _, arg := range args {
		pkg := strings.Split(arg, "@")[0]
		name := path.Base(pkg)
		f.programs = slices.DeleteFunc(f.programs, func(p app.Program) bool { return p.Name == name })
		f.programs = append(f.programs, app.Program{Program: store.Program{
			Name: name, Package: pkg, Module: pkg, Version: "v1.0.0", Query: "latest", InstalledAt: Now, UpdatedAt: Now,
		}})
		results = append(results, app.InstallResult{Arg: arg, Name: name, Package: pkg, After: "v1.0.0"})
		emit(progress, app.Stage{Subject: arg, Stage: app.Done})
	}
	slices.SortFunc(f.programs, func(a, b app.Program) int { return strings.Compare(a.Name, b.Name) })
	return results, nil
}

// selected returns the programs named, or all of them for no names. The caller holds f.mu.
func (f *Fake) selected(names []string) []int {
	var out []int
	for i, p := range f.programs {
		if len(names) == 0 || slices.Contains(names, p.Name) {
			out = append(out, i)
		}
	}
	return out
}

// state is what a check of the fake finds for a program.
func state(p app.Program) app.State {
	switch {
	case p.Missing:
		return app.Missing
	case p.AvailableVersion != "" && p.AvailableVersion != p.Version:
		return app.Outdated
	case pkgarg.IsPinned(p.Query):
		return app.Pinned
	}
	return app.UpToDate
}

// Check finds what the programs' AvailableVersion says, and records it as checked at Now.
func (f *Fake) Check(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error) {
	hold := f.record("Check", names)
	if f.OnCheck != nil {
		return f.OnCheck(ctx, names, progress)
	}
	f.mu.Lock()
	for _, i := range f.selected(names) {
		emit(progress, app.Stage{Subject: f.programs[i].Name, Stage: app.Resolving})
	}
	f.mu.Unlock()
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var results []app.CheckResult
	for _, i := range f.selected(names) {
		p := &f.programs[i]
		available := p.AvailableVersion
		if available == "" {
			available = p.Version
		}
		p.CheckedAt = Now
		results = append(results, app.CheckResult{Name: p.Name, Installed: p.Version, Available: available, State: state(*p)})
	}
	return results, nil
}

// Update installs the available version of every outdated or missing program named (every
// program for no names).
func (f *Fake) Update(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error) {
	hold := f.record("Update", names)
	if f.OnUpdate != nil {
		return f.OnUpdate(ctx, names, progress)
	}
	f.mu.Lock()
	for _, i := range f.selected(names) {
		if s := state(f.programs[i]); s == app.Outdated || s == app.Missing {
			name := f.programs[i].Name
			emit(progress, app.Stage{Subject: name, Stage: app.Building})
			emit(progress, app.Output{Subject: name, Line: "go: downloading " + f.programs[i].Module + " " + f.programs[i].AvailableVersion})
		}
	}
	f.mu.Unlock()
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var results []app.UpdateResult
	for _, i := range f.selected(names) {
		p := &f.programs[i]
		r := app.UpdateResult{Name: p.Name, Before: p.Version, After: p.Version, State: state(*p)}
		if p.Desktop != nil {
			r.Menu = p.Desktop.Name
		}
		if r.State == app.Outdated || r.State == app.Missing {
			if p.AvailableVersion != "" {
				p.Version = p.AvailableVersion
			}
			p.AvailableVersion, p.Missing, p.UpdatedAt, p.CheckedAt = "", false, Now, Now
			r.After, r.Updated = p.Version, true
			emit(progress, app.Stage{Subject: p.Name, Stage: app.Done})
		}
		results = append(results, r)
	}
	return results, nil
}

// Remove takes the programs named out of the list; a name that is not there is left out.
func (f *Fake) Remove(ctx context.Context, names []string, progress app.Progress) ([]string, error) {
	hold := f.record("Remove", names)
	if f.OnRemove != nil {
		return f.OnRemove(ctx, names, progress)
	}
	for _, name := range names {
		emit(progress, app.Stage{Subject: name, Stage: app.Removing})
	}
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var removed []string
	for _, name := range names {
		before := len(f.programs)
		f.programs = slices.DeleteFunc(f.programs, func(p app.Program) bool { return p.Name == name })
		if len(f.programs) < before {
			removed = append(removed, name)
		}
	}
	return removed, nil
}
