package apptest

import (
	"context"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// Notes is a fixed question of picking: a module of an application that requires one of its
// other programs, a command-line program that says it runs in a terminal and one without an
// [[app]].
func Notes() app.PickQuestion {
	return app.PickQuestion{Module: "example.com/notes", Version: "v1.3.0", Choices: []app.Choice{
		{Package: "example.com/notes/cmd/notes", Program: "notes", App: "Notes", ID: "io.example.Notes", Comment: "Writes notes", Requires: []string{"notes-sync"}},
		{Package: "example.com/notes/cmd/notes-sync", Program: "notes-sync", Terminal: true},
		{Package: "example.com/notes/tools/gen", Program: "gen", Terminal: true},
	}}
}

// SetModule makes an install argument that is q's module (with or without a version) ask q
// through InstallOptions.Pick, and install the packages picked.
func (f *Fake) SetModule(q app.PickQuestion) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.modules == nil {
		f.modules = map[string]app.PickQuestion{}
	}
	f.modules[q.Module] = q
}

// expand turns the arguments that are a module SetModule gave into the packages picked from it,
// asking pick, like the real Install; picked says that a module was picked from.
func (f *Fake) expand(ctx context.Context, args []string, pick app.Pick) (out []string, picked bool, err error) {
	for _, arg := range args {
		f.mu.Lock()
		q, ok := f.modules[strings.Split(arg, "@")[0]]
		f.mu.Unlock()
		if !ok {
			out = append(out, arg)
			continue
		}
		if pick == nil {
			return nil, false, errors.New("FakeInstallPickNeeded", "the module has several programs and nothing can ask which", "module", q.Module)
		}
		picked = true
		packages, err := pick(ctx, q)
		if err != nil {
			return nil, false, err
		}
		if len(packages) == 0 {
			return nil, false, errors.New("FakeInstallNothingPicked", "no program was picked", "module", q.Module)
		}
		for _, p := range packages {
			if !slices.ContainsFunc(q.Choices, func(c app.Choice) bool { return c.Package == p }) {
				return nil, false, errors.New("FakeInstallPickInvalid", "a program was picked that the module does not have", "package", p)
			}
			out = append(out, p+"@"+q.Version)
		}
	}
	return out, picked, nil
}

// Open records that the program name was opened, and says it was in a terminal when it has no
// menu entry or its entry says so; a name that is not listed fails.
func (f *Fake) Open(ctx context.Context, name string) (app.Opened, error) {
	f.record("Open", []string{name})
	if f.OnOpen != nil {
		return f.OnOpen(ctx, name)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.programs {
		if p.Name == name {
			return app.Opened{Name: name, InTerminal: p.Desktop == nil || p.Desktop.Terminal}, nil
		}
	}
	return app.Opened{}, errors.New("FakeOpenNotInstalled", "the program is not installed by Soft", "name", name)
}
