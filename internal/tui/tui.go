// Package tui is Soft's terminal UI (docs/SPEC.md §15), on Bubble Tea and Lip Gloss. Its model
// is touched only by Bubble Tea's Update; work that reads files or runs the Go command is a
// tea.Cmd, handed over through errors.Async, whose result comes back as a message.
package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// The smallest terminal the TUI draws in; a smaller one shows "Terminal too small".
const (
	MinWidth  = 60
	MinHeight = 16
)

// Application is what the TUI uses of the application; tests give a fake (internal/app/apptest).
type Application interface {
	Programs(ctx context.Context) ([]app.Program, error)
	Install(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error)
	Check(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error)
	Update(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error)
	Remove(ctx context.Context, names []string, progress app.Progress) ([]string, error)
}

// Options are what a Model is made with.
type Options struct {
	// Context is the context of the work the TUI starts; nil is context.Background.
	Context context.Context
	// NoColor draws without colors (NO_COLOR); bold and reverse stay.
	NoColor bool
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// mode is what the keys act on.
type mode int

const (
	// modeList: the list.
	modeList mode = iota
	// modeInstall: the field that asks what to install.
	modeInstall
	// modeRemove: the question whether to remove the selected program.
	modeRemove
	// modeQuit: the question whether to quit while an operation runs.
	modeQuit
	// modeOutput: the whole output of the last operation.
	modeOutput
)

// Model is the TUI's state, a tea.Model.
type Model struct {
	ctx    context.Context
	app    Application
	now    func() time.Time
	styles styles

	width, height int
	mode          mode

	// loaded says that the list was read at least once.
	loaded   bool
	programs []app.Program
	// selected is the index of the selected program; offset the first one drawn.
	selected, offset int

	// field is the text of the install field.
	field []rune
	// removing is the name of the program the remove question is about.
	removing string

	// op is the running operation, nil when none runs; last is the last one started.
	op, last *operation
	// nextID numbers the operations.
	nextID int
	// quitting says that the user quit while an operation ran: the TUI ends when it has.
	quitting bool
	// notice is what the lower part says until the next key: results, a failure, a refusal.
	notice []noticeLine
	// lastErr is the error of the last failure, for the tests of its route.
	lastErr error
	// outputOffset is the first line the output page draws; -1 follows the end.
	outputOffset int
}

// noticeLine is a line of the notice.
type noticeLine struct {
	text    string
	failure bool
}

// New returns the model of the TUI over an application.
func New(application Application, opts Options) *Model {
	m := &Model{ctx: opts.Context, app: application, now: opts.Now, styles: newStyles(opts.NoColor), outputOffset: -1}
	if m.ctx == nil {
		m.ctx = context.Background()
	}
	if m.now == nil {
		m.now = time.Now
	}
	return m
}

// programsMsg is the list, read by loadPrograms.
type programsMsg struct {
	programs []app.Program
	err      error
}

// Init reads the list.
func (m *Model) Init() tea.Cmd {
	return m.loadPrograms()
}

// loadPrograms returns the command that reads the list away from the UI thread.
func (m *Model) loadPrograms() tea.Cmd {
	var programs []app.Program
	run := errors.Async(func() error {
		var err error
		programs, err = m.app.Programs(m.ctx)
		return err
	})
	return func() tea.Msg {
		err := run()
		return programsMsg{programs: programs, err: err}
	}
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepSelectionVisible()
	case programsMsg:
		m.receivePrograms(msg)
	case eventMsg:
		return m, m.receiveEvent(msg)
	case doneMsg:
		return m, m.receiveDone(msg)
	case tea.PasteMsg:
		if m.mode == modeInstall {
			m.typeText(msg.Content)
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

// receivePrograms takes a new list, keeping the selected program selected.
func (m *Model) receivePrograms(msg programsMsg) {
	if msg.err != nil {
		m.fail(msg.err)
		return
	}
	selected := ""
	if m.selected < len(m.programs) {
		selected = m.programs[m.selected].Name
	}
	m.loaded = true
	m.programs = msg.programs
	m.selected = 0
	for i, p := range m.programs {
		if p.Name == selected {
			m.selected = i
		}
	}
	m.keepSelectionVisible()
}

// fail shows the sentence of err until the next key; a line already shown is not shown twice.
func (m *Model) fail(err error) {
	m.lastErr = err
	for _, l := range failureLines(err) {
		if !slices.Contains(m.notice, l) {
			m.notice = append(m.notice, l)
		}
	}
}

// failureLines are the lines of the sentence of err.
func failureLines(err error) []noticeLine {
	var lines []noticeLine
	for _, l := range splitLines(app.Message(err)) {
		lines = append(lines, noticeLine{text: l, failure: true})
	}
	return lines
}

// key handles a key press.
func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if k == "ctrl+c" && m.mode != modeQuit {
		return m.quit()
	}
	switch m.mode {
	case modeInstall:
		return m.installKey(msg)
	case modeRemove:
		m.mode = modeList
		if k == "y" {
			return m.startRemove(m.removing)
		}
		return nil
	case modeQuit:
		m.mode = modeList
		if k == "y" || k == "ctrl+c" {
			return m.cancelAndQuit()
		}
		return nil
	case modeOutput:
		m.outputKey(k)
		return nil
	}
	m.notice = nil // a notice goes away with the next key
	switch k {
	case "q":
		return m.quit()
	case "up", "k":
		m.moveTo(m.selected - 1)
	case "down", "j":
		m.moveTo(m.selected + 1)
	case "pgup":
		m.moveTo(m.selected - m.listRows())
	case "pgdown":
		m.moveTo(m.selected + m.listRows())
	case "home":
		m.moveTo(0)
	case "end":
		m.moveTo(len(m.programs) - 1)
	case "l":
		m.showOutput()
	case "i", "c", "u", "U", "d":
		return m.operationKey(k)
	}
	return nil
}

// operationKey handles a key that starts an operation; while one runs, it says so instead.
func (m *Model) operationKey(k string) tea.Cmd {
	if m.op != nil {
		m.notice = []noticeLine{{text: "Wait until " + m.op.title + " has ended: one thing at a time."}}
		return nil
	}
	selected := ""
	if m.selected < len(m.programs) {
		selected = m.programs[m.selected].Name
	}
	switch k {
	case "i":
		m.mode, m.field = modeInstall, nil
	case "c":
		return m.startCheck()
	case "u":
		if selected != "" {
			return m.startUpdate([]string{selected})
		}
	case "U":
		if len(m.programs) > 0 {
			return m.startUpdate(nil)
		}
	case "d":
		if selected != "" {
			m.mode, m.removing = modeRemove, selected
		}
	}
	return nil
}

// quit ends the TUI, or asks first while an operation runs.
func (m *Model) quit() tea.Cmd {
	if m.op == nil {
		return tea.Quit
	}
	if !m.quitting {
		m.mode = modeQuit
	}
	return nil
}

// cancelAndQuit cancels the running operation; the TUI ends when it has ended.
func (m *Model) cancelAndQuit() tea.Cmd {
	if m.op == nil {
		return tea.Quit
	}
	m.quitting = true
	m.op.cancel()
	return nil
}

// installKey handles a key in the install field.
func (m *Model) installKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.mode = modeList
	case "enter":
		args := fields(string(m.field))
		if len(args) == 0 {
			return nil
		}
		m.mode = modeList
		return m.startInstall(args)
	case "backspace":
		if len(m.field) > 0 {
			m.field = m.field[:len(m.field)-1]
		}
	case "ctrl+u":
		m.field = nil
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			m.typeText(msg.Text)
		}
	}
	return nil
}

// maxField is the most characters the install field takes.
const maxField = 1000

// typeText adds text to the install field, leaving out what is not printable on one line.
func (m *Model) typeText(text string) {
	for _, r := range text {
		if len(m.field) >= maxField {
			return
		}
		if r == '\n' || r == '\t' {
			r = ' '
		}
		if isPrintable(r) {
			m.field = append(m.field, r)
		}
	}
}

// moveTo selects the program at i, kept inside the list.
func (m *Model) moveTo(i int) {
	m.selected = max(0, min(i, len(m.programs)-1))
	m.keepSelectionVisible()
}

// keepSelectionVisible scrolls the list so that the selected program is drawn.
func (m *Model) keepSelectionVisible() {
	rows := m.listRows()
	if rows <= 0 {
		return
	}
	if m.selected < m.offset {
		m.offset = m.selected
	}
	if m.selected >= m.offset+rows {
		m.offset = m.selected - rows + 1
	}
	m.offset = max(0, min(m.offset, len(m.programs)-rows))
}

// View draws the model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeNone
	if x, y, ok := m.cursor(); ok {
		v.Cursor = tea.NewCursor(x, y)
	}
	return v
}
