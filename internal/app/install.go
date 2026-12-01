package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/binfo"
	"github.com/rm4n0s/soft/internal/core/desktop"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the errors of an install.
const (
	TagInstallNoArguments   = "InstallNoArguments"
	TagInstallBinDirFailed  = "InstallBinDirFailed"
	TagInstallStagingFailed = "InstallStagingFailed"
	TagInstallListFailed    = "InstallListFailed"
	TagInstallNothingBuilt  = "InstallNothingBuilt"
	TagProgramNameTaken     = "ProgramNameTaken"
	TagInstallMoveFailed    = "InstallMoveFailed"
	TagInstallRequiresDeep  = "InstallRequiresTooDeep"
)

// maxRequired is the most programs whose installs may wait for one another, each for a program
// that it requires (docs/SPEC.md §12.1).
const maxRequired = 32

// requiresUnknown warns that a program was installed without knowing what it requires.
const requiresUnknown = "what the module says could not be read, so the programs that this one requires are not known"

// stagingPattern names the staging folders in the programs folder (docs/SPEC.md §5.2).
const stagingPattern = ".soft-staging-*"

// InstallOptions are the choices of an install.
type InstallOptions struct {
	// NoDesktop installs the programs without menu entries (--no-desktop).
	NoDesktop bool
	// Pick asks which programs of a module to install; nil cannot ask, and a module of several
	// programs then fails with InstallPickNeeded.
	Pick Pick
}

// InstallResult is what an install did for one program.
type InstallResult struct {
	// Arg is the argument that built the program.
	Arg string
	// Name is the program's name; Package its package.
	Name, Package string
	// Before is the version that was installed before; empty when it was not installed.
	Before string
	// After is the version installed now.
	After string
	// Menu is the name of its menu entry; empty when it has none.
	Menu string
	// RequiredBy is the name of the program that requires this one, when that is why it was
	// installed (D56); empty for a program that was asked for.
	RequiredBy string
	// Warnings say what was left out; they are safe to show.
	Warnings []string
}

// joinErrors returns nil, the one error, or several joined (read them with errors.All).
func joinErrors(errs []error) error {
	switch len(errs) {
	case 0:
		return nil
	case 1:
		return errs[0]
	}
	return errors.Join(errs...)
}

// Install installs packages (docs/SPEC.md §12.1). Every argument is checked before anything
// else; then each is built and installed in turn, and a failing one does not stop the others.
func (a *App) Install(ctx context.Context, args []string, opts InstallOptions, progress Progress) ([]InstallResult, error) {
	if len(args) == 0 {
		return nil, errors.New(TagInstallNoArguments, "name at least one package to install")
	}
	parsed := make([]pkgarg.Arg, 0, len(args))
	for _, s := range args {
		arg, err := pkgarg.Parse(s)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, arg)
	}
	tool, err := a.goTool(ctx)
	if err != nil {
		return nil, err
	}
	// Picking asks the user, so it is done before the lock is taken.
	targets, err := a.expand(ctx, tool, parsed, opts.Pick, progress)
	if err != nil {
		return nil, err
	}
	bin, err := a.binDir(ctx)
	if err != nil {
		return nil, err
	}
	l, err := a.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer a.unlock(l)
	var results []InstallResult
	var errs []error
	for _, t := range targets {
		if requiredAlready(results, t.arg) {
			continue // an earlier argument requires it, so it is installed: not a second time
		}
		res, err := a.installOne(ctx, tool, bin, t.arg, build{query: t.query, noDesktop: opts.NoDesktop}, progress)
		results = append(results, res...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return results, joinErrors(errs)
}

// requiredAlready says whether arg, an argument of an install, names the package of a program
// that the install already installed because an earlier argument requires it (D56).
func requiredAlready(results []InstallResult, arg string) bool {
	pkg, _, _ := strings.Cut(arg, "@")
	return slices.ContainsFunc(results, func(r InstallResult) bool { return r.RequiredBy != "" && r.Package == pkg })
}

// build says how installOne records what it builds.
type build struct {
	// query is the version query to remember.
	query string
	// noDesktop installs without menu entries.
	noDesktop bool
	// requiredBy is the program that requires what is built; empty for what was asked for.
	requiredBy string
	// waiting are the packages whose install waits for this one, because they require it: one
	// of them that is required back is not installed a second time.
	waiting []string
}

// built is a program that go install made in the staging folder.
type built struct {
	name string
	path string
	info binfo.Info
	old  store.Program
	had  bool
	menu *menuPlan
	// requires are the packages of the programs it requires (D56).
	requires []string
}

// menuPlan is the menu entry of a program, checked and ready to write.
type menuPlan struct {
	app   manifest.App
	entry desktop.Entry
	plan  icons.Plan
}

// installOne builds one argument (<package>@<version>) and installs what it made, reporting
// progress under the argument. It is steps 3 to 8 of docs/SPEC.md §12.1.
func (a *App) installOne(ctx context.Context, tool GoTool, bin, arg string, b build, progress Progress) ([]InstallResult, error) {
	results, err := a.installSteps(ctx, tool, bin, arg, b, progress)
	if err != nil {
		progress.emit(Stage{Subject: arg, Stage: Failed})
		a.log.Error("install failed", "arg", arg, "err", err)
		return results, err
	}
	progress.emit(Stage{Subject: arg, Stage: Done})
	return results, nil
}

// installSteps is installOne without the report of its end.
func (a *App) installSteps(ctx context.Context, tool GoTool, bin, arg string, b build, progress Progress) ([]InstallResult, error) {
	progress.emit(Stage{Subject: arg, Stage: Building})
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return nil, errors.NewErr(TagInstallBinDirFailed, err).SetMetadata("dir", bin)
	}
	staging, err := os.MkdirTemp(bin, stagingPattern)
	if err != nil {
		return nil, errors.NewErr(TagInstallStagingFailed, err).SetMetadata("dir", bin)
	}
	defer func() {
		if err := os.RemoveAll(staging); err != nil {
			a.log.Warn("the staging folder could not be removed", "dir", staging, "err", err)
		}
	}()
	if err := tool.Install(ctx, arg, staging, progress.output(arg)); err != nil {
		return nil, err
	}

	progress.emit(Stage{Subject: arg, Stage: Reading})
	programs, err := a.readBuilt(ctx, staging, arg)
	if err != nil {
		return nil, err
	}
	moduleWarnings, err := a.readModule(ctx, tool, bin, arg, programs, b, progress)
	if err != nil {
		return nil, err
	}
	// What the programs require is installed before anything of theirs is changed: a program is
	// never installed without them.
	results, err := a.installRequired(ctx, tool, bin, arg, programs, b, progress)
	if err != nil {
		return results, err
	}

	progress.emit(Stage{Subject: arg, Stage: Installing})
	for i, p := range programs {
		res, err := a.place(ctx, bin, arg, b, p)
		if err != nil {
			return results, err
		}
		if i == 0 {
			res.Warnings = append(moduleWarnings, res.Warnings...)
		}
		results = append(results, res)
	}
	return results, nil
}

// readBuilt reads the programs go install made in the staging folder, and refuses one whose
// name the list holds for another package (docs/SPEC.md §12.1 steps 4 and 5).
func (a *App) readBuilt(ctx context.Context, staging, arg string) ([]*built, error) {
	entries, err := os.ReadDir(staging)
	if err != nil {
		return nil, errors.NewErr(TagInstallListFailed, err).SetMetadata("dir", staging)
	}
	var programs []*built
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(staging, e.Name())
		info, err := a.readInfo(ctx, path)
		if err != nil {
			return nil, err
		}
		p := &built{name: e.Name(), path: path, info: info}
		p.old, p.had, err = a.store.Get(ctx, p.name)
		if err != nil {
			return nil, err
		}
		if p.had && p.old.Package != info.Package {
			return nil, errors.New(TagProgramNameTaken, "a program of that name is installed from another package; remove it first",
				"program", p.name, "package", info.Package, "installed", p.old.Package)
		}
		programs = append(programs, p)
	}
	if len(programs) == 0 {
		return nil, errors.New(TagInstallNothingBuilt, "go install built no program; is it a main package?", "arg", arg)
	}
	sort.Slice(programs, func(i, j int) bool { return programs[i].name < programs[j].name })
	return programs, nil
}

// readModule reads what the module says about the built programs, before anything is changed
// (docs/SPEC.md §12.1 step 6): their menu entries, unless --no-desktop, and the programs they
// require. It returns the warnings of the module. With --no-desktop a program is installed
// whatever its module says, as go install does: a module that cannot be read is then a warning,
// and the programs keep what they required before.
func (a *App) readModule(ctx context.Context, tool GoTool, bin, arg string, programs []*built, b build, progress Progress) ([]string, error) {
	module, version := programs[0].info.Module, programs[0].info.Version
	dir, err := tool.Download(ctx, module, version, progress.output(arg))
	var warnings []string
	if err == nil && !b.noDesktop {
		warnings, err = a.planMenus(ctx, bin, dir, programs)
	}
	if err == nil {
		err = readRequires(ctx, dir, module, programs)
	}
	if err != nil && !b.noDesktop {
		return nil, err
	}
	if err != nil {
		a.log.Warn("the module could not be read, so what its programs require is not known", "arg", arg, "err", err)
		for _, p := range programs {
			p.requires = p.old.Requires
		}
		warnings = append(warnings, requiresUnknown)
	}
	return warnings, nil
}

// readRequires sets what each built program requires, as the soft.toml of its module says
// (docs/SPEC.md §8.1, D56). A module without one requires nothing.
func readRequires(ctx context.Context, dir, module string, programs []*built) error {
	apps, _, _, err := manifest.Read(ctx, dir, module)
	if err != nil {
		return err
	}
	for _, p := range programs {
		if i := slices.IndexFunc(apps, func(app manifest.App) bool { return app.Package == p.info.Package }); i >= 0 {
			p.requires = apps[i].Requires
		}
	}
	return nil
}

// installRequired installs the programs that the built ones require and that the list does not
// hold, each at the version and with the query of the program that requires it, and returns
// what it did (docs/SPEC.md §12.1 step 7, D56). A required program that the list holds is left
// as it is, whatever its version: an update keeps it up to date like any program. When one
// cannot be installed, the error is its own, and nothing of the built programs was changed.
func (a *App) installRequired(ctx context.Context, tool GoTool, bin, arg string, programs []*built, b build, progress Progress) ([]InstallResult, error) {
	waiting := slices.Clone(b.waiting)
	for _, p := range programs {
		waiting = append(waiting, p.info.Package)
	}
	var results []InstallResult
	for _, p := range programs {
		for _, pkg := range p.requires {
			if slices.Contains(waiting, pkg) {
				continue // it is being installed: by this argument, or by one that waits for it
			}
			old, had, err := a.store.Get(ctx, pkgarg.ProgramName(pkg))
			if err != nil {
				return results, err
			}
			if had && old.Package == pkg {
				continue
			}
			if len(waiting) >= maxRequired {
				return results, errors.New(TagInstallRequiresDeep, "too many programs require one another", "arg", arg, "program", p.name, "requires", pkg, "most", maxRequired)
			}
			required := build{query: b.query, noDesktop: b.noDesktop, requiredBy: p.name, waiting: waiting}
			res, err := a.installOne(ctx, tool, bin, pkg+"@"+p.info.Version, required, progress)
			results = append(results, res...)
			if err != nil {
				return results, err
			}
		}
	}
	return results, nil
}

// planMenus reads what the module, in dir, says about its applications, loads and plans their
// icons, and checks that no file of somebody else is in the way, for every program before
// anything is changed (docs/SPEC.md §12.1 step 6). It returns the warnings of the module.
func (a *App) planMenus(ctx context.Context, bin, dir string, programs []*built) ([]string, error) {
	module := programs[0].info.Module
	list := make([]manifest.Program, 0, len(programs))
	for _, p := range programs {
		list = append(list, manifest.Program{Name: p.name, Package: p.info.Package})
	}
	apps, warnings, err := manifest.For(ctx, dir, module, list)
	if err != nil {
		return nil, err
	}
	var texts []string
	for _, w := range warnings {
		texts = append(texts, w.Text)
	}
	dirs := a.Dirs()
	for _, p := range programs {
		app, ok := apps[p.name]
		if !ok {
			continue
		}
		set, err := icons.Load(ctx, app.Icons)
		if err != nil {
			return nil, err
		}
		plan, err := set.Plan(app.ID, dirs)
		if err != nil {
			return nil, err
		}
		entry := desktop.Entry{
			ID: app.ID, Program: p.name, Package: p.info.Package, Exec: filepath.Join(bin, p.name),
			Name: app.Name, Comment: app.Comment, Categories: app.Categories, Keywords: app.Keywords,
			Terminal: app.Terminal, WMClass: app.WMClass, Icon: plan.Icon,
		}
		if err := a.desktop.Check(ctx, entry, plan, p.old.Files); err != nil {
			return nil, err
		}
		p.menu = &menuPlan{app: app, entry: entry, plan: plan}
	}
	return texts, nil
}

// place moves a built program into the programs folder, writes its menu entry, and puts it
// into the list (docs/SPEC.md §12.1 step 7). When the menu entry cannot be written, the program
// is listed with the files it had, which are still in place, and the error is returned.
func (a *App) place(ctx context.Context, bin, arg string, b build, p *built) (InstallResult, error) {
	target := filepath.Join(bin, p.name)
	if err := os.Rename(p.path, target); err != nil {
		return InstallResult{}, errors.NewErr(TagInstallMoveFailed, err).SetMetadata("program", p.name, "path", target)
	}
	now := a.now().UTC()
	rec := store.Program{
		Name: p.name, Package: p.info.Package, Module: p.info.Module, Version: p.info.Version, Query: b.query,
		Toolchain: p.info.GoVersion, Path: target, InstalledAt: now, UpdatedAt: now, NoDesktop: b.noDesktop, CheckedAt: now,
		Desktop: p.old.Desktop, Files: p.old.Files, Requires: p.requires,
	}
	if p.had {
		rec.InstalledAt = p.old.InstalledAt
	}
	res := InstallResult{Arg: arg, Name: p.name, Package: p.info.Package, After: p.info.Version, RequiredBy: b.requiredBy}
	if p.had {
		res.Before = p.old.Version
	}
	var menuErr error
	switch {
	case p.menu != nil:
		files, err := a.desktop.Install(ctx, p.menu.entry, p.menu.plan, p.old.Files)
		if err != nil {
			menuErr = err
			break
		}
		rec.Files = files
		rec.Desktop = &store.Desktop{ID: p.menu.app.ID, Name: p.menu.app.Name, Comment: p.menu.app.Comment,
			Terminal: p.menu.app.Terminal, Icon: p.menu.plan.Best}
		res.Menu = p.menu.app.Name
		res.Warnings = append(res.Warnings, p.menu.plan.Warnings...)
	case len(p.old.Files) > 0:
		// The program had a menu entry and has none now (--no-desktop, or the module dropped it).
		if err := a.desktop.Remove(ctx, p.name, p.old.Files); err != nil {
			menuErr = err
			break
		}
		rec.Files, rec.Desktop = nil, nil
	default:
		rec.Files, rec.Desktop = nil, nil
	}
	if err := a.store.Put(ctx, rec); err != nil {
		return res, err
	}
	if menuErr != nil {
		return res, menuErr
	}
	a.log.Info("installed", "program", p.name, "package", p.info.Package, "version", p.info.Version, "query", b.query,
		"before", res.Before, "menu", res.Menu)
	return res, nil
}
