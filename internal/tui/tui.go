// Package tui is Soft's terminal UI (docs/SPEC.md §15), on Bubble Tea and Lip Gloss. Its model
// is touched only by Bubble Tea's Update; work that reads files or runs the Go command is a
// tea.Cmd, handed over through errors.Async, whose result comes back as a message.
package tui

import (
	"context"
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

// Model is the TUI's state, a tea.Model.
type Model struct {
	ctx    context.Context
	app    Application
	now    func() time.Time
	styles styles

	width, height int

	// loaded says that the list was read at least once.
	loaded   bool
	programs []app.Program
	// selected is the index of the selected program; offset the first one drawn.
	selected, offset int
	// failure is the sentence of the last failure, shown above the footer.
	failure string
}

// New returns the model of the TUI over an application.
func New(application Application, opts Options) *Model {
	m := &Model{ctx: opts.Context, app: application, now: opts.Now, styles: newStyles(opts.NoColor)}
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
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

// receivePrograms takes a new list, keeping the selected program selected.
func (m *Model) receivePrograms(msg programsMsg) {
	if msg.err != nil {
		m.failure = app.Message(msg.err)
		return
	}
	selected := ""
	if m.selected < len(m.programs) {
		selected = m.programs[m.selected].Name
	}
	m.loaded = true
	m.failure = ""
	m.programs = msg.programs
	m.selected = 0
	for i, p := range m.programs {
		if p.Name == selected {
			m.selected = i
		}
	}
	m.keepSelectionVisible()
}

// key handles a key press. A failure on screen goes away with the next key.
func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	m.failure = ""
	switch msg.String() {
	case "q", "ctrl+c":
		return tea.Quit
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
	}
	return nil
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
	return v
}
