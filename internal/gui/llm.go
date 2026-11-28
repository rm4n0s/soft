package gui

import (
	"context"
	"slices"
	"strconv"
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

// keepReport keeps a new report, shows the details of its program and opens the report's window
// (docs/SPEC.md D44).
func (s *softState) keepReport(r app.Report) {
	s.SetState(func() {
		if s.reports == nil {
			s.reports = map[string][]app.Report{}
		}
		kept := slices.DeleteFunc(slices.Clone(s.reports[r.Program]), func(k app.Report) bool { return k.Kind == r.Kind })
		s.reports[r.Program] = append(kept, r)
		s.selected = r.Program
	})
	s.openReport(r)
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

// buildReports builds the buttons of a review and about and a card of each report kept of p, for
// its details (docs/SPEC.md §16.1, D44): the report itself is read in its window. A kind with a
// report is asked again from its card.
func (s *softState) buildReports(bc m.BuildContext, p listed) []m.Widget {
	t := m.ThemeOf(bc)
	kept := map[string]bool{}
	for _, r := range s.reports[p.Name] {
		kept[r.Kind] = true
	}
	buttons := []m.Widget{m.NewFilledButtonIcon(func() { s.open(bc, p.Name) }, m.NewText("Open"), m.FilledButtonIconOpts{Icon: m.NewIcon(m.Icons.OpenInNew())})}
	if !kept[store.ReportReview] {
		buttons = append(buttons, m.NewOutlinedButton(s.idle(func() { s.askModel(bc, p.Name, store.ReportReview) }), m.NewText("Review the code…")))
	}
	if !kept[store.ReportAbout] {
		buttons = append(buttons, m.NewOutlinedButton(s.idle(func() { s.askModel(bc, p.Name, store.ReportAbout) }), m.NewText("About…")))
	}
	rows := []m.Widget{m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 16, 0, 0), m.NewWrap(buttons, m.WrapOpts{Spacing: 8, RunSpacing: 8}))}
	if failure, ok := s.reportsFailure[p.Name]; ok {
		return append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 12, 0, 0),
			m.NewText(failure, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Error())})})))
	}
	for _, r := range s.reports[p.Name] {
		rows = append(rows, s.reportCard(bc, p, r))
	}
	return rows
}

// reportCard is the short card of a report in the details: the kind and, for a review, its
// verdict chip; the header; the summary cut to three lines; the counts of the findings by
// severity; "Open review" or "Open about", and asking again.
func (s *softState) reportCard(bc m.BuildContext, p listed, r app.Report) m.Widget {
	t := m.ThemeOf(bc)
	muted := func(style *m.TextStyle) *m.TextStyle {
		return style.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	}
	heading, open, again, summary := "Review", "Open review", "Review again…", ""
	head := []m.Widget{}
	if r.Kind == store.ReportAbout {
		heading, open, again = "About", "Open about", "Ask again…"
	}
	head = append(head, m.NewExpanded(m.NewText(heading, m.TextOpts{Style: t.TextTheme.TitleMedium})))
	var counts m.Widget
	switch {
	case r.Review != nil:
		head = append(head, verdictChip(bc, r.Review.Verdict))
		summary = app.ReportText(r.Review.Summary)
		counts = severityCounts(bc, r.Review.Findings)
	case r.About != nil:
		summary = app.ReportText(r.About.Summary)
	}
	children := []m.Widget{
		m.NewRow(head),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 4, 0, 0),
			m.NewText(app.ReportHeader(r, p.Version, app.WhenWords(r.CreatedAt, s.Widget().opts.Now())), m.TextOpts{Style: muted(t.TextTheme.BodySmall)})),
	}
	if summary != "" {
		children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 8, 0, 0),
			m.NewText(summary, m.TextOpts{Style: t.TextTheme.BodyMedium, MaxLines: m.Some(3), Overflow: m.TextOverflowEllipsis})))
	}
	if counts != nil {
		children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 10, 0, 0), counts))
	}
	children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 12, 0, 0), m.NewWrap([]m.Widget{
		m.NewFilledButtonTonalIcon(func() { s.openReport(r) }, m.NewText(open), m.FilledButtonIconOpts{Icon: m.NewIcon(m.Icons.OpenInNew())}),
		m.NewTextButton(s.idle(func() { s.askModel(bc, p.Name, r.Kind) }), m.NewText(again)),
	}, m.WrapOpts{Spacing: 8, RunSpacing: 8})))
	return m.NewCardOutlined(m.NewPadding(m.NewEdgeInsetsAll(14),
		m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
		m.CardOpts{Margin: m.NewEdgeInsetsFromLTRB(0, 16, 0, 0)})
}

// severityCounts are the counts of findings by severity as coloured badges, the most severe
// first; "No findings." for none.
func severityCounts(bc m.BuildContext, findings []app.Finding) m.Widget {
	t := m.ThemeOf(bc)
	if len(findings) == 0 {
		return m.NewText("No findings.", m.TextOpts{Style: t.TextTheme.BodyMedium})
	}
	n := map[string]int{}
	for _, f := range findings {
		n[app.ReportText(f.Severity)]++
	}
	var badges []m.Widget
	for _, sev := range app.Severities() {
		if n[sev] == 0 {
			continue
		}
		bg, fg := severityColors(t, sev)
		badges = append(badges, m.NewContainer(
			m.NewText(strconv.Itoa(n[sev])+" "+sev, m.TextOpts{Style: t.TextTheme.LabelMedium.CopyWith(m.TextStyleOpts{Color: m.Some(fg)})}),
			m.ContainerOpts{
				Padding:    m.NewEdgeInsetsSymmetric(2, 8),
				Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{Color: m.Some(bg), BorderRadius: m.NewBorderRadiusCircular(8)}),
			}))
	}
	return m.NewWrap(badges, m.WrapOpts{Spacing: 6, RunSpacing: 6})
}
