package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// tickEvery is how often the TUI looks whether a check that updates.check asks for is due.
const tickEvery = time.Minute

// why says what the settings were read for.
type why int

const (
	// forStart: the TUI started; a check may be due.
	forStart why = iota
	// forTick: a minute went by; a check may be due.
	forTick
	// forPage: the settings page is drawn.
	forPage
)

// settingsMsg is the settings, read by loadSettings.
type settingsMsg struct {
	snap settings.Snapshot
	err  error
	why  why
}

// setMsg says that a setting was set, or why not.
type setMsg struct {
	err error
}

// tickMsg says that tickEvery went by.
type tickMsg struct{}

// defaultTick is the command that sends a tickMsg after tickEvery.
func defaultTick() tea.Cmd {
	return tea.Tick(tickEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

// loadSettings returns the command that reads the settings away from the UI thread.
func (m *Model) loadSettings(w why) tea.Cmd {
	var snap settings.Snapshot
	run := errors.Async(func() error {
		var err error
		snap, err = m.app.Settings(m.ctx)
		return err
	})
	return func() tea.Msg {
		err := run()
		return settingsMsg{snap: snap, err: err, why: w}
	}
}

// receiveSettings takes the settings, and starts a check when updates.check says one is due.
func (m *Model) receiveSettings(msg settingsMsg) tea.Cmd {
	if msg.err != nil {
		switch msg.why {
		case forStart:
			m.fail(msg.err)
		case forPage:
			m.lastErr, m.settingsFailure = msg.err, app.Message(msg.err)
		} // a broken database is not said again every minute
		return nil
	}
	m.settings, m.settingsLoaded, m.settingsFailure = msg.snap, true, ""
	if msg.why != forPage && m.op == nil && checkDue(msg.snap, m.now(), msg.why == forStart) {
		return m.startAutoCheck()
	}
	return nil
}

// checkDue says whether updates.check asks for a check now: at the start for onStart, and for
// daily and weekly when the last such check is that long ago (at the start too), so that "once a
// day" holds across restarts and across the UIs.
func checkDue(snap settings.Snapshot, now time.Time, atStart bool) bool {
	var every time.Duration
	switch snap.String(settings.UpdatesCheck) {
	case settings.CheckOnStart:
		return atStart
	case settings.CheckDaily:
		every = 24 * time.Hour
	case settings.CheckWeekly:
		every = 7 * 24 * time.Hour
	default:
		return false
	}
	last := snap.LastCheck()
	return last.IsZero() || !now.Before(last.Add(every))
}

// startAutoCheck starts a check that updates.check asked for, recording its time first.
func (m *Model) startAutoCheck() tea.Cmd {
	now := m.now()
	return m.start("looking for updates, as the settings say", func(ctx context.Context, progress app.Progress) ([]string, error) {
		if err := m.app.SetLastCheck(ctx, now); err != nil {
			return nil, err
		}
		results, err := m.app.Check(ctx, nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{app.CheckWords(results)}, err
	})
}

// openSettings shows the settings page, reading the settings again.
func (m *Model) openSettings() tea.Cmd {
	m.mode = modeSettings
	return m.loadSettings(forPage)
}

// settingsKey handles a key on the settings page.
func (m *Model) settingsKey(k string) tea.Cmd {
	defs := settings.Schema()
	switch k {
	case "esc", "s":
		m.mode = modeList
	case "up", "k":
		m.settingSel = max(0, m.settingSel-1)
	case "down", "j":
		m.settingSel = min(len(defs)-1, m.settingSel+1)
	case "home":
		m.settingSel = 0
	case "end":
		m.settingSel = len(defs) - 1
	case "enter", "space":
		if !m.settingsLoaded {
			return nil
		}
		def := defs[m.settingSel]
		return m.set(def.Key, nextValue(def, m.settings.Value(def.Key)))
	}
	return nil
}

// nextValue is what Enter makes of a setting: a switch flips, a choice goes to the next.
func nextValue(def settings.Def, current any) any {
	if def.Kind == settings.KindBool {
		b, _ := current.(bool)
		return !b
	}
	i := slices.Index(def.Choices, current.(string))
	return def.Choices[(i+1)%len(def.Choices)]
}

// set returns the command that sets a setting away from the UI thread; the settings are read
// again afterwards.
func (m *Model) set(key string, value any) tea.Cmd {
	run := errors.Async(func() error {
		return m.app.Set(m.ctx, key, value)
	})
	return func() tea.Msg {
		return setMsg{err: run()}
	}
}

// receiveSet takes the end of a set: a failure is said, and the settings are read again.
func (m *Model) receiveSet(msg setMsg) tea.Cmd {
	if msg.err != nil {
		m.fail(msg.err)
	}
	return m.loadSettings(forPage)
}

// valueWords is how the settings page says a value.
func valueWords(value any) string {
	switch v := value.(type) {
	case bool:
		if v {
			return "on"
		}
		return "off"
	case string:
		return app.ChoiceWords(v)
	}
	return ""
}

// settingsPage draws the settings page.
func (m *Model) settingsPage() string {
	lines := []string{m.styles.title.Render("Settings") + "  " + m.styles.dim.Render(cut("Enter or Space changes the selected one", m.width-len("Settings  "))), ""}
	switch {
	case m.settingsFailure != "":
		for _, l := range splitLines(m.settingsFailure) {
			lines = append(lines, m.styles.failure.Render(cut("  "+l, m.width)))
		}
	case !m.settingsLoaded:
		lines = append(lines, m.styles.dim.Render("  Reading the settings…"))
	default:
		lastCheck := m.settings.LastCheck()
		labelWidth, valueWidth := 0, 0
		for _, def := range settings.Schema() {
			label, _ := app.SettingText(def.Key)
			labelWidth = max(labelWidth, lenCells(label))
			for _, c := range def.Choices {
				valueWidth = max(valueWidth, lenCells(valueWords(c)))
			}
		}
		for i, def := range settings.Schema() {
			label, explanation := app.SettingText(def.Key)
			value := valueWords(m.settings.Value(def.Key))
			text := "  " + label + strings.Repeat(" ", labelWidth-lenCells(label)+2) + value
			if def.DesktopOnly {
				text += strings.Repeat(" ", valueWidth-lenCells(value)+2) + "desktop app"
			}
			if i == m.settingSel {
				text = "> " + text[2:]
				text = m.styles.selected.Render(cut(text, m.width) + strings.Repeat(" ", max(0, m.width-lenCells(cut(text, m.width)))))
			} else {
				text = cut(text, m.width)
			}
			lines = append(lines, text, m.styles.dim.Render(cut("    "+explanation, m.width)))
			if def.Key == settings.UpdatesCheck && !lastCheck.IsZero() {
				lines = append(lines, m.styles.dim.Render(cut("    It last looked "+app.Ago(lastCheck, m.now())+".", m.width)))
			}
		}
	}
	notice := m.pageNotice()
	for len(lines) < m.height-footerLines-len(notice) {
		lines = append(lines, "")
	}
	lines = lines[:min(len(lines), m.height-footerLines-len(notice))]
	lines = append(lines, notice...)
	lines = append(lines, m.keys([][2]string{{"↑↓", "move"}, {"enter", "change"}, {"esc", "back"}}))
	return strings.Join(lines, "\n")
}
