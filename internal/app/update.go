package app

import (
	"context"
	"os"
	"slices"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the errors of remove.
const (
	TagRemoveProgramFailed   = "RemoveProgramFailed"
	TagRemoveNoNames         = "RemoveNoNames"
	TagRemoveProgramRequired = "RemoveProgramRequired"
)

// UpdateResult is what an update did for one program.
type UpdateResult struct {
	// Name is the program's name.
	Name string
	// Before is the version that was installed; After the one installed now (the same when
	// nothing was built).
	Before, After string
	// State is what the check found: Outdated and Missing were built.
	State State
	// Updated says that a new build is installed.
	Updated bool
	// Menu is the name of its menu entry; empty when it has none.
	Menu string
	// RequiredBy is the name of the updated program that requires this one, when the update
	// installed it for that reason (D56): its new version requires a program that was not
	// installed. Empty for a program of the list.
	RequiredBy string
	// Warnings say what was left out; they are safe to show.
	Warnings []string
	// Err is why the program was not updated.
	Err error
}

// Update checks the programs with the given names, or every program, and installs what the
// check found outdated or missing (docs/SPEC.md §12.3). A program that fails does not stop the
// others.
func (a *App) Update(ctx context.Context, names []string, progress Progress) ([]UpdateResult, error) {
	l, err := a.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer a.unlock(l)
	programs, err := a.selectPrograms(ctx, names)
	if err != nil {
		return nil, err
	}
	checks, err := a.check(ctx, programs, progress)
	if err != nil && checks == nil {
		return nil, err
	}
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	var bin string
	var tool GoTool
	results := make([]UpdateResult, 0, len(programs))
	for i, p := range programs {
		c := checks[i]
		r := UpdateResult{Name: p.Name, Before: p.Version, After: p.Version, State: c.State, Err: c.Err}
		if p.Desktop != nil {
			r.Menu = p.Desktop.Name
		}
		if c.State != Outdated && c.State != Missing {
			results = append(results, r)
			continue
		}
		if tool == nil {
			if tool, err = a.goTool(ctx); err == nil {
				bin, err = a.binDir(ctx)
			}
			if err != nil {
				return nil, err
			}
		}
		installed, err := a.installOne(ctx, tool, bin, p.Package+"@"+c.Available, build{query: p.Query, noDesktop: p.NoDesktop}, progress)
		for _, res := range installed {
			switch {
			case res.Name == p.Name:
				r.After, r.Menu, r.Warnings, r.Updated = res.After, res.Menu, res.Warnings, true
			case res.RequiredBy != "":
				// A program that the new version requires and that was not installed: it comes
				// before the program that requires it, as it was installed before it.
				results = append(results, UpdateResult{Name: res.Name, Before: res.Before, After: res.After, State: Missing,
					Updated: true, Menu: res.Menu, RequiredBy: res.RequiredBy, Warnings: res.Warnings})
			}
		}
		if err != nil {
			r.Err = err
			errs = append(errs, err)
		}
		results = append(results, r)
	}
	return results, joinErrors(flatten(errs))
}

// flatten turns joined errors into a list of their *errors.Error, so that joining again
// does not nest.
func flatten(errs []error) []error {
	var out []error
	for _, err := range errs {
		all := errors.All(err)
		if len(all) <= 1 {
			out = append(out, err)
			continue
		}
		for _, e := range all {
			out = append(out, e)
		}
	}
	return out
}

// Remove takes programs away: their menu entries and icons, their files, and their place in the
// list (docs/SPEC.md §12.4). Every name must be installed before anything is removed; a program
// that fails does not stop the others.
func (a *App) Remove(ctx context.Context, names []string, progress Progress) ([]string, error) {
	if len(names) == 0 {
		return nil, errors.New(TagRemoveNoNames, "name at least one program to remove")
	}
	l, err := a.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer a.unlock(l)
	programs, err := a.selectPrograms(ctx, names)
	if err != nil {
		return nil, err
	}
	if err := a.checkNotRequired(ctx, programs); err != nil {
		return nil, err
	}
	var removed []string
	var errs []error
	for _, p := range programs {
		progress.emit(Stage{Subject: p.Name, Stage: Removing})
		if err := a.removeOne(ctx, p.Name, p.Path, p.Files); err != nil {
			progress.emit(Stage{Subject: p.Name, Stage: Failed})
			a.log.Error("remove failed", "program", p.Name, "err", err)
			errs = append(errs, err)
			continue
		}
		progress.emit(Stage{Subject: p.Name, Stage: Done})
		a.log.Info("removed", "program", p.Name)
		removed = append(removed, p.Name)
	}
	return removed, joinErrors(errs)
}

// checkNotRequired refuses to remove a program that an installed program requires, unless that
// one is removed with it (docs/SPEC.md §12.4, D56): the program that stays would not work.
func (a *App) checkNotRequired(ctx context.Context, removing []store.Program) error {
	all, err := a.store.Programs(ctx)
	if err != nil {
		return err
	}
	for _, p := range removing {
		for _, other := range all {
			stays := !slices.ContainsFunc(removing, func(r store.Program) bool { return r.Name == other.Name })
			if stays && slices.Contains(other.Requires, p.Package) {
				return errors.New(TagRemoveProgramRequired, "an installed program requires this one; remove that one too, or first",
					"program", p.Name, "requiredBy", other.Name)
			}
		}
	}
	return nil
}

// removeOne removes one program's menu files, its file and its place in the list.
func (a *App) removeOne(ctx context.Context, name, path string, files []string) error {
	if err := a.desktop.Remove(ctx, name, files); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return errors.NewErr(TagRemoveProgramFailed, err).SetMetadata("program", name, "path", path)
	}
	return a.store.Delete(ctx, name)
}
