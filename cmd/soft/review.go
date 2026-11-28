package main

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// tagNotConfirmed is the error of a review or about that cannot ask: no terminal and no --yes.
const tagNotConfirmed = "ClaudeNotConfirmed"

// confirm is the question of a review or about: --yes answers it; on a terminal the person does;
// otherwise nothing is sent.
func (c *cli) confirm(yes bool) app.Confirm {
	return func(_ context.Context, q app.Question) (bool, error) {
		if yes {
			return true, nil
		}
		if !c.in.Terminal() {
			name := q.Program
			if name == "" {
				name = q.Module
			}
			return false, errors.New(tagNotConfirmed, "soft cannot ask without a terminal; give --yes to send", "program", name)
		}
		for _, line := range app.QuestionWords(q) {
			c.warnf("%s\n", line)
		}
		if c.err != nil {
			return false, c.err
		}
		answer, err := c.in.Line(c.stderr, "Send it? [y/N] ", false)
		if err != nil {
			return false, err
		}
		answer = strings.ToLower(answer)
		return answer == "y" || answer == "yes", nil
	}
}

// progressOfModel prints the stages of a review or about to standard error, unless --quiet.
func (c *cli) progressOfModel(e app.Event) {
	if s, ok := e.(app.Stage); ok && !c.quiet && s.Stage != app.Done {
		c.warnf("%s\n", app.StageWords(s.Stage)+"…")
	}
}

// ask runs soft review or soft about of an installed program, or of a module (an argument with
// a slash, and maybe a version): with --last it prints the kept report and sends nothing.
func (c *cli) ask(ctx context.Context, a application, kind string, cf commandFlags, name string) error {
	module, version, isModule := "", "", strings.Contains(name, "/")
	if isModule {
		module, version, _ = strings.Cut(name, "@")
	}
	var report app.Report
	if cf.last {
		var reports []app.Report
		var err error
		if isModule {
			reports, err = a.ModuleReports(ctx, module)
		} else {
			reports, err = a.Reports(ctx, name)
		}
		if err != nil {
			return err
		}
		found := false
		for _, r := range reports {
			if r.Kind == kind {
				report, found = r, true
			}
		}
		if !found {
			command := "review"
			if kind == store.ReportAbout {
				command = "about"
			}
			c.printf("Nothing of that kind is kept for %s. Ask with: soft %s %s\n", safe(name), command, safe(name))
			return nil
		}
	} else {
		var err error
		switch {
		case isModule && kind == store.ReportReview:
			report, err = a.ReviewModule(ctx, module, version, c.confirm(cf.yes), c.progressOfModel)
		case isModule:
			report, err = a.AboutModule(ctx, module, version, c.confirm(cf.yes), c.progressOfModel)
		case kind == store.ReportReview:
			report, err = a.Review(ctx, name, c.confirm(cf.yes), c.progressOfModel)
		default:
			report, err = a.About(ctx, name, c.confirm(cf.yes), c.progressOfModel)
		}
		if err != nil {
			return err
		}
	}
	installed := ""
	if programs, err := a.Programs(ctx); err == nil {
		for _, p := range programs {
			if p.Name == name {
				installed = p.Version
			}
		}
	}
	c.printf("%s\n\n", app.ReportHeader(report, installed, timeText(report.CreatedAt)))
	var lines []string
	if report.Review != nil {
		lines = append(app.ReviewLines(*report.Review), "", app.ReviewAdvice)
	} else if report.About != nil {
		lines = app.AboutLines(*report.About)
	}
	for _, l := range lines {
		c.printf("%s\n", l)
	}
	return nil
}
