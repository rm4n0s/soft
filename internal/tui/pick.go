package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// tagPickCancelled is the error of a picking question that the end of its operation's context
// cancelled before it was answered.
const tagPickCancelled = "TUIPickCancelled"

// nothingPicked is what the TUI says when the picker was left with nothing ticked.
const nothingPicked = "Nothing was picked, so nothing was installed."

// asks are the questions an operation's work can ask on the UI thread: whether to send (a review
// or about) and which programs of a module to install.
type asks struct {
	confirm app.Confirm
	pick    app.Pick
	// android asks before a build for a phone; ios before a build for an iOS device.
	android app.AndroidConfirm
	ios     app.IOSConfirm
}

// pickMsg is the picking question of the operation id; the packages picked go back on answer,
// which has room for them, so that the UI thread never waits.
type pickMsg struct {
	id     int
	q      app.PickQuestion
	answer chan []string
}

// picking is the picker page: its question, which choices are ticked, the selected one, and the
// first line drawn.
type picking struct {
	msg      pickMsg
	ticked   []bool
	selected int
	offset   int
}

// pickOn returns the Pick of the operation op: it hands the question to the UI thread, in order
// with the operation's progress, and waits for the answer or the end of ctx.
func pickOn(op *operation) app.Pick {
	msgs, id := op.msgs, op.id
	return func(ctx context.Context, q app.PickQuestion) ([]string, error) {
		answer := make(chan []string, 1)
		send := msgs
		for {
			select {
			case send <- pickMsg{id: id, q: q, answer: answer}:
				send = nil // asked: now only the answer or the end
			case packages := <-answer:
				return packages, nil
			case <-ctx.Done():
				return nil, errors.NewErr(tagPickCancelled, ctx.Err())
			}
		}
	}
}

// receivePick shows the picker of the running operation, nothing ticked, and waits for the
// operation's next message.
func (m *Model) receivePick(msg pickMsg) tea.Cmd {
	op := m.op
	if op == nil || op.id != msg.id {
		msg.answer <- nil
		return nil
	}
	m.picking = &picking{msg: msg, ticked: make([]bool, len(msg.q.Choices))}
	if m.mode != modeQuit {
		m.mode = modePick
	}
	return waitNext(op)
}

// pickKey handles a key on the picker page.
func (m *Model) pickKey(k string) tea.Cmd {
	p := m.picking
	last := len(p.ticked) - 1
	switch k {
	case "up", "k":
		p.selected = max(0, p.selected-1)
	case "down", "j":
		p.selected = min(last, p.selected+1)
	case "home":
		p.selected = 0
	case "end":
		p.selected = last
	case "pgup":
		p.selected = max(0, p.selected-m.pageRows())
	case "pgdown":
		p.selected = min(last, p.selected+m.pageRows())
	case "space", "x":
		if last >= 0 {
			p.ticked[p.selected] = !p.ticked[p.selected]
		}
	case "enter":
		var packages []string
		for i, c := range p.msg.q.Choices {
			if p.ticked[i] {
				packages = append(packages, c.Package)
			}
		}
		m.answerPick(packages)
	case "esc":
		m.answerPick(nil)
	case "q":
		return m.quit()
	}
	return nil
}

// answerPick answers the picker with the packages ticked; none installs nothing, and is said as
// what the user chose, not as a failure.
func (m *Model) answerPick(packages []string) {
	m.picking.msg.answer <- packages
	if len(packages) == 0 && m.op != nil {
		m.op.declined = nothingPicked
	}
	m.picking = nil
	m.mode = m.base
}

// pickPage draws the picker: the module, then a checkbox for each program, the selected one
// marked; the page scrolls to keep it drawn.
func (m *Model) pickPage() string {
	p := m.picking
	q := p.msg.q
	lines := []string{"  " + app.PickHeader(q), ""}
	const before = 2 // the lines above the choices
	for i, c := range q.Choices {
		box := "[ ] "
		if p.ticked[i] {
			box = "[x] "
		}
		text := "  " + box + app.PickWords(c)
		if i == p.selected {
			text = cut("> "+text[2:], m.width)
			text = m.styles.selected.Render(text + strings.Repeat(" ", max(0, m.width-lenCells(text))))
		}
		lines = append(lines, text)
	}
	rows := m.pageRows()
	line := before + p.selected
	if line < p.offset {
		p.offset = line
	}
	if line >= p.offset+rows {
		p.offset = line - rows + 1
	}
	if p.selected == 0 {
		p.offset = 0 // the header is drawn with the first choice
	}
	page := page{title: "Install", subtitle: sanitize.Display(q.Module+"@"+q.Version, maxCell), lines: lines}
	return m.drawPage(page, p.offset, [][2]string{{"↑↓", "move"}, {"space", "tick"}, {"enter", "install the ticked"}, {"esc", "install nothing"}})
}

// openedMsg says that a program was opened, or why not.
type openedMsg struct {
	opened app.Opened
	err    error
	// phone names the phone an app was started on; empty for a program of this computer.
	phone string
}

// open returns the command that opens the program name away from the UI thread. Opening is no
// operation: it starts the program and returns, so it may run beside one.
func (m *Model) open(name string) tea.Cmd {
	var opened app.Opened
	run := errors.Async(func() error {
		var err error
		opened, err = m.app.Open(m.ctx, name)
		return err
	})
	return func() tea.Msg {
		err := run()
		return openedMsg{opened: opened, err: err}
	}
}

// receiveOpened says that the program was opened, or why not.
func (m *Model) receiveOpened(msg openedMsg) {
	if msg.err != nil {
		m.fail(msg.err)
		return
	}
	if msg.phone != "" {
		m.notice = []noticeLine{{text: "Started " + sanitize.Display(msg.opened.Name, maxCell) + " on " + msg.phone + "."}}
		return
	}
	m.notice = []noticeLine{{text: app.OpenWords(msg.opened)}}
}
