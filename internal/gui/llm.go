package gui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// tagQuestionCancelled is the error of a question that the end of its operation's context
// cancelled before it was answered.
const tagQuestionCancelled = "GUIQuestionCancelled"

// confirmOn returns the Confirm of the operation op: it shows the question in a dialog on the UI
// thread and waits for the answer or the end of ctx.
func (s *softState) confirmOn(bc m.BuildContext, op *operation) app.Confirm {
	return func(ctx context.Context, q app.Question) (bool, error) {
		answer := make(chan bool, 1) // room for the answer: the UI thread never waits
		s.post(func() { s.askQuestion(bc, op, q, answer) })
		select {
		case yes := <-answer:
			return yes, nil
		case <-ctx.Done():
			return false, errors.NewErr(tagQuestionCancelled, ctx.Err())
		}
	}
}

// askQuestion shows the question of a review or about; Send answers yes, Cancel or a tap beside
// the dialog no.
func (s *softState) askQuestion(bc m.BuildContext, op *operation, q app.Question, answer chan<- bool) {
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget { return questionDialog(bc, q) })
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			yes, _ := v.(bool)
			s.post(func() {
				if !yes {
					op.declined = "Nothing was sent."
				}
				answer <- yes
			})
		case <-ctx.Done():
		}
	})
}

// questionDialog says what a review or about will send, and where, and asks.
func questionDialog(bc m.BuildContext, q app.Question) m.Widget {
	name := q.Program
	if name == "" {
		name = q.Module // a module that is not installed
	}
	title := "Review the code of " + safe(name) + "?"
	if q.Kind == store.ReportAbout {
		title = "Find out about " + safe(name) + "?"
	}
	lines := app.QuestionWords(q)
	texts := make([]m.Widget, 0, len(lines))
	for i, l := range lines {
		style := m.ThemeOf(bc).TextTheme.BodyMedium
		if i > 0 {
			l = strings.TrimSpace(l)
		}
		texts = append(texts, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 0, 0, 6), m.NewText(l, m.TextOpts{Style: style})))
	}
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title:   m.NewText(title),
		Content: m.NewSizedBox(m.NewColumn(texts, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin, CrossAxisAlignment: m.CrossAxisAlignmentStart}), m.SizedBoxOpts{Width: m.Some(480.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Cancel")),
			m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Send")),
		},
	})
}

// askModel starts a review (kind store.ReportReview) or about of the program name; its report
// is then kept and shown in the program's details.
func (s *softState) askModel(bc m.BuildContext, name, kind string) {
	a := s.Widget().app
	run, noun, title := a.Review, "A review", "Reviewing "+name
	if kind == store.ReportAbout {
		run, noun, title = a.About, "A question about a program", "Finding out about "+name
	}
	var report app.Report
	op := s.start(bc, noun, title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		r, err := run(ctx, name, ask.confirm, progress)
		if err != nil {
			return nil, err
		}
		report = r // read on the UI thread, after GoErr handed the end over
		return nil, nil
	})
	if op != nil {
		op.onDone = func() { s.keepReport(report) }
	}
}

// keepReport keeps a new report and shows the details of its program.
func (s *softState) keepReport(r app.Report) {
	s.SetState(func() {
		if s.reports == nil {
			s.reports = map[string][]app.Report{}
		}
		kept := slices.DeleteFunc(slices.Clone(s.reports[r.Program]), func(k app.Report) bool { return k.Kind == r.Kind })
		s.reports[r.Program] = append(kept, r)
		s.selected = r.Program
	})
}

// loadReports reads the reports kept of the program name on a goroutine, for its details.
func (s *softState) loadReports(name string) {
	w := s.Widget()
	var reports []app.Report
	s.GoErr(func(ctx context.Context) error {
		var err error
		reports, err = w.app.Reports(ctx, name)
		return err
	}, func(err error) {
		s.SetState(func() {
			if s.reports == nil {
				s.reports, s.reportsFailure = map[string][]app.Report{}, map[string]string{}
			}
			s.lastErr = err
			if err != nil {
				w.opts.Logger.Error("the reports cannot be read", "program", name, "err", err)
				s.reportsFailure[name] = app.Message(err)
				return
			}
			delete(s.reportsFailure, name)
			s.reports[name] = reports
		})
	})
}

// buildReports builds the buttons of a review and about and the reports kept of p, for its
// details.
func (s *softState) buildReports(bc m.BuildContext, p listed) []m.Widget {
	t := m.ThemeOf(bc)
	var review, about func()
	if s.op == nil {
		review = func() { s.askModel(bc, p.Name, store.ReportReview) }
		about = func() { s.askModel(bc, p.Name, store.ReportAbout) }
	}
	rows := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 16, 0, 0), m.NewWrap([]m.Widget{
			m.NewFilledButtonIcon(func() { s.open(bc, p.Name) }, m.NewText("Open"), m.FilledButtonIconOpts{Icon: m.NewIcon(m.Icons.OpenInNew())}),
			m.NewOutlinedButton(review, m.NewText("Review the code…")),
			m.NewOutlinedButton(about, m.NewText("About…")),
		}, m.WrapOpts{Spacing: 8, RunSpacing: 8})),
	}
	small := t.TextTheme.BodySmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	if failure, ok := s.reportsFailure[p.Name]; ok {
		return append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 12, 0, 0),
			m.NewText(failure, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Error())})})))
	}
	for _, r := range s.reports[p.Name] {
		heading := "Review"
		if r.Kind == store.ReportAbout {
			heading = "About"
		}
		rows = append(rows,
			m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 20, 0, 0), m.NewRow([]m.Widget{
				m.NewExpanded(m.NewText(heading, m.TextOpts{Style: t.TextTheme.TitleMedium})),
				m.NewTextButtonIcon(func() { s.openReport(r) }, m.NewText("Open in a window"), m.TextButtonIconOpts{Icon: m.NewIcon(m.Icons.OpenInNew())}),
			})),
			m.NewText(app.ReportHeader(r, p.Version, app.WhenWords(r.CreatedAt, s.Widget().opts.Now())), m.TextOpts{Style: small}))
		switch {
		case r.Review != nil:
			rows = append(rows, s.buildReview(bc, *r.Review)...)
		case r.About != nil:
			for _, l := range app.AboutLines(*r.About) {
				rows = append(rows, m.NewText(l, m.TextOpts{Style: t.TextTheme.BodyMedium}))
			}
		}
	}
	return rows
}

// buildReview builds a review: the verdict, the summary, and the findings by severity with
// their file and line.
func (s *softState) buildReview(bc m.BuildContext, r app.Review) []m.Widget {
	t := m.ThemeOf(bc)
	verdictColor := t.ColorScheme.Primary()
	switch r.Verdict {
	case app.VerdictConcerns:
		verdictColor = t.ColorScheme.Tertiary()
	case app.VerdictDangerous:
		verdictColor = t.ColorScheme.Error()
	}
	lines := app.ReviewLines(r) // the texts made safe, in the order shown
	rows := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 8, 0, 0), m.NewText(capitalized(app.VerdictWords(r.Verdict)),
			m.TextOpts{Style: t.TextTheme.TitleSmall.CopyWith(m.TextStyleOpts{Color: m.Some(verdictColor)})})),
		m.NewText(lines[1], m.TextOpts{Style: t.TextTheme.BodyMedium}),
	}
	if len(r.Findings) == 0 {
		rows = append(rows, m.NewText("No findings.", m.TextOpts{Style: t.TextTheme.BodyMedium}))
	}
	for _, f := range r.Findings {
		f := safeFinding(f)
		head := strings.ToUpper(f.Severity) + "  " + f.Title
		rows = append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 10, 0, 0), m.NewText(head, m.TextOpts{Style: t.TextTheme.LabelLarge})))
		if f.File != "" {
			where := f.File
			if f.Line > 0 {
				where += fmt.Sprintf(":%d", f.Line)
			}
			rows = append(rows, m.NewText(where, m.TextOpts{Style: t.TextTheme.BodySmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}))
		}
		if f.What != "" {
			rows = append(rows, m.NewText(f.What, m.TextOpts{Style: t.TextTheme.BodyMedium}))
		}
		if f.Fix != "" {
			rows = append(rows, m.NewText("What to do: "+f.Fix, m.TextOpts{Style: t.TextTheme.BodyMedium}))
		}
	}
	return append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 10, 0, 0),
		m.NewText(app.ReviewAdvice, m.TextOpts{Style: t.TextTheme.BodySmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})})))
}

// safeFinding returns a finding whose texts are safe to show.
func safeFinding(f app.Finding) app.Finding {
	t := app.ReportText
	return app.Finding{Severity: t(f.Severity), Title: t(f.Title), File: t(f.File), Line: f.Line, What: t(f.What), Fix: t(f.Fix)}
}
