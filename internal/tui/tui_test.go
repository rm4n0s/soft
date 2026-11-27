package tui

import (
	"context"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/store"
)

// many returns n programs named program-01, program-02, …
func many(n int) []app.Program {
	programs := make([]app.Program, n)
	for i := range programs {
		name := "program-" + strconv.Itoa(i+1)
		if i+1 < 10 {
			name = "program-0" + strconv.Itoa(i+1)
		}
		programs[i] = app.Program{Program: store.Program{Name: name, Version: "v1.0." + strconv.Itoa(i), Query: "latest"}}
	}
	return programs
}

func TestListGolden(t *testing.T) {
	long := apptest.Programs()
	long[4].Desktop.Name = "Viewer of pictures, photographs and scanned documents"
	long[0].Name = "an-editor-with-a-very-long-name-indeed"
	hostile := []app.Program{{Program: store.Program{
		Name: "evil\x1b[2Jname\u202e", Version: "v1.0.0\r\n", Query: "latest",
		Desktop: &store.Desktop{Name: "Wide 漢字漢字漢字漢字漢字漢字漢字漢字漢字漢字漢字 name"},
	}}}
	tests := []struct {
		name          string
		programs      []app.Program
		width, height int
		keys          []string
	}{
		{name: "list-empty", width: 80, height: 20},
		{name: "list-programs", programs: apptest.Programs(), width: 80, height: 20},
		{name: "list-smallest", programs: apptest.Programs(), width: MinWidth, height: MinHeight},
		{name: "list-cut-columns", programs: long, width: MinWidth, height: MinHeight},
		{name: "list-hostile", programs: hostile, width: MinWidth, height: MinHeight},
		{name: "list-moved", programs: apptest.Programs(), width: 80, height: 20, keys: []string{"down", "j", "j", "k"}},
		{name: "list-scrolled", programs: many(30), width: 80, height: 20, keys: []string{"pgdown", "down"}},
		{name: "list-end", programs: many(30), width: 80, height: 20, keys: []string{"end"}},
		{name: "too-small", programs: apptest.Programs(), width: MinWidth - 1, height: MinHeight},
		{name: "too-low", programs: apptest.Programs(), width: 100, height: MinHeight - 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, apptest.NewFake(tt.programs), tt.width, tt.height)
			h.press(tt.keys...)
			h.checkSize(tt.width, tt.height)
			golden(t, tt.name, h.screen())
		})
	}
}

func TestReadingAndFailingToReadTheListGolden(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	m := New(fake, Options{NoColor: true})
	h := &harness{t: t, fake: fake, m: m}
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	golden(t, "list-reading", h.screen())

	fake.FailPrograms(func() error {
		return errors.New("TestListFailed", "the database is broken")
	})
	h.do(m.Init())
	golden(t, "list-failed", h.screen())

	// A failure after the list was read leaves the list on screen.
	fake.FailPrograms(nil)
	h.do(m.Init())
	fake.FailPrograms(func() error { return errors.New("TestListFailed", "the database is broken") })
	h.do(m.Init())
	golden(t, "list-failed-after-reading", h.screen())

	// The failure goes away with a key, and with a list read again.
	h.press("down")
	if h.m.failure != "" {
		t.Errorf("the failure stays after a key: %q", h.m.failure)
	}
	h.do(m.Init())
	fake.FailPrograms(nil)
	h.do(m.Init())
	if h.m.failure != "" {
		t.Errorf("the failure stays after the list was read: %q", h.m.failure)
	}
}

func TestTheListKeepsTheSelectedProgram(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 20)
	h.press("end") // viewer
	programs := apptest.Programs()
	fake.SetPrograms(append([]app.Program{{Program: store.Program{Name: "aaa", Version: "v1.0.0"}}}, programs...))
	h.do(h.m.Init())
	if got := h.m.programs[h.m.selected].Name; got != "viewer" {
		t.Errorf("selected %q after reading the list again, want viewer", got)
	}
	fake.SetPrograms(programs[:2])
	h.do(h.m.Init())
	if h.m.selected != 0 {
		t.Errorf("selected %d after the selected program went away, want 0", h.m.selected)
	}
}

func TestMoving(t *testing.T) {
	tests := []struct {
		keys         []string
		wantSelected int
		wantOffset   int
	}{
		{keys: nil, wantSelected: 0},
		{keys: []string{"up"}, wantSelected: 0},
		{keys: []string{"down", "down"}, wantSelected: 2},
		{keys: []string{"j", "j", "k"}, wantSelected: 1},
		{keys: []string{"end"}, wantSelected: 29, wantOffset: 15},
		{keys: []string{"end", "down"}, wantSelected: 29, wantOffset: 15},
		{keys: []string{"end", "home"}, wantSelected: 0},
		{keys: []string{"pgdown"}, wantSelected: 15, wantOffset: 1},
		{keys: []string{"pgdown", "pgdown", "pgdown"}, wantSelected: 29, wantOffset: 15},
		{keys: []string{"end", "pgup"}, wantSelected: 14, wantOffset: 14},
		{keys: []string{"pgup"}, wantSelected: 0},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.keys, ","), func(t *testing.T) {
			h := newHarness(t, apptest.NewFake(many(30)), 80, 20) // 15 rows
			h.press(tt.keys...)
			if h.m.selected != tt.wantSelected || h.m.offset != tt.wantOffset {
				t.Errorf("selected %d at offset %d, want %d at %d", h.m.selected, h.m.offset, tt.wantSelected, tt.wantOffset)
			}
		})
	}
}

func TestMovingInAnEmptyList(t *testing.T) {
	h := newHarness(t, apptest.NewFake(nil), 80, 20)
	h.press("down", "end", "pgdown", "up", "home")
	if h.m.selected != 0 || h.m.offset != 0 {
		t.Errorf("selected %d at offset %d in an empty list", h.m.selected, h.m.offset)
	}
}

func TestResizingKeepsTheSelectionVisible(t *testing.T) {
	h := newHarness(t, apptest.NewFake(many(30)), 80, 40)
	h.press("end")
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	if h.m.offset != 15 || !strings.Contains(h.screen(), "> program-30") {
		t.Errorf("offset %d after shrinking:\n%s", h.m.offset, h.screen())
	}
	h.send(tea.WindowSizeMsg{Width: 80, Height: 60})
	if h.m.offset != 0 {
		t.Errorf("offset %d after growing, want 0", h.m.offset)
	}
	h.send(tea.WindowSizeMsg{Width: 30, Height: 5}) // too small: nothing to keep visible
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	if !strings.Contains(h.screen(), "> program-30") {
		t.Errorf("the selection is not drawn:\n%s", h.screen())
	}
}

func TestQuitting(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		for _, size := range [][2]int{{80, 20}, {20, 5}} {
			h := newHarness(t, apptest.NewFake(apptest.Programs()), size[0], size[1])
			h.press(key)
			if !h.quit {
				t.Errorf("%s in %v did not quit", key, size)
			}
		}
	}
}

func TestTheViewBeforeTheSizeIsKnown(t *testing.T) {
	m := New(apptest.NewFake(nil), Options{})
	v := m.View()
	if v.Content != "" || !v.AltScreen || v.MouseMode != tea.MouseModeNone {
		t.Errorf("view = %+v", v)
	}
}

// colorCodes returns the color parameters of the escape sequences in s.
func colorCodes(s string) []string {
	var codes []string
	for _, seq := range sgr.FindAllString(s, -1) {
		for _, p := range strings.Split(strings.Trim(seq, "\x1b[m"), ";") {
			n, err := strconv.Atoi(p)
			if err == nil && (n >= 30 && n <= 49 || n >= 90 && n <= 107) {
				codes = append(codes, p)
			}
		}
	}
	return codes
}

func TestNoColor(t *testing.T) {
	for _, noColor := range []bool{false, true} {
		m := New(apptest.NewFake(apptest.Programs()), Options{NoColor: noColor})
		h := &harness{t: t, m: m}
		h.do(m.Init())
		h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
		h.send(programsMsg{err: errors.New("TestListFailed", "broken")}) // a failure line in color
		content := m.View().Content
		codes := colorCodes(content)
		if noColor && len(codes) != 0 {
			t.Errorf("colors %v with NO_COLOR", codes)
		}
		if !noColor && len(codes) == 0 {
			t.Errorf("no colors without NO_COLOR")
		}
		if !strings.Contains(content, "\x1b[7m") {
			t.Errorf("the selection is not reversed (NO_COLOR %v): %q", noColor, content)
		}
	}
}

func TestTheRouteOfReadingTheList(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.FailPrograms(func() error {
		return errors.New("TestListFailed", "the database is broken")
	})
	m := New(fake, Options{Context: context.Background()})
	cmd := m.Init() // errors.Async is called here, on the UI thread
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	msg := (<-done).(programsMsg)
	errtest.Route(t, msg.err, "TestTheRouteOfReadingTheList->Model.Init->Model.loadPrograms->Model.loadPrograms.func1->Fake.Programs->", "TestListFailed")
}

func TestCut(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"viewer", 10, "viewer"},
		{"viewer", 6, "viewer"},
		{"viewer", 5, "view…"},
		{"viewer", 1, "…"},
		{"viewer", 0, ""},
		{"漢字漢字", 5, "漢字…"},
		{"漢字漢字", 4, "漢…"},
		{"", 3, ""},
	}
	for _, tt := range tests {
		if got := cut(tt.in, tt.width); got != tt.want {
			t.Errorf("cut(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

func TestCount(t *testing.T) {
	for n, want := range map[int]string{0: "no programs", 1: "1 program", 7: "7 programs"} {
		if got := count(n, "program", "programs"); got != want {
			t.Errorf("count(%d) = %q, want %q", n, got, want)
		}
	}
}
