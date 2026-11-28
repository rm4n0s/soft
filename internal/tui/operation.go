package tui

import (
	"context"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// maxOutput is the most lines of the Go command's output an operation keeps; older ones go.
const maxOutput = 2000

// operation is an install, a check, an update or a remove that the TUI started.
type operation struct {
	id int
	// title says what runs: "installing viewer@latest".
	title  string
	cancel context.CancelFunc
	// msgs carries the operation's progress to the UI thread, then its end, in order.
	msgs chan tea.Msg
	// stage is the last stage reported.
	stage app.Stage
	// output is what the Go command printed, then the results or the failure.
	output []string
	// ended says that the operation has ended.
	ended bool
	// declined is what the TUI says when a question was answered no (a review or about not sent,
	// nothing picked), in place of the error that answer ends with; onDone, when set, runs on the
	// UI thread when the operation ended without an error.
	declined string
	onDone   func()
}

// addOutput keeps a line of output, dropping the oldest beyond maxOutput.
func (op *operation) addOutput(lines ...string) {
	op.output = append(op.output, lines...)
	if over := len(op.output) - maxOutput; over > 0 {
		op.output = append(op.output[:0], op.output[over:]...)
	}
}

// eventMsg is a progress event of the operation id.
type eventMsg struct {
	id    int
	event app.Event
}

// doneMsg says that the operation id ended, with the sentences of its results and its error.
type doneMsg struct {
	id    int
	lines []string
	err   error
}

// work is what an operation does: it reports progress, asks a review's or about's question or
// which programs of a module to install with ask, and returns the sentences of its results.
type work func(ctx context.Context, progress app.Progress, ask asks) ([]string, error)

// start runs w away from the UI thread, handed over through errors.Async, as the only
// operation. Its progress comes back as eventMsg and then its end as doneMsg, on one channel,
// so that the end never overtakes progress.
func (m *Model) start(title string, w work) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.nextID++
	op := &operation{id: m.nextID, title: title, cancel: cancel, msgs: make(chan tea.Msg, 64)}
	m.op, m.last, m.notice = op, op, nil
	progress := func(e app.Event) {
		select {
		case op.msgs <- eventMsg{id: op.id, event: e}:
		case <-ctx.Done():
		}
	}
	ask := asks{confirm: confirmOn(op), pick: pickOn(op), android: androidConfirmOn(op), ios: iosConfirmOn(op)}
	var lines []string
	run := errors.Async(func() error {
		var err error
		lines, err = w(ctx, progress, ask)
		return err
	})
	return tea.Batch(waitNext(op), func() tea.Msg {
		err := run()
		// The operation has returned: nothing reports progress any more. The UI thread reads
		// the channel until the end.
		op.msgs <- doneMsg{id: op.id, lines: lines, err: err}
		return nil
	})
}

// waitNext returns the command that waits for the next message of op.
func waitNext(op *operation) tea.Cmd {
	return func() tea.Msg {
		return <-op.msgs
	}
}

// receiveEvent takes an event of the running operation and waits for the next.
func (m *Model) receiveEvent(msg eventMsg) tea.Cmd {
	op := m.last
	if op == nil || op.id != msg.id {
		return nil
	}
	switch e := msg.event.(type) {
	case app.Stage:
		op.stage = e
	case app.Output:
		op.addOutput(e.Line)
	}
	return waitNext(op)
}

// receiveDone ends the running operation: its results or its failure stay on screen until the
// next key, and the list is read again, since the operation may have changed it.
func (m *Model) receiveDone(msg doneMsg) tea.Cmd {
	op := m.op
	if op == nil || op.id != msg.id {
		return nil
	}
	op.cancel()
	op.ended = true
	m.op = nil
	if m.quitting {
		return tea.Quit
	}
	if m.mode == modeQuit {
		m.mode = m.base // nothing runs any more: there is nothing to ask
	}
	if m.mode == modeAsk || m.mode == modePick || m.mode == modePhoneAsk {
		m.mode = m.base
	}
	m.question, m.picking, m.phoneQuestion = nil, nil, nil // a question that waits went with its operation
	for _, l := range msg.lines {
		m.notice = append(m.notice, noticeLine{text: l})
	}
	op.addOutput(msg.lines...)
	switch {
	case op.declined != "":
		m.notice = append(m.notice, noticeLine{text: op.declined})
		op.addOutput(op.declined)
	case msg.err == nil && op.onDone != nil:
		op.onDone()
	case msg.err != nil:
		m.fail(msg.err)
		m.failedOutput = slices.Clone(op.output)
		op.addOutput(splitLines(app.Message(msg.err))...)
	}
	if m.base == modePhones {
		return tea.Batch(m.loadPrograms(), m.loadPhoneApps())
	}
	return m.loadPrograms()
}

// startInstall installs the packages of args.
func (m *Model) startInstall(args []string) tea.Cmd {
	return m.start("installing "+strings.Join(args, " "), func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := m.app.Install(ctx, args, app.InstallOptions{Pick: ask.pick}, progress)
		var lines []string
		for _, r := range results {
			lines = append(lines, app.InstallWords(r))
			for _, w := range r.Warnings {
				lines = append(lines, app.WarningWords(w))
			}
		}
		return lines, err
	})
}

// startCheck looks for updates of every program.
func (m *Model) startCheck() tea.Cmd {
	return m.start("looking for updates", func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := m.app.Check(ctx, nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{app.CheckWords(results)}, err
	})
}

// startUpdateSoft updates Soft's own programs (docs/SPEC.md §12.8); the list shows the update.
func (m *Model) startUpdateSoft() tea.Cmd {
	m.mode = modeList
	return m.start("updating Soft", func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := m.app.UpdateSoft(ctx, progress)
		var lines []string
		for _, r := range results {
			lines = append(lines, app.UpdateWords(r))
			for _, w := range r.Warnings {
				lines = append(lines, app.WarningWords(w))
			}
		}
		if words := app.SoftUpdatedWords(results); words != "" {
			lines = append(lines, words)
		}
		return lines, err
	})
}

// startUpdate updates the programs named, or every program for none.
func (m *Model) startUpdate(names []string) tea.Cmd {
	title := "updating every program"
	if len(names) > 0 {
		title = "updating " + strings.Join(names, " ")
	}
	return m.start(title, func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := m.app.Update(ctx, names, progress)
		var lines []string
		for _, r := range results {
			lines = append(lines, app.UpdateWords(r))
			for _, w := range r.Warnings {
				lines = append(lines, app.WarningWords(w))
			}
		}
		if len(results) == 0 && err == nil {
			lines = append(lines, app.NoProgramsWords)
		}
		return lines, err
	})
}

// startRemove removes the program name.
func (m *Model) startRemove(name string) tea.Cmd {
	return m.start("removing "+name, func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		removed, err := m.app.Remove(ctx, []string{name}, progress)
		var lines []string
		for _, n := range removed {
			lines = append(lines, app.RemoveWords(n))
		}
		return lines, err
	})
}

// showOutput opens the page of the last operation's output, following its end.
func (m *Model) showOutput() {
	if m.last == nil {
		m.notice = []noticeLine{{text: "Nothing has run yet: l shows the output of the last install, check, update or remove."}}
		return
	}
	m.mode, m.outputOffset = modeOutput, -1
}

// splitLines splits a text into its lines.
func splitLines(text string) []string {
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

// fields splits what was typed into the install field into arguments.
func fields(text string) []string {
	return strings.Fields(text)
}

// isPrintable says whether r may be typed into the field: what sanitize.Display keeps and a
// space, but no other space character.
func isPrintable(r rune) bool {
	return r == ' ' || (!unicode.IsSpace(r) && !sanitize.HasUnsafe(string(r)))
}
