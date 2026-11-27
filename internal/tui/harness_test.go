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
// returns run on another goroutine, their messages coming back to Update.
type harness struct {
	t    *testing.T
	m    *Model
	fake *apptest.Fake
	quit bool
}

// newHarness makes a model over fake, without colors, in a terminal of width×height, and lets
// it read the list.
func newHarness(t *testing.T, fake *apptest.Fake, width, height int) *harness {
	t.Helper()
	h := &harness{t: t, fake: fake, m: New(fake, Options{NoColor: true, Now: func() time.Time { return apptest.Now }})}
	h.do(h.m.Init())
	h.send(tea.WindowSizeMsg{Width: width, Height: height})
	return h
}

// send gives msg to Update and runs the command it returns.
func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	_, cmd := h.m.Update(msg)
	h.do(cmd)
}

// do runs a command on another goroutine and hands its message to Update.
func (h *harness) do(cmd tea.Cmd) {
	h.t.Helper()
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(10 * time.Second):
		h.t.Fatal("a command did not end")
	}
	switch msg := msg.(type) {
	case nil:
	case tea.QuitMsg:
		h.quit = true
	case tea.BatchMsg:
		for _, c := range msg {
			h.do(c)
		}
	default:
		h.send(msg)
	}
}

// keyNames are the names press takes for keys that are not one character.
var keyNames = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown},
	"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"space": {Code: tea.KeySpace, Text: " "}, "backspace": {Code: tea.KeyBackspace}, "tab": {Code: tea.KeyTab},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
}

// press presses keys: names of keyNames, or single characters.
func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		msg, ok := keyNames[k]
		if !ok {
			r, size := utf8.DecodeRuneInString(k)
			if size != len(k) {
				h.t.Fatalf("unknown key %q", k)
			}
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		h.send(msg)
	}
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
