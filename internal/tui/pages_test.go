package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
)

func TestDetailsGolden(t *testing.T) {
	tests := []struct {
		name          string
		keys          []string
		width, height int
	}{
		{name: "details-editor", keys: []string{"enter"}, width: 80, height: 24},
		{name: "details-lint", keys: []string{"down", "enter"}, width: 80, height: 24},
		{name: "details-notes", keys: []string{"down", "down", "enter"}, width: 80, height: 24},
		{name: "details-tool", keys: []string{"down", "down", "down", "enter"}, width: 80, height: 24},
		{name: "details-viewer-smallest", keys: []string{"end", "enter"}, width: MinWidth, height: MinHeight},
		{name: "details-viewer-scrolled", keys: []string{"end", "enter", "end"}, width: MinWidth, height: MinHeight},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, apptest.NewFake(apptest.Programs()), tt.width, tt.height)
			h.press(tt.keys...)
			h.checkSize(tt.width, tt.height)
			golden(t, tt.name, h.screen())
		})
	}
}

func TestDetailsKeys(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, MinWidth, MinHeight)
	h.press("enter")
	if h.m.mode != modeDetails || h.m.details != "editor" {
		t.Fatalf("mode %d, details %q", h.m.mode, h.m.details)
	}
	h.press("down", "down")
	if h.m.detailsOffset != 2 {
		t.Errorf("offset %d after two downs", h.m.detailsOffset)
	}
	h.press("end", "pgdown")
	last := len(h.m.detailsPage().lines) - h.m.pageRows()
	if h.m.detailsOffset != last {
		t.Errorf("offset %d at the end, want %d", h.m.detailsOffset, last)
	}
	h.press("enter") // back, as Esc
	if h.m.mode != modeList {
		t.Errorf("mode %d after Enter on the details", h.m.mode)
	}
	h.press("enter", "esc")
	if h.m.mode != modeList {
		t.Errorf("mode %d after Esc", h.m.mode)
	}
	h.press("enter", "i") // no install from the details
	calls(t, fake)
	h.press("q")
	if !h.quit {
		t.Error("q on the details did not quit")
	}
}

func TestDetailsOfAProgramThatWentAway(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 20)
	h.press("enter")
	fake.SetPrograms(apptest.Programs()[1:])
	h.do(h.m.loadPrograms())
	golden(t, "details-gone", h.screen())
}

func TestDetailsOfAnEmptyList(t *testing.T) {
	h := newHarness(t, apptest.NewFake(nil), 80, 20)
	h.press("enter")
	if h.m.mode != modeList {
		t.Errorf("mode %d: details without a program", h.m.mode)
	}
}

func TestHelpGolden(t *testing.T) {
	h := newHarness(t, apptest.NewFake(apptest.Programs()), 80, 24)
	h.press("?")
	golden(t, "help", h.screen())
	h.send(teaSize(MinWidth, MinHeight))
	h.press("pgdown")
	h.checkSize(MinWidth, MinHeight)
	golden(t, "help-smallest-scrolled", h.screen())
	h.press("?")
	if h.m.mode != modeList {
		t.Errorf("mode %d after ? on the help", h.m.mode)
	}
}

func TestSettingsGolden(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 24)
	h.press("s")
	golden(t, "settings", h.screen())
	h.press("down", "down", "enter")
	golden(t, "settings-changed", h.screen())
	h.send(teaSize(MinWidth, MinHeight))
	h.checkSize(MinWidth, MinHeight)
	golden(t, "settings-smallest", h.screen())
}

func TestChangingSettings(t *testing.T) {
	tests := []struct {
		name string
		keys []string
		want []string // the calls of Set
	}{
		{name: "a switch flips", keys: []string{"enter"}, want: []string{"Set tray.enabled true"}},
		{name: "space flips it too", keys: []string{"space", "space"}, want: []string{"Set tray.enabled true", "Set tray.enabled false"}},
		{
			name: "a choice cycles", keys: []string{"down", "down", "enter", "enter", "enter", "enter"},
			want: []string{"Set updates.check onStart", "Set updates.check daily", "Set updates.check weekly", "Set updates.check never"},
		},
		{name: "the last setting", keys: []string{"end", "enter"}, want: []string{"Set ui.theme light"}},
		{name: "up and home stop at the first", keys: []string{"up", "down", "home", "enter"}, want: []string{"Set tray.enabled true"}},
		{name: "down stops at the last", keys: []string{"down", "down", "down", "down", "down", "down", "enter"}, want: []string{"Set ui.theme light"}},
		{name: "a notification switch", keys: []string{"down", "down", "down", "enter"}, want: []string{"Set notify.updates false"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.NewFake(nil)
			h := newHarness(t, fake, 80, 24)
			h.press("s")
			h.press(tt.keys...)
			var sets []string
			for _, c := range fake.Calls() {
				if strings.HasPrefix(c, "Set ") {
					sets = append(sets, c)
				}
			}
			if !slices.Equal(sets, tt.want) {
				t.Errorf("sets = %q, want %q", sets, tt.want)
			}
		})
	}
}

func TestTheSettingsPageReadsTheSettingsAgain(t *testing.T) {
	fake := apptest.NewFake(nil)
	h := newHarness(t, fake, 80, 24)
	if err := fake.Set(context.Background(), settings.UITheme, settings.ThemeDark); err != nil {
		t.Fatal(err)
	}
	h.press("s")
	if got := h.m.settings.String(settings.UITheme); got != settings.ThemeDark {
		t.Errorf("theme %q: a change by another program did not reach the page", got)
	}
	h.press("esc")
	if h.m.mode != modeList {
		t.Errorf("mode %d after Esc", h.m.mode)
	}
	h.press("s", "s")
	if h.m.mode != modeList {
		t.Errorf("mode %d after s on the settings", h.m.mode)
	}
	h.press("s", "q")
	if !h.quit {
		t.Error("q on the settings did not quit")
	}
}

func TestASettingThatFails(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.OnSet = func(ctx context.Context, key string, value any) error {
		return errors.New("TestSetFailed", "gsoft is not installed: install it first")
	}
	h := newHarness(t, fake, 80, 24)
	h.press("s", "down", "enter")
	golden(t, "settings-failed", h.screen())
	errtest.Route(t, h.m.lastErr, "Model.set->Model.set.func1->Fake.Set->", "TestSetFailed")
	h.press("down")
	if len(h.m.notice) != 0 {
		t.Errorf("the failure stays after a key: %v", h.m.notice)
	}
}

func TestSettingsThatCannotBeRead(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.OnSettings = func(ctx context.Context) (settings.Snapshot, error) {
		return settings.Snapshot{}, errors.New("TestSettingsFailed", "the database is broken")
	}
	h := newHarness(t, fake, 80, 24)
	if len(h.m.notice) != 1 {
		t.Errorf("notice at the start = %v", h.m.notice)
	}
	h.press("down") // the notice goes
	h.send(tickMsg{})
	if len(h.m.notice) != 0 {
		t.Errorf("a failed read on a tick is said: %v", h.m.notice)
	}
	h.press("s", "enter")
	golden(t, "settings-unreadable", h.screen())
	for _, c := range fake.Calls() {
		if strings.HasPrefix(c, "Set ") {
			t.Errorf("%s without settings", c)
		}
	}
}

// clock is a fake clock that a test moves.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func TestChecksThatTheSettingStarts(t *testing.T) {
	hour := time.Hour
	tests := []struct {
		name      string
		check     string
		lastCheck time.Duration // before now; 0 is never
		ticks     []time.Duration
		want      int // checks started
	}{
		{name: "never", check: settings.CheckNever, ticks: []time.Duration{48 * hour}, want: 0},
		{name: "on start", check: settings.CheckOnStart, lastCheck: hour, ticks: []time.Duration{48 * hour}, want: 1},
		{name: "daily, never checked", check: settings.CheckDaily, want: 1},
		{name: "daily, checked an hour ago", check: settings.CheckDaily, lastCheck: hour, want: 0},
		{name: "daily, checked a day ago", check: settings.CheckDaily, lastCheck: 24 * hour, want: 1},
		{name: "daily, the time comes while it runs", check: settings.CheckDaily, lastCheck: 23 * hour, ticks: []time.Duration{30 * time.Minute, 30 * time.Minute, 30 * time.Minute}, want: 1},
		{name: "daily, every day", check: settings.CheckDaily, ticks: []time.Duration{23 * hour, hour, 24 * hour}, want: 3},
		{name: "weekly, checked six days ago", check: settings.CheckWeekly, lastCheck: 6 * 24 * hour, ticks: []time.Duration{23 * hour, hour}, want: 1},
		{name: "weekly, checked a week ago", check: settings.CheckWeekly, lastCheck: 7 * 24 * hour, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &clock{now: apptest.Now}
			fake := apptest.NewFake(apptest.Programs())
			ctx := context.Background()
			if err := fake.Set(ctx, settings.UpdatesCheck, tt.check); err != nil {
				t.Fatal(err)
			}
			if tt.lastCheck != 0 {
				if err := fake.SetLastCheck(ctx, c.now.Add(-tt.lastCheck)); err != nil {
					t.Fatal(err)
				}
			}
			h := wrap(t, fake, New(fake, Options{NoColor: true, Now: c.Now}))
			h.do(h.m.Init())
			h.send(teaSize(80, 20))
			for _, d := range tt.ticks {
				c.now = c.now.Add(d)
				h.send(tickMsg{})
			}
			checks := 0
			for _, call := range fake.Calls() {
				if call == "Check" {
					checks++
				}
			}
			if checks != tt.want {
				t.Errorf("%d checks, want %d; calls %q", checks, tt.want, fake.Calls())
			}
		})
	}
}

func TestACheckThatTheSettingStartsGolden(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	if err := fake.Set(context.Background(), settings.UpdatesCheck, settings.CheckOnStart); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, fake, 80, 20)
	calls(t, fake, "Set updates.check onStart", "SetLastCheck "+apptest.Now.Format(time.RFC3339), "Check")
	golden(t, "auto-check", h.screen())
	h.press("s")
	if !strings.Contains(h.screen(), "It last looked just now.") {
		t.Errorf("the settings do not say the last check:\n%s", h.screen())
	}
}

func TestNoCheckWhileAnOperationRuns(t *testing.T) {
	c := &clock{now: apptest.Now}
	fake := apptest.NewFake(apptest.Programs())
	if err := fake.Set(context.Background(), settings.UpdatesCheck, settings.CheckDaily); err != nil {
		t.Fatal(err)
	}
	if err := fake.SetLastCheck(context.Background(), c.now); err != nil {
		t.Fatal(err)
	}
	h := wrap(t, fake, New(fake, Options{NoColor: true, Now: c.Now}))
	h.do(h.m.Init())
	h.send(teaSize(80, 20))
	fake.Hold()
	h.pressNoWait("end", "u")
	h.until(func() bool { return h.m.op != nil && len(h.m.op.output) == 1 })
	c.now = c.now.Add(25 * time.Hour)
	snap, err := fake.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.sendNoWait(settingsMsg{snap: snap, why: forTick}) // what a tick reads
	if h.m.op == nil || h.m.op.title != "updating viewer" {
		t.Errorf("the running operation is %+v", h.m.op)
	}
	fake.Release()
	h.settle()
	if slices.Contains(fake.Calls(), "Check") {
		t.Errorf("a check started while an update ran: %q", fake.Calls())
	}
	h.send(tickMsg{}) // the next tick, with nothing running, checks
	if !slices.Contains(fake.Calls(), "Check") {
		t.Errorf("no check on the next tick: %q", fake.Calls())
	}
}

func TestACheckThatTheSettingStartsCannotRecordItsTime(t *testing.T) {
	fake := &failingLastCheck{Fake: apptest.NewFake(apptest.Programs())}
	if err := fake.Set(context.Background(), settings.UpdatesCheck, settings.CheckOnStart); err != nil {
		t.Fatal(err)
	}
	m := New(fake, Options{NoColor: true, Now: func() time.Time { return apptest.Now }})
	h := wrap(t, fake.Fake, m)
	h.do(m.Init())
	errtest.Route(t, m.lastErr, "Model.startAutoCheck.func1->failingLastCheck.SetLastCheck", "TestLastCheckFailed")
	if slices.Contains(fake.Calls(), "Check") {
		t.Error("the check ran without its time recorded")
	}
}

// failingLastCheck is the fake application whose SetLastCheck fails.
type failingLastCheck struct{ *apptest.Fake }

func (f *failingLastCheck) SetLastCheck(ctx context.Context, t time.Time) error {
	return errors.New("TestLastCheckFailed", "the database is read-only")
}

func TestCheckDue(t *testing.T) {
	now := apptest.Now
	for _, tt := range []struct {
		check   string
		last    time.Time
		atStart bool
		want    bool
	}{
		{settings.CheckNever, time.Time{}, true, false},
		{settings.CheckOnStart, now, true, true},
		{settings.CheckOnStart, time.Time{}, false, false},
		{settings.CheckDaily, now.Add(-24 * time.Hour), false, true},
		{settings.CheckDaily, now.Add(-24*time.Hour + time.Second), false, false},
		{settings.CheckWeekly, now.Add(-7 * 24 * time.Hour), true, true},
		{"newer", time.Time{}, true, false},
	} {
		saved := map[string]string{settings.UpdatesCheck: `"` + tt.check + `"`}
		if !tt.last.IsZero() {
			saved[settings.LastCheck] = settings.EncodeLastCheck(tt.last)
		}
		snap, _ := settings.FromSaved(saved)
		if got := checkDue(snap, now, tt.atStart); got != tt.want {
			t.Errorf("checkDue(%s, %v, %v) = %v, want %v", tt.check, tt.last, tt.atStart, got, tt.want)
		}
	}
}

func TestValueWords(t *testing.T) {
	for v, want := range map[any]string{true: "on", false: "off", settings.CheckDaily: app.ChoiceWords(settings.CheckDaily), 3: ""} {
		if got := valueWords(v); got != want {
			t.Errorf("valueWords(%v) = %q, want %q", v, got, want)
		}
	}
}
