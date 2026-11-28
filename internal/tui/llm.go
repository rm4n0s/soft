package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/store"
)

// tagQuestionCancelled is the error of a question that the end of its operation's context
// cancelled before it was answered.
const tagQuestionCancelled = "TUIQuestionCancelled"

// maxKeyField is the most characters the key field takes; a key is far shorter.
const maxKeyField = 1000

// questionMsg is the question of a review or about of the operation id; the answer goes back on
// answer, which has room for it, so that the UI thread never waits.
type questionMsg struct {
	id     int
	q      app.Question
	answer chan bool
}

// confirmOn returns the Confirm of the operation op: it hands the question to the UI thread, in
// order with the operation's progress, and waits for the answer or the end of ctx.
func confirmOn(op *operation) app.Confirm {
	msgs, id := op.msgs, op.id
	return func(ctx context.Context, q app.Question) (bool, error) {
		answer := make(chan bool, 1)
		send := msgs
		for {
			select {
			case send <- questionMsg{id: id, q: q, answer: answer}:
				send = nil // asked: now only the answer or the end
			case yes := <-answer:
				return yes, nil
			case <-ctx.Done():
				return false, errors.NewErr(tagQuestionCancelled, ctx.Err())
			}
		}
	}
}

// receiveQuestion shows the question of the running operation and waits for its next message.
func (m *Model) receiveQuestion(msg questionMsg) tea.Cmd {
	op := m.op
	if op == nil || op.id != msg.id {
		msg.answer <- false
		return nil
	}
	m.question = &msg
	if m.mode != modeQuit {
		m.mode = modeAsk
	}
	return waitNext(op)
}

// answer answers the question: yes sends, no sends nothing.
func (m *Model) answer(yes bool) {
	m.question.answer <- yes
	if !yes && m.op != nil {
		m.op.declined = "Nothing was sent."
	}
	m.question = nil
	m.mode = modeList
	if !yes && m.back == modeDiscover {
		m.mode = modeDiscover
	}
}

// startAsk starts a review (kind store.ReportReview) or about of the program name; when it ends,
// its report is shown on its page.
func (m *Model) startAsk(name, kind string) tea.Cmd {
	title, run := "reviewing "+name, m.app.Review
	if kind == store.ReportAbout {
		title, run = "finding out about "+name, m.app.About
	}
	var report app.Report
	cmd := m.start(title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		r, err := run(ctx, name, ask.confirm, progress)
		if err != nil {
			return nil, err
		}
		report = r // read on the UI thread after the operation's end came through its channel
		return nil, nil
	})
	m.op.onDone = func() { m.showReport(report) }
	m.back = modeList
	return cmd
}

// showReport keeps a new report for the details page and shows it on its page.
func (m *Model) showReport(r app.Report) {
	kept := slices.DeleteFunc(slices.Clone(m.reports[r.Program]), func(k app.Report) bool { return k.Kind == r.Kind })
	if m.reports == nil {
		m.reports = map[string][]app.Report{}
	}
	m.reports[r.Program] = append(kept, r)
	m.report, m.reportOffset, m.mode = &r, 0, modeReport
}

// reportsMsg is the reports kept of a program, read by loadReports.
type reportsMsg struct {
	name    string
	reports []app.Report
	err     error
}

// loadReports returns the command that reads the reports kept of the program name.
func (m *Model) loadReports(name string) tea.Cmd {
	var reports []app.Report
	run := errors.Async(func() error {
		var err error
		reports, err = m.app.Reports(m.ctx, name)
		return err
	})
	return func() tea.Msg {
		err := run()
		return reportsMsg{name: name, reports: reports, err: err}
	}
}

// receiveReports takes the reports of a program, for its details page.
func (m *Model) receiveReports(msg reportsMsg) {
	if m.reports == nil {
		m.reports = map[string][]app.Report{}
	}
	if m.reportsFailure == nil {
		m.reportsFailure = map[string]string{}
	}
	if msg.err != nil {
		m.lastErr = msg.err
		m.reportsFailure[msg.name] = app.Message(msg.err)
		return
	}
	delete(m.reportsFailure, msg.name)
	m.reports[msg.name] = msg.reports
}

// installedVersion is the version of the program name installed now, "" when it is not.
func (m *Model) installedVersion(name string) string {
	for _, p := range m.programs {
		if p.Name == name {
			return p.Version
		}
	}
	return ""
}

// reportLines are the lines of a report: its header, then what it says.
func (m *Model) reportLines(r app.Report) []string {
	lines := []string{app.ReportHeader(r, m.installedVersion(r.Program), m.when(r.CreatedAt)), ""}
	switch {
	case r.Review != nil:
		lines = append(lines, app.ReviewLines(*r.Review)...)
		lines = append(lines, "", app.ReviewAdvice)
	case r.About != nil:
		lines = append(lines, app.AboutLines(*r.About)...)
	}
	return lines
}

// reportTitle is the title of a page of a report of kind.
func reportTitle(kind string) string {
	if kind == store.ReportAbout {
		return "About"
	}
	return "Review"
}

// reportPage is the page of the report just made.
func (m *Model) reportPage() page {
	r := *m.report
	return page{title: reportTitle(r.Kind), subtitle: sanitize.Display(r.Program, maxCell), lines: wrapLines(indent(m.reportLines(r), "  "), m.width)}
}

// copyReport puts the whole report on the clipboard as plain text (app.ReportCopyText), through
// the terminal (OSC 52), and says so (docs/SPEC.md §15, D44).
func (m *Model) copyReport() tea.Cmd {
	m.notice = []noticeLine{{text: "The report was copied to the clipboard."}}
	return tea.SetClipboard(app.ReportCopyText(*m.report, m.when(m.report.CreatedAt)))
}

// questionPage is the page of the question of a review or about.
func (m *Model) questionPage() page {
	q := m.question.q
	lines := append(indent(app.QuestionWords(q), "  "), "", "  Send it? y sends; n or Esc sends nothing.")
	return page{title: reportTitle(q.Kind), subtitle: sanitize.Display(q.Program, maxCell), lines: wrapLines(lines, m.width)}
}

// detailsReports are the lines of the reports kept of the program name, for its details page.
func (m *Model) detailsReports(name string) []string {
	if failure, ok := m.reportsFailure[name]; ok {
		var lines []string
		for _, l := range splitLines(failure) {
			lines = append(lines, "  "+l)
		}
		return append([]string{""}, lines...)
	}
	reports := m.reports[name]
	if len(reports) == 0 {
		return []string{"", "  No report kept: r reviews the code, a finds out about it."}
	}
	var lines []string
	for _, r := range reports {
		lines = append(lines, "")
		lines = append(lines, wrapLines(indent(m.reportLines(r), "  "), m.width)...)
	}
	return lines
}

// indent puts prefix in front of every line that is not empty.
func indent(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if l != "" {
			l = prefix + l
		}
		out[i] = l
	}
	return out
}

// wrapLines breaks the lines that are wider than width at spaces; a line goes on with its own
// indentation. A line wider than width has a word, since it is wider than its indentation. A word wider than width stays whole, and the page cuts it.
func wrapLines(lines []string, width int) []string {
	var out []string
	for _, l := range lines {
		lead := l[:len(l)-len(strings.TrimLeft(l, " "))]
		if lenCells(l) <= width {
			out = append(out, l) // kept as it is, with its spaces
			continue
		}
		words := strings.Fields(l)
		line := lead + words[0]
		for _, w := range words[1:] {
			if lenCells(line)+1+lenCells(w) > width {
				out = append(out, line)
				line = lead + w
				continue
			}
			line += " " + w
		}
		out = append(out, line)
	}
	return out
}
