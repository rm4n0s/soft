package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// pickFrom types a module into the install field and waits for the picker.
func (h *harness) pickFrom(module string) {
	h.t.Helper()
	h.press("i")
	h.typeText(module)
	h.pressNoWait("enter")
	h.until(func() bool { return h.m.mode == modePick })
}

func TestThePickerGolden(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetModule(apptest.Notes())
	h := newHarness(t, fake, 80, 24)
	h.pickFrom("example.com/notes")
	h.checkSize(80, 24)
	golden(t, "pick", h.screen())
	h.pressNoWait("space", "down", "down", "space")
	golden(t, "pick-ticked", h.screen())
	h.press("enter")
	if h.m.mode != modeList || h.m.picking != nil {
		t.Fatalf("mode %d after Enter, picker %v", h.m.mode, h.m.picking)
	}
	calls(t, fake, "Install example.com/notes", "Picked example.com/notes/cmd/notes@v1.3.0 example.com/notes/tools/gen@v1.3.0")
	golden(t, "pick-installed", h.screen())
}

func TestThePickersKeys(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetModule(apptest.Notes())
	h := newHarness(t, fake, 80, 24)
	h.pickFrom("example.com/notes")
	steps := []struct {
		key      string
		selected int
		ticked   string
	}{
		{"end", 2, "---"}, {"x", 2, "--x"}, {"up", 1, "--x"}, {"k", 0, "--x"}, {"up", 0, "--x"},
		{"space", 0, "x-x"}, {"j", 1, "x-x"}, {"pgdown", 2, "x-x"}, {"down", 2, "x-x"},
		{"pgup", 0, "x-x"}, {"x", 0, "--x"}, {"home", 0, "--x"},
	}
	for _, s := range steps {
		h.pressNoWait(s.key)
		got := ""
		for _, ticked := range h.m.picking.ticked {
			got += map[bool]string{true: "x", false: "-"}[ticked]
		}
		if h.m.picking.selected != s.selected || got != s.ticked {
			t.Errorf("after %s: selected %d, ticked %s; want %d, %s", s.key, h.m.picking.selected, got, s.selected, s.ticked)
		}
	}
	h.press("enter")
	calls(t, fake, "Install example.com/notes", "Picked example.com/notes/tools/gen@v1.3.0")
}

func TestNothingPickedInstallsNothing(t *testing.T) {
	for _, keys := range [][]string{{"enter"}, {"esc"}, {"space", "space", "enter"}} {
		t.Run(strings.Join(keys, " "), func(t *testing.T) {
			fake := apptest.NewFake(apptest.Programs())
			fake.SetModule(apptest.Notes())
			h := newHarness(t, fake, 80, 24)
			h.pickFrom("example.com/notes@v1")
			h.pressNoWait(keys[:len(keys)-1]...)
			h.press(keys[len(keys)-1])
			calls(t, fake, "Install example.com/notes@v1")
			screen := h.screen()
			if !strings.Contains(screen, nothingPicked) || strings.Contains(screen, "notes-sync") {
				t.Errorf("the screen:\n%s", screen)
			}
			if h.m.lastErr != nil {
				t.Errorf("nothing picked was shown as a failure: %v", h.m.lastErr)
			}
		})
	}
}

func TestQuittingWhileThePickerWaits(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetModule(apptest.Notes())
	h := newHarness(t, fake, 80, 24)
	h.pickFrom("example.com/notes")
	h.pressNoWait("q")
	if h.m.mode != modeQuit {
		t.Fatalf("mode %d after q, want the quit question", h.m.mode)
	}
	h.pressNoWait("n")
	if h.m.mode != modePick {
		t.Fatalf("mode %d after keeping it running, want the picker again", h.m.mode)
	}
	h.pressNoWait("ctrl+c")
	h.press("y")
	if !h.quit {
		t.Error("the TUI did not quit")
	}
	calls(t, fake, "Install example.com/notes")
}

func TestAPickCancelledByItsContext(t *testing.T) {
	op := &operation{id: 1, msgs: make(chan tea.Msg)} // nobody reads it
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := pickOn(op)(ctx, apptest.Notes())
	errtest.Route(t, err, "pickOn.func1.TUIPickCancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
}

func TestAPickOfAnOperationThatEnded(t *testing.T) {
	h := newHarness(t, apptest.NewFake(apptest.Programs()), 80, 24)
	answer := make(chan []string, 1)
	h.send(pickMsg{id: 99, q: apptest.Notes(), answer: answer})
	if h.m.mode != modeList || <-answer != nil {
		t.Errorf("mode %d: a picker of no operation was shown or answered", h.m.mode)
	}
}

func TestALongPickerScrolls(t *testing.T) {
	q := app.PickQuestion{Module: "example.com/many", Version: "v1.0.0"}
	for i := range 40 {
		q.Choices = append(q.Choices, app.Choice{Package: fmt.Sprintf("example.com/many/cmd/p%02d", i), Program: fmt.Sprintf("p%02d", i), Terminal: true})
	}
	fake := apptest.NewFake(nil)
	fake.SetModule(q)
	h := newHarness(t, fake, 60, 16)
	h.pickFrom("example.com/many")
	h.pressNoWait("end")
	h.checkSize(60, 16)
	if screen := h.screen(); !strings.Contains(screen, "> [ ] p39") || strings.Contains(screen, "p00") {
		t.Errorf("the last choice is not drawn:\n%s", screen)
	}
	h.pressNoWait("home")
	if screen := h.screen(); !strings.Contains(screen, "has 40 programs") || !strings.Contains(screen, "> [ ] p00") {
		t.Errorf("the header and the first choice are not drawn:\n%s", screen)
	}
}

func TestAHostilePickerIsMadeSafe(t *testing.T) {
	q := apptest.Notes()
	q.Choices[0].App = "Notes\x1b[2J\u202e"
	q.Choices[0].Comment = "line\nbreak\a"
	fake := apptest.NewFake(nil)
	fake.SetModule(q)
	h := newHarness(t, fake, 80, 24)
	h.pickFrom("example.com/notes")
	if screen := h.screen(); strings.ContainsAny(screen, "\a\u202e") || !strings.Contains(screen, "Notes") {
		t.Errorf("the screen:\n%q", screen)
	}
}

func TestOpen(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 24)
	h.press("o") // editor: a window
	if !strings.Contains(h.screen(), "opened editor") || strings.Contains(h.screen(), "terminal") {
		t.Errorf("the screen:\n%s", h.screen())
	}
	h.press("down", "o") // lint: no menu entry
	if !strings.Contains(h.screen(), "opened lint in a terminal") {
		t.Errorf("the screen:\n%s", h.screen())
	}
	h.press("end", "enter", "o") // viewer, from its details
	if h.m.mode != modeDetails || !strings.Contains(h.screen(), "opened viewer") {
		t.Errorf("mode %d; the screen:\n%s", h.m.mode, h.screen())
	}
	calls(t, fake, "Open editor", "Open lint", "Open viewer")
}

func TestOpenWhileAnOperationRuns(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.Hold()
	h := newHarness(t, fake, 80, 24)
	h.pressNoWait("c")
	h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage != "" }) // the check runs
	h.pressNoWait("o")
	h.until(func() bool { return strings.Contains(h.screen(), "opened editor") })
	fake.Release()
	h.settle()
	calls(t, fake, "Check", "Open editor")
}

func TestOpenFails(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.OnOpen = func(context.Context, string) (app.Opened, error) {
		return app.Opened{}, errors.New(app.TagOpenMissing, "the program's file is gone", "name", "editor")
	}
	h := newHarness(t, fake, 80, 24)
	h.press("o")
	errtest.Route(t, h.m.lastErr, "OpenProgramMissing")
	if !strings.Contains(h.screen(), app.Message(h.m.lastErr)[:20]) {
		t.Errorf("the screen does not say why:\n%s", h.screen())
	}
	empty := newHarness(t, apptest.NewFake(nil), 80, 24)
	empty.press("o")
	calls(t, empty.fake)
}

// terminalRow selects the row of terminal.command on the settings page.
func (h *harness) terminalRow() {
	h.t.Helper()
	h.press("s")
	for i, def := range settings.Schema() {
		if def.Key == settings.TerminalCommand {
			h.m.settingSel = i
		}
	}
}

func TestTheTextFieldGolden(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 40)
	h.terminalRow()
	h.press("enter")
	if h.m.mode != modeText {
		t.Fatalf("mode %d after Enter on the terminal, want its field", h.m.mode)
	}
	h.typeText("wezterm start --")
	h.checkSize(80, 40)
	golden(t, "text-field", h.screen())
	if x, y, ok := h.m.cursor(); !ok || x != len("Terminal: wezterm start --") || y != 37 {
		t.Errorf("cursor at %d,%d (%v)", x, y, ok)
	}
	h.press("enter")
	calls(t, fake, "Set terminal.command wezterm start --")
	golden(t, "text-set", h.screen())

	h.press("enter")
	if string(h.m.textField) != "wezterm start --" {
		t.Errorf("the field opened with %q, want the value", string(h.m.textField))
	}
	h.press("ctrl+u", "enter") // empty: the default
	h.press("enter")
	h.typeText("kitty")
	h.press("backspace", "esc") // nothing changes
	calls(t, fake, "Set terminal.command wezterm start --", "Set terminal.command ")
	if v := h.m.settings.Value(settings.TerminalCommand); v != "" {
		t.Errorf("terminal.command = %q after the empty field", v)
	}
}

func TestTheTextFieldTakesOneLine(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 60, 16)
	h.terminalRow()
	h.press("enter")
	h.send(tea.PasteMsg{Content: "foot\n-e\tx\x1b\u202e" + strings.Repeat("a", 300)})
	if got := string(h.m.textField); !strings.HasPrefix(got, "foot -e x") || strings.ContainsAny(got, "\x1b\u202e\n\t") || len(h.m.textField) != settings.MaxTextRunes {
		t.Errorf("the field holds %q (%d)", got, len(h.m.textField))
	}
	h.checkSize(60, 16)
	if line := strings.Split(h.screen(), "\n")[13]; !strings.HasPrefix(line, "Terminal: ") || !strings.HasSuffix(line, "aaa") {
		t.Errorf("the field's line %q does not show the end", line)
	}
}

func TestATextSettingThatIsRefused(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.OnSet = func(context.Context, string, any) error {
		return errors.New(settings.TagInvalid, "refused", "key", settings.TerminalCommand)
	}
	h := newHarness(t, fake, 80, 40)
	h.terminalRow()
	h.press("enter")
	h.typeText("wezterm")
	h.press("enter")
	errtest.Route(t, h.m.lastErr, settings.TagInvalid)
	if h.m.mode != modeSettings || !strings.Contains(h.screen(), "found by Soft") {
		t.Errorf("mode %d; the screen:\n%s", h.m.mode, h.screen())
	}
}

func TestSettingWords(t *testing.T) {
	text, _ := settings.Lookup(settings.TerminalCommand)
	check, _ := settings.Lookup(settings.UpdatesCheck)
	tests := []struct {
		def   settings.Def
		value any
		want  string
	}{
		{text, "", "found by Soft"},
		{text, "wezterm start --", "wezterm start --"},
		{text, "a\x1bb", "a�b"},
		{check, settings.CheckDaily, app.ChoiceWords(settings.CheckDaily)},
	}
	for _, tt := range tests {
		if got := settingWords(tt.def, tt.value); got != tt.want {
			t.Errorf("settingWords(%s, %q) = %q, want %q", tt.def.Key, tt.value, got, tt.want)
		}
	}
}
