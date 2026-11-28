package app

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the errors of check, update and remove.
const (
	TagProgramNotInstalled = "ProgramNotInstalled"
)

// defaultCheckTimeout bounds each question of a check (docs/SPEC.md §12.2).
const defaultCheckTimeout = 60 * time.Second

// checkConcurrency is how many questions a check asks at once (docs/SPEC.md §4.3).
const checkConcurrency = 4

// State is what a check found for a program.
type State string

// The states of a program (docs/SPEC.md §12.2).
const (
	UpToDate    State = "upToDate"
	Outdated    State = "outdated"
	Pinned      State = "pinned"
	Missing     State = "missing"
	CheckFailed State = "failed"
	// Expiring and Expired are the states of an app on an iOS device whose provisioning profile
	// ends within two days, or has ended (docs/SPEC.md §23.3).
	Expiring State = "expiring"
	Expired  State = "expired"
)

// CheckResult is what a check found for one program.
type CheckResult struct {
	// Name is the program's name.
	Name string
	// Installed is the version installed.
	Installed string
	// Available is the version the program's query means now; for a pinned program, the
	// version installed.
	Available string
	// State is what was found.
	State State
	// Err is why the question failed, when State is CheckFailed.
	Err error
}

// selectPrograms returns the programs of the list with the given names, or every program when
// no name is given. A name that is not in the list fails before anything is done.
func (a *App) selectPrograms(ctx context.Context, names []string) ([]store.Program, error) {
	if len(names) == 0 {
		return a.store.Programs(ctx)
	}
	out := make([]store.Program, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		p, ok, err := a.store.Get(ctx, name)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New(TagProgramNotInstalled, "no program of that name is installed", "program", name)
		}
		out = append(out, p)
	}
	return out, nil
}

// Check looks for updates of the programs with the given names, or of every program
// (docs/SPEC.md §12.2). It takes no lock and changes no program; it records what it found.
func (a *App) Check(ctx context.Context, names []string, progress Progress) ([]CheckResult, error) {
	programs, err := a.selectPrograms(ctx, names)
	if err != nil {
		return nil, err
	}
	return a.check(ctx, programs, progress)
}

// question is one question for the Go command: what a query of a module means now.
type question struct {
	module, query string
	// subject names the question in progress events: the first program that asks it.
	subject string
	answer  gotool.Version
	err     error
}

// check is Check over programs already chosen.
func (a *App) check(ctx context.Context, programs []store.Program, progress Progress) ([]CheckResult, error) {
	results := make([]CheckResult, len(programs))
	asks := map[string]*question{}
	var order []*question
	for i, p := range programs {
		results[i] = CheckResult{Name: p.Name, Installed: p.Version}
		if pkgarg.IsPinned(p.Query) {
			continue
		}
		key := p.Module + "@" + p.Query
		if asks[key] == nil {
			asks[key] = &question{module: p.Module, query: p.Query, subject: p.Name}
			order = append(order, asks[key])
		}
	}
	if len(order) > 0 {
		tool, err := a.goTool(ctx)
		if err != nil {
			return nil, err
		}
		a.ask(ctx, tool, order, progress)
	}
	now := a.now().UTC()
	var errs []error
	for i, p := range programs {
		r := &results[i]
		_, statErr := os.Stat(p.Path)
		missing := os.IsNotExist(statErr)
		if pkgarg.IsPinned(p.Query) {
			r.Available, r.State = p.Version, Pinned
			if missing {
				r.State = Missing
			}
			continue
		}
		q := asks[p.Module+"@"+p.Query]
		if q.err != nil {
			r.State, r.Err = CheckFailed, q.err
			errs = append(errs, q.err)
			continue
		}
		r.Available = q.answer.Version
		switch {
		case missing:
			r.State = Missing
		case r.Available == p.Version:
			r.State = UpToDate
		default:
			r.State = Outdated
		}
		found := ""
		if r.Available != p.Version {
			found = r.Available
		}
		if err := a.store.SetChecked(ctx, p.Name, found, now); err != nil {
			r.State, r.Err = CheckFailed, err
			errs = append(errs, err)
		}
	}
	for _, r := range results {
		a.log.Info("checked", "program", r.Name, "installed", r.Installed, "available", r.Available, "state", string(r.State))
	}
	return results, joinErrors(errs)
}

// ask puts the questions to the Go command, at most checkConcurrency at once, each bounded by
// the check's timeout. Each question is handed to its goroutine through errors.Async, so that the
// route of its error starts at the check.
func (a *App) ask(ctx context.Context, tool GoTool, questions []*question, progress Progress) {
	var mu sync.Mutex // progress is called from the goroutines; one at a time
	report := func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		progress.emit(e)
	}
	slots := make(chan struct{}, checkConcurrency)
	var wg sync.WaitGroup
	for _, q := range questions {
		run := errors.Async(func() error {
			qctx, cancel := context.WithTimeout(ctx, a.timeout)
			defer cancel()
			v, err := tool.Resolve(qctx, q.module, q.query, func(line string) { report(Output{Subject: q.subject, Line: line}) })
			q.answer = v
			return err
		})
		slots <- struct{}{}
		wg.Add(1)
		report(Stage{Subject: q.subject, Stage: Resolving})
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			q.err = run()
			if q.err != nil {
				report(Stage{Subject: q.subject, Stage: Failed})
				a.log.Warn("a check failed", "module", q.module, "query", q.query, "err", q.err)
				return
			}
			report(Stage{Subject: q.subject, Stage: Done})
		}()
	}
	wg.Wait()
}

// listedApp is an app of a device's list as a check asks about it.
type listedApp struct {
	// name, module, query and version are the app's.
	name, module, query, version string
	// missing says that the device was asked and the app is no longer on it.
	missing bool
}

// checkListed asks the Go command about apps of a device's list as Check does (docs/SPEC.md
// §12.2): one question for each module and query, none for a pinned app. Each result is Missing,
// Pinned, UpToDate, Outdated or CheckFailed with its error; the error returned is the Go
// command's when it cannot be found.
func (a *App) checkListed(ctx context.Context, apps []listedApp, progress Progress) ([]CheckResult, error) {
	results := make([]CheckResult, len(apps))
	asks := map[string]*question{}
	var order []*question
	for i, app := range apps {
		results[i] = CheckResult{Name: app.name, Installed: app.version}
		if pkgarg.IsPinned(app.query) {
			continue
		}
		key := app.module + "@" + app.query
		if asks[key] == nil {
			asks[key] = &question{module: app.module, query: app.query, subject: app.name}
			order = append(order, asks[key])
		}
	}
	if len(order) > 0 {
		tool, err := a.goTool(ctx)
		if err != nil {
			return nil, err
		}
		a.ask(ctx, tool, order, progress)
	}
	for i, app := range apps {
		r := &results[i]
		if pkgarg.IsPinned(app.query) {
			r.Available, r.State = app.version, Pinned
			if app.missing {
				r.State = Missing
			}
			continue
		}
		q := asks[app.module+"@"+app.query]
		if q.err != nil {
			r.State, r.Err = CheckFailed, q.err
			continue
		}
		r.Available = q.answer.Version
		switch {
		case app.missing:
			r.State = Missing
		case r.Available == app.version:
			r.State = UpToDate
		default:
			r.State = Outdated
		}
	}
	return results, nil
}
