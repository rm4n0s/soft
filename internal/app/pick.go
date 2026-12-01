package app

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of picking from a module.
const (
	TagInstallNothingToPick = "InstallNothingToPick"
	TagInstallPickNeeded    = "InstallPickNeeded"
	TagInstallNothingPicked = "InstallNothingPicked"
	TagInstallPickInvalid   = "InstallPickInvalid"
)

// maxChoices is the most programs of a module that the picker lists (docs/SPEC.md §12.1).
const maxChoices = 100

// Choice is a program of a module that can be picked.
type Choice struct {
	// Package is the program's package; Program its name.
	Package, Program string
	// App is the name of its [[app]] in soft.toml; empty for a command-line program.
	App string
	// ID and Comment are those of its [[app]].
	ID, Comment string
	// Terminal says that it runs in a terminal: its [[app]] says so, or it has none.
	Terminal bool
	// Icon is the icon of its [[app]] for a UI to draw: the SVG, else the largest PNG, checked as
	// an install checks it. Its Data is nil when it has none or none could be read.
	Icon Icon
	// Requires are the names of the other programs of the module that its [[app]] requires:
	// an install of this one installs those that are not installed, too (D56).
	Requires []string
}

// PickQuestion asks which programs of a module to install.
type PickQuestion struct {
	// Module and Version are the module and the version that will be installed.
	Module, Version string
	// Choices are its programs: the applications of its soft.toml first, then the others.
	Choices []Choice
}

// Pick answers a PickQuestion with the packages to install (a subset of the choices').
type Pick func(ctx context.Context, q PickQuestion) ([]string, error)

// picked is an argument after picking: what go install builds, and the query to remember.
type picked struct {
	arg, query string
}

// expand turns the arguments that name a module into the programs picked from it; the others
// stay as they are (docs/SPEC.md §6, §12.1).
func (a *App) expand(ctx context.Context, tool GoTool, args []pkgarg.Arg, pick Pick, progress Progress) ([]picked, error) {
	var out []picked
	for _, arg := range args {
		if arg.IsPattern() {
			out = append(out, picked{arg: arg.String(), query: arg.Query})
			continue
		}
		// A module is what the Go command knows at the path; anything else is a package, and go
		// install says what is wrong with it. The question prints nothing to the user.
		v, err := tool.Resolve(ctx, arg.Package, arg.Query, nil)
		if err != nil && pkgarg.IsRepository(arg.Package) {
			// A repository is always a module: installing it as a package would only hide why the
			// Go command cannot find it.
			return nil, err
		}
		if err != nil {
			a.log.Info("the argument is no module; it is installed as a package", "arg", arg.String(), "err", err)
			out = append(out, picked{arg: arg.String(), query: arg.Query})
			continue
		}
		packages, err := a.pickFrom(ctx, tool, arg.Package, v.Version, pick, progress)
		if err != nil {
			return nil, err
		}
		for _, p := range packages {
			out = append(out, picked{arg: p + "@" + v.Version, query: arg.Query})
		}
	}
	return out, nil
}

// pickFrom lists the programs of a module version and returns those to install: the only one,
// or those that pick chose.
func (a *App) pickFrom(ctx context.Context, tool GoTool, module, version string, pick Pick, progress Progress) ([]string, error) {
	subject := module + "@" + version
	progress.emit(Stage{Subject: subject, Stage: Reading})
	choices, err := a.choices(ctx, tool, module, version, progress.output(subject))
	if err != nil {
		return nil, err
	}
	switch len(choices) {
	case 0:
		return nil, errors.New(TagInstallNothingToPick, "the module has no program to install", "module", module, "version", version)
	case 1:
		return []string{choices[0].Package}, nil
	}
	if pick == nil {
		names := make([]string, 0, len(choices))
		for _, c := range choices {
			names = append(names, c.Program)
		}
		return nil, errors.New(TagInstallPickNeeded, "the module has several programs and nothing can ask which", "module", module, "choices", strings.Join(names, ", "))
	}
	packages, err := pick(ctx, PickQuestion{Module: module, Version: version, Choices: choices})
	if err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, errors.New(TagInstallNothingPicked, "no program was picked", "module", module)
	}
	for _, p := range packages {
		if !slices.ContainsFunc(choices, func(c Choice) bool { return c.Package == p }) {
			return nil, errors.New(TagInstallPickInvalid, "a program was picked that the module does not have", "module", module, "package", p)
		}
	}
	return packages, nil
}

// choices are the programs of a module version: the [[app]] entries of its soft.toml that run on
// linux, in their order, then its other main packages by path; maxChoices at most.
func (a *App) choices(ctx context.Context, tool GoTool, module, version string, out func(string)) ([]Choice, error) {
	dir, err := tool.Download(ctx, module, version, out)
	if err != nil {
		return nil, err
	}
	apps, _, _, err := manifest.Read(ctx, dir, module)
	if err != nil {
		return nil, err
	}
	var choices []Choice
	for _, app := range apps {
		if !app.RunsOn(manifest.Computer) {
			continue // a program for a phone (or another computer) only is listed with the other packages
		}
		choices = append(choices, Choice{Package: app.Package, Program: pkgarg.ProgramName(app.Package), App: app.Name,
			ID: app.ID, Comment: app.Comment, Terminal: app.Terminal, Icon: a.choiceIcon(ctx, app), Requires: RequiredPrograms(app.Requires)})
	}
	packages, err := tool.Packages(ctx, dir, out)
	if err != nil {
		return nil, err
	}
	var others []Choice
	for _, p := range packages {
		if p.Name != "main" || slices.ContainsFunc(choices, func(c Choice) bool { return c.Package == p.ImportPath }) {
			continue
		}
		others = append(others, Choice{Package: p.ImportPath, Program: pkgarg.ProgramName(p.ImportPath), Terminal: true})
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Package < others[j].Package })
	choices = append(choices, others...)
	if len(choices) > maxChoices {
		a.log.Warn("a module has more programs than the picker lists", "module", module, "programs", len(choices))
		choices = choices[:maxChoices]
	}
	return choices, nil
}

// choiceIcon reads the icons of an application of a module and returns the one a UI draws. An
// icon that cannot be read is no reason not to pick: the picker draws a placeholder, and the
// install says what is wrong with it.
func (a *App) choiceIcon(ctx context.Context, app manifest.App) Icon {
	if len(app.Icons) == 0 {
		return Icon{}
	}
	set, err := icons.Load(ctx, app.Icons)
	if err != nil {
		a.log.Warn("the icons of an application cannot be read for the picker", "app", app.ID, "err", err)
		return Icon{}
	}
	var best *icons.File
	for i, f := range set.Files {
		switch {
		case f.Kind == icons.SVG:
			return Icon{Data: f.Data, SVG: true}
		case best == nil || f.Width > best.Width:
			best = &set.Files[i]
		}
	}
	return Icon{Data: best.Data}
}

// PickHeader is the line above the choices: which module and version, and how many programs.
func PickHeader(q PickQuestion) string {
	return safeValue(q.Module) + " " + safeValue(q.Version) + " has " + plural(len(q.Choices), "program", "programs") + ":"
}

// PickWords says a choice in one line: an application's name, id and comment, and the programs
// it requires, or that the program is a command-line program.
func PickWords(c Choice) string {
	if c.App == "" {
		return safeValue(c.Program) + ": a command-line program"
	}
	line := sanitize.Display(c.App, 80) + " (" + safeValue(c.ID) + ")"
	if c.Comment != "" {
		line += ": " + sanitize.Display(c.Comment, 200)
	}
	if words := RequiresWords(c.Requires); words != "" {
		line += " [" + words + "]"
	}
	return line
}

// RequiredPrograms are the names of the programs of the given packages: what a program of the
// list requires (store.Program.Requires), as a UI shows it.
func RequiredPrograms(packages []string) []string {
	var names []string
	for _, pkg := range packages {
		names = append(names, pkgarg.ProgramName(pkg))
	}
	return names
}

// RequiresWords says which programs a program requires, by their names: "requires tube",
// "requires tube and helper"; empty when it requires none. An install of the program installs
// those that are not installed, too.
func RequiresWords(names []string) string {
	if len(names) == 0 {
		return ""
	}
	safe := make([]string, 0, len(names))
	for _, n := range names {
		safe = append(safe, safeValue(n))
	}
	if len(safe) == 1 {
		return "requires " + safe[0]
	}
	return "requires " + strings.Join(safe[:len(safe)-1], ", ") + " and " + safe[len(safe)-1]
}
