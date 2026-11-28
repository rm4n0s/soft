package apptest

import (
	"context"
	"slices"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/source"
	"github.com/rm4n0s/soft/internal/core/store"
)

// TagDeclined is the Tag of the error of the fake's review or about that the question was
// answered no to; the real application's Tags are app.TagReviewDeclined and app.TagAboutDeclined.
const TagDeclined = "FakeDeclined"

// Question returns the fixed question of a review (kind store.ReportReview) or about of the
// program name.
func Question(name, kind string) app.Question {
	return app.Question{
		Program: name, Kind: kind, Version: "v1.0.0", Model: settings.ModelOpus,
		Files: 12, Bytes: 48_128, Tokens: 13_775,
		LeftOut:   []source.LeftOut{{Path: "logo.png", Why: source.WhyBinary}, {Path: "vendor/", Why: source.WhyFolder}},
		WebSearch: kind == store.ReportAbout,
	}
}

// Review returns a fixed review of the program name, with a finding of each kind of text.
func Review(name string) app.Report {
	return app.Report{
		Program: name, Kind: store.ReportReview, Version: "v1.0.0", Model: settings.ModelOpus, CreatedAt: Now,
		Review: &app.Review{
			Verdict: app.VerdictConcerns,
			Summary: "It reads your configuration and sends a crash report home.",
			Findings: []app.Finding{
				{Severity: "medium", Title: "Sends crash reports", File: "report.go", Line: 41, What: "On a crash it posts the stack to crash.example.com.", Fix: "Turn it off with --no-reports."},
				{Severity: "info", Title: "Reads its configuration", What: "From ~/.config/" + name + "."},
			},
		},
		Sent: app.Sent{Files: 12, Bytes: 48_128, InputTokens: 13_502, OutputTokens: 1_204},
	}
}

// About returns a fixed about of the program name.
func About(name string) app.Report {
	return app.Report{
		Program: name, Kind: store.ReportAbout, Version: "v1.0.0", Model: settings.ModelOpus, CreatedAt: Now,
		About: &app.About{
			Summary: "A small program that does one thing well.", License: "MIT", Platforms: "Linux", Needs: "a display",
			Developer: app.Developer{Name: "Someone", Kind: app.DeveloperPerson, Profile: "https://example.com/someone", Activity: "active", OtherProjects: []string{"tools"}},
			Sources:   []string{"https://example.com/someone/" + name},
		},
		Sent: app.Sent{Files: 12, Bytes: 48_128, InputTokens: 13_502, OutputTokens: 802},
	}
}

// askModel is the fake's review and about of the program name, or of a module when name is "":
// it reports reading, asks the fixed question, reports sending and waiting, waits for a Hold, and
// keeps and returns the fixed report.
func (f *Fake) askModel(ctx context.Context, name, module, kind string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	subject := name
	if name == "" {
		subject = module
	}
	emit(progress, app.Stage{Subject: subject, Stage: app.Reading})
	q := Question(name, kind)
	q.Module = module
	yes, err := confirm(ctx, q)
	if err != nil {
		return app.Report{}, err
	}
	if !yes {
		return app.Report{}, errors.New(TagDeclined, "the question was answered no", "program", subject)
	}
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	emit(progress, app.Stage{Subject: name, Stage: app.Sending})
	emit(progress, app.Stage{Subject: name, Stage: app.Waiting})
	if err := wait(ctx, hold); err != nil {
		return app.Report{}, err
	}
	r := Review(subject)
	if kind == store.ReportAbout {
		r = About(subject)
	}
	r.Program, r.Module = name, module
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = slices.DeleteFunc(f.reports, func(k app.Report) bool { return k.Program == name && k.Module == module && k.Kind == kind })
	f.reports = append(f.reports, r)
	emit(progress, app.Stage{Subject: subject, Stage: app.Done})
	return r, nil
}

// Review reviews the program name: the fixed review, after the question.
func (f *Fake) Review(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	f.record("Review", []string{name})
	if f.OnReview != nil {
		return f.OnReview(ctx, name, confirm, progress)
	}
	return f.askModel(ctx, name, "", store.ReportReview, confirm, progress)
}

// About finds out about the program name: the fixed about, after the question.
func (f *Fake) About(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	f.record("About", []string{name})
	if f.OnAbout != nil {
		return f.OnAbout(ctx, name, confirm, progress)
	}
	return f.askModel(ctx, name, "", store.ReportAbout, confirm, progress)
}

// Reports returns the reports kept of the program name: those SetReports gave and those its
// review and about made.
func (f *Fake) Reports(ctx context.Context, name string) ([]app.Report, error) {
	f.record("Reports", []string{name})
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []app.Report
	for _, r := range f.reports {
		if r.Program == name && name != "" {
			out = append(out, r)
		}
	}
	return out, nil
}

// SetReports replaces the kept reports.
func (f *Fake) SetReports(reports []app.Report) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = slices.Clone(reports)
}

// KeyStatus says whether a key was stored. The key is never recorded among the calls.
func (f *Fake) KeyStatus(ctx context.Context) (bool, error) {
	f.record("KeyStatus", nil)
	if f.OnKeyStatus != nil {
		return f.OnKeyStatus(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.key != "", nil
}

// SetKey stores a key, which the test reads back with Key.
func (f *Fake) SetKey(ctx context.Context, key string) error {
	f.record("SetKey", nil)
	if f.OnSetKey != nil {
		return f.OnSetKey(ctx, key)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.key = key
	return nil
}

// RemoveKey removes the key; it says whether one was stored.
func (f *Fake) RemoveKey(ctx context.Context) (bool, error) {
	f.record("RemoveKey", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	had := f.key != ""
	f.key = ""
	return had, nil
}

// Key returns the key SetKey stored.
func (f *Fake) Key() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.key
}
