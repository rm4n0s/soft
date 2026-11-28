package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// calls fails the test unless the fake was called with want, after reading the list.
func calls(t *testing.T, fake *apptest.Fake, want ...string) {
	t.Helper()
	var got []string
	for _, c := range fake.Calls() {
		if c != "Programs" && c != "Settings" && c != "KeyStatus" && c != "GitHubTokenStatus" && c != "Profiles" && !strings.HasPrefix(c, "Reports ") { // reads
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestInstall(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 20)
	h.press("i")
	h.typeText("example.com/app/cmd/app@latest")
	golden(t, "install-field", h.screen())
	h.press("enter")
	calls(t, fake, "Install example.com/app/cmd/app@latest")
	golden(t, "install-done", h.screen())
	if !strings.Contains(h.screen(), "  app ") {
		t.Errorf("the list was not read again:\n%s", h.screen())
	}
	h.press("down")
	if len(h.m.notice) != 0 {
		t.Errorf("the results stay after a key: %v", h.m.notice)
	}
}

func TestTheInstallField(t *testing.T) {
	tests := []struct {
		name string
		do   func(h *harness)
		want []string // the arguments installed; nil for no install
	}{
		{name: "esc closes it", do: func(h *harness) { h.typeText("abc"); h.press("esc", "enter") }},
		{name: "enter without text does nothing", do: func(h *harness) { h.press("enter", "space", "enter", "esc") }},
		{name: "several packages", do: func(h *harness) { h.typeText(" a@v1   b "); h.press("enter") }, want: []string{"a@v1", "b"}},
		{name: "backspace", do: func(h *harness) { h.typeText("abcd"); h.press("backspace", "backspace", "enter") }, want: []string{"ab"}},
		{name: "backspace in an empty field", do: func(h *harness) { h.press("backspace"); h.typeText("a"); h.press("enter") }, want: []string{"a"}},
		{name: "ctrl+u clears it", do: func(h *harness) { h.typeText("abcd"); h.press("ctrl+u"); h.typeText("x"); h.press("enter") }, want: []string{"x"}},
		{name: "q is typed, not quit", do: func(h *harness) { h.typeText("q"); h.press("enter") }, want: []string{"q"}},
		{
			name: "a paste over lines, without control characters",
			do: func(h *harness) {
				h.send(tea.PasteMsg{Content: "a@v1\nb\x1b[2J\u202e\tc"})
				h.press("enter")
			},
			want: []string{"a@v1", "b[2J", "c"}, // the tab is a space
		},
		{
			name: "keys with ctrl or alt are not typed",
			do: func(h *harness) {
				h.send(tea.KeyPressMsg{Code: 'x', Text: "x", Mod: tea.ModAlt})
				h.typeText("y")
				h.press("enter")
			},
			want: []string{"y"},
		},
		{
			name: "a paste outside the field is left out",
			do: func(h *harness) {
				h.press("esc")
				h.send(tea.PasteMsg{Content: "x"})
				h.press("i", "enter", "esc")
			},
		},
		{
			name: "the field takes at most maxField characters",
			do: func(h *harness) {
				h.send(tea.PasteMsg{Content: strings.Repeat("a", maxField+10)})
				if len(h.m.field) != maxField {
					h.t.Errorf("the field has %d characters", len(h.m.field))
				}
				h.press("esc")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.NewFake(nil)
			var got []string
			fake.OnInstall = func(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
				got = args
				return nil, nil
			}
			h := newHarness(t, fake, 80, 20)
			h.press("i")
			tt.do(h)
			if !slices.Equal(got, tt.want) {
				t.Errorf("installed %q, want %q", got, tt.want)
			}
			if h.m.mode != modeList || h.quit {
				t.Errorf("mode %d, quit %v after the field", h.m.mode, h.quit)
			}
		})
	}
}

func TestTheInstallFieldShowsTheEndOfALongText(t *testing.T) {
	h := newHarness(t, apptest.NewFake(nil), MinWidth, MinHeight)
	h.press("i")
	h.typeText("example.com/someone/with/a/very/long/path/to/the/command@v1.2.3")
	h.checkSize(MinWidth, MinHeight)
	golden(t, "install-field-long", h.screen())
	x, y, ok := h.m.cursor()
	if !ok || x != MinWidth-1 || y != MinHeight-3 {
		t.Errorf("cursor = %d, %d, %v", x, y, ok)
	}
	if v := h.m.View(); v.Cursor == nil || v.Cursor.X != x || v.Cursor.Y != y {
		t.Errorf("the view's cursor = %+v", v.Cursor)
	}
	h.press("esc")
	if _, _, ok := h.m.cursor(); ok || h.m.View().Cursor != nil {
		t.Error("a cursor without the field")
	}
}

func TestProgressWhileAnInstallRuns(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.Hold()
	h := newHarness(t, fake, 80, 20)
	h.press("i")
	h.typeText("example.com/app/cmd/app@latest")
	h.pressNoWait("enter")
	h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage == app.Installing })
	golden(t, "install-running", h.screen())
	fake.Release()
	h.settle()
	if h.m.op != nil || !strings.Contains(h.screen(), "installed app v1.0.0") {
		t.Errorf("the install did not end:\n%s", h.screen())
	}
}

func TestCheck(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 20)
	h.press("c")
	calls(t, fake, "Check")
	golden(t, "check-done", h.screen())
}

func TestUpdate(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 20)
	h.press("end", "u")
	calls(t, fake, "Update viewer")
	golden(t, "update-one", h.screen())

	h.press("U")
	calls(t, fake, "Update viewer", "Update")
	golden(t, "update-all", h.screen())
}

func TestUpdateWithoutPrograms(t *testing.T) {
	fake := apptest.NewFake(nil)
	h := newHarness(t, fake, 80, 20)
	h.press("u", "U", "d")
	calls(t, fake)
}

func TestRemove(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 20)
	h.press("d")
	golden(t, "remove-question", h.screen())
	h.press("n")
	calls(t, fake)
	h.press("d", "esc")
	calls(t, fake)
	h.press("d", "y")
	calls(t, fake, "Remove editor")
	golden(t, "remove-done", h.screen())
}

func TestOneOperationAtATime(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.Hold()
	h := newHarness(t, fake, 80, 20)
	h.pressNoWait("c")
	h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage == app.Resolving })
	for _, k := range []string{"i", "c", "u", "U", "d"} {
		h.pressNoWait(k)
		if h.m.mode != modeList || len(h.m.notice) != 1 {
			t.Errorf("%s while a check runs: mode %d, notice %v", k, h.m.mode, h.m.notice)
		}
	}
	h.pressNoWait("down") // moving works
	golden(t, "one-at-a-time", h.screen())
	fake.Release()
	h.settle()
	calls(t, fake, "Check")
	if h.m.selected != 1 {
		t.Errorf("selected %d, want 1", h.m.selected)
	}
}

func TestAFailedOperation(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.OnInstall = func(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
		progress(app.Output{Subject: args[0], Line: "main.go:3:1: syntax error"})
		return nil, errors.New("TestInstallFailed", "the build failed")
	}
	h := newHarness(t, fake, 80, 20)
	h.press("i")
	h.typeText("example.com/app/cmd/app")
	h.press("enter")
	golden(t, "install-failed", h.screen())
	errtest.Route(t, h.m.lastErr,
		"Model.Update->Model.key->Model.installKey->Model.startInstall->Model.start->", "->Fake.Install->", "TestInstallFailed")
	h.press("l")
	golden(t, "install-failed-output", h.screen())
	h.press("esc", "down")
	if len(h.m.notice) != 0 {
		t.Errorf("the failure stays after a key: %v", h.m.notice)
	}
}

func TestPartlyFailedUpdate(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.OnUpdate = func(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error) {
		err1 := errors.New("TestFirstFailed", "the first failed")
		err2 := errors.New("TestSecondFailed", "the second failed")
		return []app.UpdateResult{
			{Name: "editor", Before: "v2.3.0", After: "v2.4.0", State: app.Outdated, Updated: true, Menu: "Editor", Warnings: []string{"an icon was left out"}},
			{Name: "notes", Before: "v1.2.0", After: "v1.2.0", State: app.Missing, Err: err1},
			{Name: "viewer", Before: "v1.0.0", After: "v1.0.0", State: app.Outdated, Err: err2},
		}, errors.Join(err1, err2)
	}
	h := newHarness(t, fake, 80, 24)
	h.press("U")
	golden(t, "update-partly-failed", h.screen())
	if len(errors.All(h.m.lastErr)) != 2 {
		t.Errorf("lastErr = %v", h.m.lastErr)
	}
}

func TestQuittingWhileAnOperationRuns(t *testing.T) {
	tests := []struct {
		name     string
		keys     []string
		wantQuit bool
	}{
		{name: "no", keys: []string{"q", "n"}},
		{name: "another key", keys: []string{"q", "x"}},
		{name: "yes", keys: []string{"q", "y"}, wantQuit: true},
		{name: "ctrl+c twice", keys: []string{"ctrl+c", "ctrl+c"}, wantQuit: true},
		{name: "ctrl+c in the install field", keys: []string{"ctrl+c", "y"}, wantQuit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.NewFake(apptest.Programs())
			fake.Hold()
			h := newHarness(t, fake, 80, 20)
			h.pressNoWait("c")
			h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage == app.Resolving })
			h.pressNoWait(tt.keys[0])
			if h.m.mode != modeQuit {
				t.Fatalf("mode %d after %s, want the question", h.m.mode, tt.keys[0])
			}
			if tt.name == "no" {
				golden(t, "quit-question", h.screen())
			}
			h.pressNoWait(tt.keys[1:]...)
			if tt.wantQuit {
				// The check is cancelled; the TUI ends when it has ended.
				if !h.m.quitting || h.quit {
					t.Errorf("quitting %v, quit %v right after the answer", h.m.quitting, h.quit)
				}
				golden(t, "quit-cancelling", h.screen())
				h.until(func() bool { return h.quit })
				return
			}
			if h.m.mode != modeList || h.quit {
				t.Errorf("mode %d, quit %v after %q", h.m.mode, h.quit, tt.keys)
			}
			fake.Release()
			h.settle()
			if h.quit {
				t.Error("quit after the check ended")
			}
		})
	}
}

func TestTheQuestionToQuitGoesWhenTheOperationEnds(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.Hold()
	h := newHarness(t, fake, 80, 20)
	h.pressNoWait("c")
	h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage == app.Resolving })
	h.pressNoWait("q")
	fake.Release()
	h.settle()
	if h.m.mode != modeList || h.quit {
		t.Errorf("mode %d, quit %v", h.m.mode, h.quit)
	}
	h.press("q")
	if !h.quit {
		t.Error("q did not quit once nothing ran")
	}
}

func TestTheOutputPage(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.OnInstall = func(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
		for i := 1; i <= 40; i++ {
			progress(app.Output{Subject: args[0], Line: fmt.Sprintf("line %d", i)})
		}
		return []app.InstallResult{{Name: "app", After: "v1.0.0"}}, nil
	}
	h := newHarness(t, fake, 80, 20)
	h.press("l")
	golden(t, "output-nothing-yet", h.screen())
	h.press("i")
	h.typeText("app")
	h.press("enter", "l")
	golden(t, "output-end", h.screen())
	h.press("home")
	golden(t, "output-start", h.screen())
	tests := []struct {
		keys []string
		want int
	}{
		{keys: []string{"down", "j"}, want: 2},
		{keys: []string{"pgdown"}, want: 17},
		{keys: []string{"pgdown", "pgdown"}, want: -1},
		{keys: []string{"end", "up", "k"}, want: 24 - 2}, // 41 lines, 17 rows
		{keys: []string{"end", "pgup"}, want: 24 - 17},
		{keys: []string{"home", "up"}, want: 0},
	}
	for _, tt := range tests {
		h.press("home")
		h.press(tt.keys...)
		if h.m.outputOffset != tt.want {
			t.Errorf("%q: offset %d, want %d", tt.keys, h.m.outputOffset, tt.want)
		}
	}
	h.press("esc")
	if h.m.mode != modeList {
		t.Errorf("mode %d after esc", h.m.mode)
	}
	h.press("l", "l")
	if h.m.mode != modeList {
		t.Errorf("l on the output page: mode %d", h.m.mode)
	}
	h.press("l", "q")
	if !h.quit {
		t.Error("q on the output page did not quit")
	}
}

func TestTheOutputPageWhileAnOperationRuns(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.Hold()
	h := newHarness(t, fake, 80, 20)
	h.pressNoWait("end", "u")
	h.until(func() bool { return h.m.op != nil && len(h.m.op.output) == 1 })
	h.pressNoWait("l")
	golden(t, "output-running", h.screen())
	fake.Release()
	h.settle()
	if !strings.Contains(h.screen(), "(ended)") || !strings.Contains(h.screen(), "updated viewer") {
		t.Errorf("the page does not follow the end:\n%s", h.screen())
	}
}

func TestEventsOfAnotherOperationAreLeftOut(t *testing.T) {
	h := newHarness(t, apptest.NewFake(apptest.Programs()), 80, 20)
	h.send(eventMsg{id: 7, event: app.Output{Line: "x"}})
	h.send(doneMsg{id: 7, lines: []string{"x"}})
	if h.m.last != nil || len(h.m.notice) != 0 {
		t.Errorf("last %v, notice %v", h.m.last, h.m.notice)
	}
	h.press("c")
	h.send(eventMsg{id: 7, event: app.Output{Line: "x"}})
	h.send(doneMsg{id: 7, lines: []string{"x"}})
	if len(h.m.last.output) != 1 || len(h.m.notice) != 1 {
		t.Errorf("output %q, notice %v", h.m.last.output, h.m.notice)
	}
}

func TestOutputIsBounded(t *testing.T) {
	op := &operation{}
	for i := 0; i < maxOutput+5; i++ {
		op.addOutput(fmt.Sprint(i))
	}
	if len(op.output) != maxOutput || op.output[0] != "5" {
		t.Errorf("%d lines, the first %q", len(op.output), op.output[0])
	}
}
