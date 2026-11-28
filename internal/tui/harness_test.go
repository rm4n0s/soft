package tui

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/rm4n0s/soft/internal/app/apptest"
)

var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files of this package")

// harness drives a Model the way Bubble Tea does: messages go to Update, and the commands it
// returns run on goroutines of their own, their messages coming back to Update on the test's
// goroutine.
type harness struct {
	t    *testing.T
	m    *Model
	fake *apptest.Fake
	quit bool
	// msgs carries the messages of the commands that run; pending counts them.
	msgs    chan tea.Msg
	pending int
}

// newHarness makes a model over fake, without colors, in a terminal of width×height, and lets
// it read the list.
func newHarness(t *testing.T, fake *apptest.Fake, width, height int) *harness {
	t.Helper()
	h := wrap(t, fake, New(fake, Options{NoColor: true, Now: func() time.Time { return apptest.Now }, Version: "0.12.0"}))
	h.do(h.m.Init())
	h.send(tea.WindowSizeMsg{Width: width, Height: height})
	return h
}

// wrap makes a harness over a model that is not started. The model sends no ticks by itself:
// a test sends tickMsg.
func wrap(t *testing.T, fake *apptest.Fake, m *Model) *harness {
	m.tick = func() tea.Cmd { return nil }
	return &harness{t: t, fake: fake, m: m, msgs: make(chan tea.Msg, 100)}
}

// send gives msg to Update and waits until every command has ended.
func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	h.sendNoWait(msg)
	h.settle()
}

// sendNoWait gives msg to Update and starts the command it returns.
func (h *harness) sendNoWait(msg tea.Msg) {
	h.t.Helper()
	_, cmd := h.m.Update(msg)
	h.start(cmd)
}

// do runs a command and waits until every command has ended.
func (h *harness) do(cmd tea.Cmd) {
	h.t.Helper()
	h.start(cmd)
	h.settle()
}

// start runs a command on a goroutine of its own.
func (h *harness) start(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	h.pending++
	go func() { h.msgs <- cmd() }()
}

// step handles the next message of a command.
func (h *harness) step() {
	h.t.Helper()
	select {
	case msg := <-h.msgs:
		h.pending--
		switch msg := msg.(type) {
		case nil:
		case tea.QuitMsg:
			h.quit = true
		case tea.BatchMsg:
			for _, c := range msg {
				h.start(c)
			}
		default:
			_, cmd := h.m.Update(msg)
			h.start(cmd)
		}
	case <-time.After(10 * time.Second):
		h.t.Fatalf("a command did not end; the screen:\n%s", h.screen())
	}
}

// settle handles messages until no command runs.
func (h *harness) settle() {
	h.t.Helper()
	for h.pending > 0 {
		h.step()
	}
}

// until handles messages until cond holds.
func (h *harness) until(cond func() bool) {
	h.t.Helper()
	for !cond() {
		if h.pending == 0 {
			h.t.Fatalf("nothing runs and the condition does not hold; the screen:\n%s", h.screen())
		}
		h.step()
	}
}

// keyNames are the names press takes for keys that are not one character.
var keyNames = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown},
	"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"space": {Code: tea.KeySpace, Text: " "}, "backspace": {Code: tea.KeyBackspace}, "tab": {Code: tea.KeyTab},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
	"ctrl+p": {Code: 'p', Mod: tea.ModCtrl}, "ctrl+y": {Code: 'y', Mod: tea.ModCtrl}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
}

// press presses keys, each after the commands of the one before have ended: names of keyNames,
// or single characters.
func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.send(h.keyMsg(k))
	}
}

// pressNoWait presses keys without waiting for the commands they start.
func (h *harness) pressNoWait(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.sendNoWait(h.keyMsg(k))
	}
}

// typeText types text into the screen, a key for each character.
func (h *harness) typeText(text string) {
	h.t.Helper()
	for _, r := range text {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// keyMsg is the message of a key.
func (h *harness) keyMsg(k string) tea.KeyPressMsg {
	h.t.Helper()
	msg, ok := keyNames[k]
	if !ok {
		r, size := utf8.DecodeRuneInString(k)
		if size != len(k) {
			h.t.Fatalf("unknown key %q", k)
		}
		msg = tea.KeyPressMsg{Code: r, Text: k}
	}
	return msg
}

// sgr matches the escape sequences Lip Gloss writes.
var sgr = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// screen is the view as text, without styles and without spaces at the ends of lines.
func (h *harness) screen() string {
	h.t.Helper()
	content := sgr.ReplaceAllString(h.m.View().Content, "")
	if strings.Contains(content, "\x1b") {
		h.t.Fatalf("the view has an escape sequence that is not a style: %q", content)
	}
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

// checkSize fails unless the view fills width×height and no line is wider.
func (h *harness) checkSize(width, height int) {
	h.t.Helper()
	lines := strings.Split(sgr.ReplaceAllString(h.m.View().Content, ""), "\n")
	if len(lines) != height {
		h.t.Errorf("the view has %d lines, want %d", len(lines), height)
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w > width {
			h.t.Errorf("line %d is %d cells wide, more than %d: %q", i+1, w, width, l)
		}
	}
}

// golden compares text with the golden file of name, or rewrites it with -update-goldens.
func golden(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join("testdata", "goldens", name+".txt")
	if *updateGoldens {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-goldens to make it)", err)
	}
	if string(want) != text {
		t.Errorf("%s differs from the golden file:\n--- got\n%s--- want\n%s", name, text, want)
	}
}

// teaSize is the message of a terminal of width×height.
func teaSize(width, height int) tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: width, Height: height}
}
