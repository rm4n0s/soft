package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// keyLabel and keyExplanation are the settings page's row of the Claude API key.
const (
	keyLabel       = "Claude API key"
	keyExplanation = "Kept in the desktop's keyring and never shown; Enter asks for it."
)

// keyStatusMsg says whether a key is stored, read by loadKeyStatus.
type keyStatusMsg struct {
	stored bool
	err    error
}

// keyDoneMsg says that the key was stored or removed, with the sentence that says so.
type keyDoneMsg struct {
	text string
	err  error
}

// loadKeyStatus returns the command that asks the keyring whether a key is stored.
func (m *Model) loadKeyStatus() tea.Cmd {
	var stored bool
	run := errors.Async(func() error {
		var err error
		stored, err = m.app.KeyStatus(m.ctx)
		return err
	})
	return func() tea.Msg {
		err := run()
		return keyStatusMsg{stored: stored, err: err}
	}
}

// receiveKeyStatus takes whether a key is stored.
func (m *Model) receiveKeyStatus(msg keyStatusMsg) {
	m.keyKnown = true
	m.keyStored, m.keyFailure = msg.stored, ""
	if msg.err != nil {
		m.lastErr, m.keyFailure = msg.err, app.Message(msg.err)
	}
}

// keyWords is how the settings page says whether a key is stored.
func (m *Model) keyWords() string {
	switch {
	case !m.keyKnown:
		return "…"
	case m.keyFailure != "":
		return "cannot be read"
	case m.keyStored:
		return "stored"
	}
	return "not stored"
}

// keyKey handles a key in the key field.
func (m *Model) keyKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.clearKeyField()
		m.mode = modeSettings
	case "enter":
		key := strings.TrimSpace(string(m.keyField))
		m.clearKeyField()
		m.mode = modeSettings
		return m.storeKey(key)
	case "backspace":
		if len(m.keyField) > 0 {
			m.keyField[len(m.keyField)-1] = 0
			m.keyField = m.keyField[:len(m.keyField)-1]
		}
	case "ctrl+u":
		m.clearKeyField()
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			m.typeKey(msg.Text)
		}
	}
	return nil
}

// typeKey adds text to the key field, leaving out spaces and what is not printable.
func (m *Model) typeKey(text string) {
	for _, r := range text {
		if len(m.keyField) >= maxKeyField {
			return
		}
		if r != ' ' && isPrintable(r) {
			m.keyField = append(m.keyField, r)
		}
	}
}

// clearKeyField empties the key field, overwriting what was typed.
func (m *Model) clearKeyField() {
	clear(m.keyField)
	m.keyField = nil
}

// storeKey returns the command that stores the key in the keyring, or removes the key stored
// for an empty one; whether a key is stored is asked again afterwards.
func (m *Model) storeKey(key string) tea.Cmd {
	var text string
	run := errors.Async(func() error {
		if key == "" {
			removed, err := m.app.RemoveKey(m.ctx)
			if err != nil {
				return err
			}
			text = "No key was stored in the keyring."
			if removed {
				text = "The key was removed from the keyring."
			}
			return nil
		}
		if err := m.app.SetKey(m.ctx, key); err != nil {
			return err
		}
		text = "The key is stored in the keyring."
		return nil
	})
	return func() tea.Msg {
		err := run()
		return keyDoneMsg{text: text, err: err}
	}
}

// receiveKeyDone says that the key was stored or removed, or why not.
func (m *Model) receiveKeyDone(msg keyDoneMsg) tea.Cmd {
	if msg.err != nil {
		m.fail(msg.err)
	} else {
		m.notice = []noticeLine{{text: msg.text}}
	}
	return m.loadKeyStatus()
}

// keyFieldText is the key field as drawn: a • for each character, the end shown when it is
// wider than the screen. What was typed is never drawn.
func (m *Model) keyFieldText() string {
	n := min(len(m.keyField), m.width-len("Key: ")-1)
	return strings.Repeat("•", n)
}
