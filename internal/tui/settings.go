package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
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
	if msg.why != forPage && m.op == nil && app.CheckDue(msg.snap, m.now(), msg.why == forStart) {
		return m.startAutoCheck()
	}
	return nil
}

// startAutoCheck starts a check that updates.check asked for, recording its time first.
func (m *Model) startAutoCheck() tea.Cmd {
	now := m.now()
	return m.start("looking for updates, as the settings say", func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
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
	return tea.Batch(m.loadSettings(forPage), m.loadKeyStatus(), m.loadTokenStatus())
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
		m.settingSel = min(len(defs)+2, m.settingSel+1)
	case "home":
		m.settingSel = 0
	case "end":
		m.settingSel = len(defs) + 2 // Soft's row, after the settings, the key's and the token's
	case "enter", "space":
		if m.settingSel == len(defs)+2 {
			return m.operationKey("S")
		}
		if m.settingSel >= len(defs) {
			m.mode, m.keyField, m.secret = modeKey, nil, secretKey
			if m.settingSel == len(defs)+1 {
				m.secret = secretToken
			}
			return nil
		}
		if !m.settingsLoaded {
			return nil
		}
		def := defs[m.settingSel]
		if def.Kind == settings.KindText {
			current, _ := m.settings.Value(def.Key).(string)
			m.mode, m.textKey, m.textField = modeText, def.Key, []rune(current)
			return nil
		}
		return m.set(def.Key, nextValue(def, m.settings.Value(def.Key)))
	}
	return nil
}

// nextValue is what Enter makes of a switch or a choice: a switch flips, a choice goes to the
// next. A text opens a field instead.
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

// valueWords is how the settings page says a value of a switch or a choice.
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

// settingWords is how the settings page says the value of def: a text as it is, made safe, and
// an empty one as what Soft does without it.
func settingWords(def settings.Def, value any) string {
	if def.Kind != settings.KindText {
		return valueWords(value)
	}
	text, _ := value.(string)
	if text == "" {
		return "found by Soft"
	}
	return sanitize.Display(text, maxCell)
}

// textKeyPress handles a key in the field of a text setting: Enter keeps what it holds, and an
// empty field goes back to the setting's default.
func (m *Model) textKeyPress(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.mode, m.textField = modeSettings, nil
	case "enter":
		value := strings.TrimSpace(string(m.textField))
		key := m.textKey
		m.mode, m.textField = modeSettings, nil
		if value == "" {
			def, _ := settings.Lookup(key)
			value, _ = def.Default.(string)
		}
		return m.set(key, value)
	case "backspace":
		if len(m.textField) > 0 {
			m.textField = m.textField[:len(m.textField)-1]
		}
	case "ctrl+u":
		m.textField = nil
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			m.typeSetting(msg.Text)
		}
	}
	return nil
}

// typeSetting adds text to the field of a text setting, leaving out what is not printable on one
// line; the field takes as many characters as the setting does.
func (m *Model) typeSetting(text string) {
	for _, r := range text {
		if len(m.textField) >= settings.MaxTextRunes {
			return
		}
		if r == '\n' || r == '\t' {
			r = ' '
		}
		if isPrintable(r) {
			m.textField = append(m.textField, r)
		}
	}
}

// textFieldText is the field of the text setting as drawn, its end shown when it is wider than
// the screen.
func (m *Model) textFieldText() string {
	label, _ := app.SettingText(m.textKey)
	room := m.width - lenCells(label+": ") - 1
	text := m.textField
	for lenCells(string(text)) > room && len(text) > 0 {
		text = text[1:]
	}
	return string(text)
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
		labelWidth, valueWidth := max(lenCells(keyLabel), lenCells(tokenLabel), lenCells(softLabel)), 0
		for _, def := range settings.Schema() {
			label, _ := app.SettingText(def.Key)
			labelWidth = max(labelWidth, lenCells(label))
			for _, c := range def.Choices {
				valueWidth = max(valueWidth, lenCells(valueWords(c)))
			}
		}
		row := func(i int, label, value, explanation string, more ...string) []string {
			text := "  " + label + strings.Repeat(" ", labelWidth-lenCells(label)+2) + value
			for _, s := range more {
				text += strings.Repeat(" ", valueWidth-lenCells(value)+2) + s
			}
			if i == m.settingSel {
				text = "> " + text[2:]
				text = m.styles.selected.Render(cut(text, m.width) + strings.Repeat(" ", max(0, m.width-lenCells(cut(text, m.width)))))
			} else {
				text = cut(text, m.width)
			}
			return []string{text, m.styles.dim.Render(cut("    "+explanation, m.width))}
		}
		var blocks [][]string
		for i, def := range settings.Schema() {
			label, explanation := app.SettingText(def.Key)
			var more []string
			if def.DesktopOnly {
				more = []string{"desktop app"}
			}
			block := row(i, label, settingWords(def, m.settings.Value(def.Key)), explanation, more...)
			if def.Key == settings.UpdatesCheck && !lastCheck.IsZero() {
				block = append(block, m.styles.dim.Render(cut("    It last looked "+app.Ago(lastCheck, m.now())+".", m.width)))
			}
			blocks = append(blocks, block)
		}
		key := row(len(blocks), keyLabel, m.keyWords(), keyExplanation)
		if m.keyFailure != "" {
			key = append(key, m.styles.failure.Render(cut("    "+splitLines(m.keyFailure)[0], m.width)))
		}
		blocks = append(blocks, key)
		token := row(len(blocks), tokenLabel, m.tokenWords(), tokenExplanation)
		if m.tokenFailure != "" {
			token = append(token, m.styles.failure.Render(cut("    "+splitLines(m.tokenFailure)[0], m.width)))
		}
		blocks = append(blocks, token)
		blocks = append(blocks, row(len(blocks), softLabel, m.softWords(), softExplanation))
		lines = append(lines, visibleBlocks(blocks, m.settingSel, m.height-footerLines-len(m.pageNotice())-len(lines)-m.keyFieldLines())...)
	}
	notice := m.pageNotice()
	room := m.height - footerLines - len(notice) - m.keyFieldLines()
	for len(lines) < room {
		lines = append(lines, "")
	}
	lines = lines[:min(len(lines), room)]
	keys := [][2]string{{"↑↓", "move"}, {"enter", "change"}, {"esc", "back"}}
	if m.mode == modeKey {
		what := "key"
		if m.secret == secretToken {
			what = "token"
		}
		lines = append(lines,
			m.styles.key.Render(m.fieldLabel())+m.keyFieldText(),
			m.styles.dim.Render(cut("Type or paste the "+what+"; Enter stores it, an empty field removes the stored one.", m.width)))
		keys = [][2]string{{"enter", "store"}, {"esc", "cancel"}}
	}
	if m.mode == modeText {
		label, _ := app.SettingText(m.textKey)
		lines = append(lines,
			m.styles.key.Render(label+": ")+m.textFieldText(),
			m.styles.dim.Render(cut("Enter keeps it; an empty field goes back to the default.", m.width)))
		keys = [][2]string{{"enter", "keep"}, {"esc", "cancel"}}
	}
	lines = append(lines, notice...)
	lines = append(lines, m.keys(keys))
	return strings.Join(lines, "\n")
}

// keyFieldLines is the number of lines the key field takes under the settings.
func (m *Model) keyFieldLines() int {
	if m.mode == modeKey || m.mode == modeText {
		return 2
	}
	return 0
}

// visibleBlocks are the lines of the blocks that fit into rows, starting late enough that the
// selected block is drawn whole.
func visibleBlocks(blocks [][]string, selected, rows int) []string {
	first := 0
	for {
		n := 0
		for _, b := range blocks[first : selected+1] {
			n += len(b)
		}
		if n <= rows || first == selected {
			break
		}
		first++
	}
	var lines []string
	for _, b := range blocks[first:] {
		lines = append(lines, b...)
	}
	return lines
}

// softWords is the value of the row "Soft": the version, and the newer one the last check found
// of Soft's own programs.
func (m *Model) softWords() string {
	words := m.version
	if newer := app.SoftNewer(m.programs); newer != "" {
		words += ", " + sanitize.Display(newer, 40) + " is available"
	}
	return words
}
