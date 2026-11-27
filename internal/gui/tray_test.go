package gui

import (
	"bytes"
	"context"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/desktop"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// useLinux makes the framework behave as on the Linux desktop, whose tray and notifications the
// app uses: the tests default to another platform.
func useLinux(t *testing.T) {
	t.Helper()
	if !foundation.DebugMode {
		t.Skip("the platform override is a debug-only feature of Glutter")
	}
	foundation.SetDebugDefaultTargetPlatformOverride(foundation.Some(foundation.TargetPlatformLinux))
	t.Cleanup(func() { foundation.SetDebugDefaultTargetPlatformOverride(foundation.None[foundation.TargetPlatform]()) })
}

// testClock is a clock that a test moves.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// trayApp is the app on a fake desktop, with what a test drives it with.
type trayApp struct {
	t      *testing.T
	tester *gluttertest.Tester
	fd     *gluttertest.FakeDesktop
	fake   *apptest.Fake
	s      *softState
	clock  *testClock
	ticks  chan time.Time
	shows  chan struct{}
}

// newTrayApp starts the app on a fake desktop with the settings given, and waits until it has
// read them (and the tray icon is registered, when the tray is on); before changes the fake
// desktop before the app starts.
func newTrayApp(t *testing.T, saved map[string]any, opts Options, before ...func(*gluttertest.FakeDesktop)) *trayApp {
	t.Helper()
	useLinux(t)
	a := &trayApp{t: t, fake: fakeWithIcons(t), clock: &testClock{now: apptest.Now}, ticks: make(chan time.Time), shows: make(chan struct{})}
	for key, value := range saved {
		if err := a.fake.Set(context.Background(), key, value); err != nil {
			t.Fatal(err)
		}
	}
	a.tester, a.fd = testutil.NewWithDesktop(t, 900, 600)
	for _, f := range before {
		f(a.fd)
	}
	opts.Now, opts.Version, opts.Ticks, opts.Shows = a.clock.Now, testVersion, a.ticks, a.shows
	a.tester.PumpWidget(NewSoft(a.fake, opts))
	a.settle(func() bool { return a.s.started })
	if a.s.settings.Bool(settings.TrayEnabled) {
		a.fd.WaitFor("the tray icon", a.fd.TrayRegistered)
	}
	return a
}

// settle pumps until cond holds and no work runs. It does not wait for the images: a hidden
// window draws none.
func (a *trayApp) settle(cond func() bool) {
	a.t.Helper()
	testutil.WaitFor(a.t, a.tester, "the work to end", func() bool {
		a.s = state(a.tester)
		return cond() && a.s.op == nil && !a.s.reading && a.s.settingsReads == 0
	})
	a.tester.Pump(time.Second)
}

// tick is a minute of the app's timer, after the clock moved by d.
func (a *trayApp) tick(d time.Duration) {
	a.t.Helper()
	a.clock.advance(d)
	a.s.tick()
	a.settle(func() bool { return true })
}

// hidden says whether the window is hidden.
func (a *trayApp) hidden() bool { return a.tester.WindowHidden(a.tester.View.ViewID()) }

// checks counts the checks the fake was asked for.
func (a *trayApp) checks() int {
	n := 0
	for _, c := range a.fake.Calls() {
		if c == "Check" {
			n++
		}
	}
	return n
}

func TestTheTrayIconAndItsMenu(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
	if got, want := a.fd.TrayMenu(), []string{"Show", "Check for updates", "Update all", "-", "Quit"}; !reflect.DeepEqual(got, want) {
		t.Errorf("menu = %q, want %q", got, want)
	}
	if got := a.fd.TrayProperty("Title"); got != "Soft" {
		t.Errorf("Title = %v", got)
	}
	if got := a.fd.TrayProperty("Status"); got != "NeedsAttention" {
		t.Errorf("Status = %v with an update available", got)
	}
	a.fd.ClickTrayMenuItem("Update all")
	a.settle(func() bool { return a.checks() == 0 && slices.Contains(a.fake.Calls(), "Update") })
	a.tester.Pump()
	if got := a.fd.TrayProperty("Status"); got != "Active" {
		t.Errorf("Status = %v once nothing is outdated", got)
	}
	if got := a.fd.TrayMenu(); slices.Contains(got, "Update all") {
		t.Errorf("menu = %q once nothing is outdated", got)
	}
	a.fd.ClickTrayMenuItem("Check for updates")
	a.settle(func() bool { return a.checks() == 1 })
}

func TestTheCloseButton(t *testing.T) {
	t.Run("with the tray it hides the window", func(t *testing.T) {
		a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
		view := a.tester.View.ViewID()
		if a.tester.Dispatcher().RequestClose(view) {
			t.Error("the window was allowed to close")
		}
		if !a.hidden() || a.tester.ExitRequests() != 0 {
			t.Errorf("hidden %v, %d exit requests", a.hidden(), a.tester.ExitRequests())
		}
		a.fd.ActivateTray()
		a.tester.Pump()
		if a.hidden() {
			t.Error("a click on the icon did not show the window")
		}
		a.tester.Dispatcher().RequestClose(view)
		a.fd.ClickTrayMenuItem("Show")
		a.tester.Pump()
		if a.hidden() {
			t.Error("Show did not show the window")
		}
	})
	t.Run("without the tray it quits", func(t *testing.T) {
		a := newTrayApp(t, nil, Options{})
		if !a.tester.Dispatcher().RequestClose(a.tester.View.ViewID()) {
			t.Error("the window was not allowed to close")
		}
		if a.hidden() {
			t.Error("the window was hidden without a tray")
		}
	})
	t.Run("without a tray on the desktop it quits", func(t *testing.T) {
		a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
		a.s.trayUnavailable()
		a.tester.Pump()
		if !a.tester.Dispatcher().RequestClose(a.tester.View.ViewID()) {
			t.Error("the window was not allowed to close")
		}
	})
}

func TestQuittingWhileAnOperationRuns(t *testing.T) {
	for _, tt := range []struct {
		name     string
		close    func(a *trayApp)
		answer   string
		wantExit int
	}{
		{name: "the close button, kept", close: func(a *trayApp) { a.tester.Dispatcher().RequestClose(a.tester.View.ViewID()) }, answer: "Keep it running"},
		{name: "the close button, quit", close: func(a *trayApp) { a.tester.Dispatcher().RequestClose(a.tester.View.ViewID()) }, answer: "Quit", wantExit: 1},
		{name: "the tray's Quit", close: func(a *trayApp) { a.fd.ClickTrayMenuItem("Quit") }, answer: "Quit", wantExit: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			saved := map[string]any{}
			if strings.Contains(tt.name, "tray") {
				saved[settings.TrayEnabled] = true
			}
			a := newTrayApp(t, saved, Options{})
			a.fake.Hold()
			a.tester.Tap(gluttertest.At(gluttertest.ByText("Update"), 1))
			testutil.WaitFor(t, a.tester, "the update", func() bool { return a.s.op != nil && len(a.s.op.output) == 1 })
			tt.close(a)
			a.tester.Pump(time.Second)
			finds(t, a.tester, "An update is running. Quit and cancel it?")
			if tt.name == "the close button, kept" {
				a.tester.MatchesGolden("quit-question")
			}
			a.tester.Tap(gluttertest.ByText(tt.answer))
			a.tester.Pump(time.Second)
			if tt.wantExit == 0 {
				a.fake.Release()
			}
			a.settle(func() bool { return true })
			if got := a.tester.ExitRequests(); got != tt.wantExit {
				t.Errorf("%d exit requests, want %d", got, tt.wantExit)
			}
		})
	}
}

func TestTheTraysQuit(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
	a.tester.Dispatcher().RequestClose(a.tester.View.ViewID()) // hidden
	a.fd.ClickTrayMenuItem("Quit")
	if got := a.tester.ExitRequests(); got != 1 {
		t.Errorf("%d exit requests, want 1", got)
	}
}

func TestTurningTheTrayOffShowsTheWindow(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
	a.tester.Dispatcher().RequestClose(a.tester.View.ViewID())
	if err := a.fake.Set(context.Background(), settings.TrayEnabled, false); err != nil {
		t.Fatal(err)
	}
	a.s.loadSettings(nil)
	a.settle(func() bool { return !a.s.settings.Bool(settings.TrayEnabled) })
	if a.hidden() {
		t.Error("the window stays hidden without a tray")
	}
}

func TestATrayThatTheDesktopDoesNotShow(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
	a.tester.Dispatcher().RequestClose(a.tester.View.ViewID())
	var logs bytes.Buffer
	watch := &trayWatch{}
	watch.listen(a.s.trayUnavailable)
	report := watch.report(slog.New(slog.NewTextHandler(&logs, nil)))
	report(errors.New(desktop.TagTrayUnavailable, "no watcher"))
	report(errors.New("TestSomethingElse", "else"))
	a.tester.PumpAndSettle()
	if a.hidden() || a.s.trayAvailable {
		t.Errorf("hidden %v, tray available %v after TrayUnavailable", a.hidden(), a.s.trayAvailable)
	}
	if !strings.Contains(logs.String(), "TestSomethingElse") || strings.Contains(logs.String(), "no watcher") {
		t.Errorf("log = %q", logs.String())
	}
	(&trayWatch{}).report(slog.New(slog.DiscardHandler))(errors.New("TrayUnavailable", "nobody listens")) // no listener yet
}

func TestAskingWhetherTheDesktopShowsTrayIcons(t *testing.T) {
	for _, tt := range []struct {
		name   string
		before func(*gluttertest.FakeDesktop)
		want   bool
	}{
		{name: "a desktop that shows them", before: func(*gluttertest.FakeDesktop) {}, want: true},
		{name: "a desktop without a tray", before: (*gluttertest.FakeDesktop).DisableTray, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := newTrayApp(t, nil, Options{askTray: true}, tt.before)
			a.settle(func() bool { return a.s.trayAsked })
			if a.s.trayAvailable != tt.want {
				t.Errorf("tray available %v, want %v", a.s.trayAvailable, tt.want)
			}
		})
	}
}

func TestStartingInTheBackground(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{Background: true})
	if !a.hidden() {
		t.Error("--background with the tray left the window on the screen")
	}
	b := newTrayApp(t, nil, Options{Background: true})
	if b.hidden() {
		t.Error("--background without the tray hid the window")
	}
}

func TestAnotherGsoftShowsTheWindow(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.TrayEnabled: true}, Options{})
	a.tester.Dispatcher().RequestClose(a.tester.View.ViewID())
	a.shows <- struct{}{}
	testutil.WaitFor(t, a.tester, "the window to come back", func() bool { return !a.hidden() })
}

func TestChecksThatTheSettingStarts(t *testing.T) {
	hour := time.Hour
	tests := []struct {
		name       string
		check      string
		notify     bool
		lastCheck  time.Duration
		ticks      []time.Duration
		wantChecks int
	}{
		{name: "never", check: settings.CheckNever, ticks: []time.Duration{48 * hour}},
		{name: "on start", check: settings.CheckOnStart, notify: true, ticks: []time.Duration{48 * hour}, wantChecks: 1},
		{name: "daily, at the start and a day later", check: settings.CheckDaily, notify: true, ticks: []time.Duration{hour, 23 * hour}, wantChecks: 2},
		{name: "daily, checked an hour ago", check: settings.CheckDaily, notify: true, lastCheck: hour, ticks: []time.Duration{22 * hour, hour}, wantChecks: 1},
		{name: "weekly", check: settings.CheckWeekly, notify: true, lastCheck: 6 * 24 * hour, ticks: []time.Duration{24 * hour}, wantChecks: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			saved := map[string]any{settings.UpdatesCheck: tt.check, settings.NotifyUpdates: tt.notify}
			useLinux(t)
			a := newTrayAppWithLastCheck(t, saved, tt.lastCheck)
			for _, d := range tt.ticks {
				a.tick(d)
			}
			if got := a.checks(); got != tt.wantChecks {
				t.Errorf("%d checks, want %d (calls %q)", got, tt.wantChecks, a.fake.Calls())
			}
			if tt.wantChecks > 0 {
				a.fd.WaitFor("the notification", func() bool { return len(a.fd.Notifications()) > 0 })
				n := a.fd.Notifications()[0]
				if n.Summary != "Soft" || n.Body != "1 update is available" {
					t.Errorf("notification %q: %q", n.Summary, n.Body)
				}
			}
		})
	}
}

// newTrayAppWithLastCheck starts the app with the time of the last check that the setting
// started, before now.
func newTrayAppWithLastCheck(t *testing.T, saved map[string]any, lastCheck time.Duration) *trayApp {
	t.Helper()
	if lastCheck == 0 {
		return newTrayApp(t, saved, Options{})
	}
	saved[settings.LastCheck] = nil // set below, through SetLastCheck
	delete(saved, settings.LastCheck)
	a := &trayApp{}
	_ = a
	fake := fakeWithIcons(t)
	if err := fake.SetLastCheck(context.Background(), apptest.Now.Add(-lastCheck)); err != nil {
		t.Fatal(err)
	}
	return newTrayAppOver(t, fake, saved, Options{})
}

// newTrayAppOver is newTrayApp over a fake application that the test made.
func newTrayAppOver(t *testing.T, fake *apptest.Fake, saved map[string]any, opts Options) *trayApp {
	t.Helper()
	useLinux(t)
	a := &trayApp{t: t, fake: fake, clock: &testClock{now: apptest.Now}, ticks: make(chan time.Time), shows: make(chan struct{})}
	for key, value := range saved {
		if err := a.fake.Set(context.Background(), key, value); err != nil {
			t.Fatal(err)
		}
	}
	a.tester, a.fd = testutil.NewWithDesktop(t, 900, 600)
	opts.Now, opts.Version, opts.Ticks, opts.Shows = a.clock.Now, testVersion, a.ticks, a.shows
	a.tester.PumpWidget(NewSoft(a.fake, opts))
	a.settle(func() bool { return a.s.started })
	return a
}

func TestTheNotificationOfACheck(t *testing.T) {
	t.Run("a click shows the window", func(t *testing.T) {
		a := newTrayApp(t, map[string]any{settings.TrayEnabled: true, settings.UpdatesCheck: settings.CheckOnStart}, Options{Background: true})
		a.fd.WaitFor("the notification", func() bool { return len(a.fd.Notifications()) == 1 })
		if !a.hidden() {
			t.Fatal("the window is not hidden")
		}
		a.fd.InvokeNotificationAction(a.fd.Notifications()[0].ID, "default")
		a.fd.WaitFor("the window to come back", func() bool { return !a.hidden() })
	})
	t.Run("none without notify.updates", func(t *testing.T) {
		a := newTrayApp(t, map[string]any{settings.UpdatesCheck: settings.CheckOnStart, settings.NotifyUpdates: false}, Options{})
		a.tester.Pump(time.Second)
		if n := len(a.fd.Notifications()); n != 0 || a.checks() != 1 {
			t.Errorf("%d notifications, %d checks", n, a.checks())
		}
	})
	t.Run("none when nothing was found", func(t *testing.T) {
		fake := apptest.NewFake(apptest.Programs()[:2])
		a := newTrayAppOver(t, fake, map[string]any{settings.UpdatesCheck: settings.CheckOnStart}, Options{})
		a.tester.Pump(time.Second)
		if n := len(a.fd.Notifications()); n != 0 || a.checks() != 1 {
			t.Errorf("%d notifications, %d checks", n, a.checks())
		}
	})
	t.Run("none and no dialog when it failed", func(t *testing.T) {
		fake := fakeWithIcons(t)
		fake.OnCheck = func(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error) {
			return nil, errors.New("TestCheckFailed", "no network")
		}
		a := newTrayAppOver(t, fake, map[string]any{settings.UpdatesCheck: settings.CheckOnStart}, Options{})
		a.tester.Pump(time.Second)
		if n := len(a.fd.Notifications()); n != 0 || a.tester.Exists(gluttertest.ByType[*m.AlertDialog]()) {
			t.Errorf("%d notifications, or a dialog, for a failed check", n)
		}
	})
}

func TestNoCheckWhileAnOperationRuns(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.UpdatesCheck: settings.CheckDaily}, Options{})
	if a.checks() != 1 {
		t.Fatalf("%d checks at the start", a.checks())
	}
	a.fake.Hold()
	a.tester.Tap(gluttertest.At(gluttertest.ByText("Update"), 1))
	testutil.WaitFor(t, a.tester, "the update", func() bool { return a.s.op != nil && len(a.s.op.output) == 1 })
	a.clock.advance(25 * time.Hour)
	a.s.tick()
	testutil.WaitFor(t, a.tester, "the tick's settings", func() bool { return a.s.settingsReads == 0 })
	a.fake.Release()
	a.settle(func() bool { return true })
	if a.checks() != 1 {
		t.Errorf("%d checks: one started while an update ran", a.checks())
	}
	a.tick(0) // the next minute, with nothing running, checks
	if a.checks() != 2 {
		t.Errorf("%d checks after the next minute", a.checks())
	}
}

func TestTheTimerTicks(t *testing.T) {
	a := newTrayApp(t, map[string]any{settings.UpdatesCheck: settings.CheckDaily}, Options{})
	a.clock.advance(25 * time.Hour)
	a.ticks <- a.clock.Now()
	a.settle(func() bool { return a.checks() == 2 })
}

func TestACheckThatCannotRecordItsTime(t *testing.T) {
	useLinux(t)
	fake := &failingLastCheck{Fake: fakeWithIcons(t)}
	if err := fake.Set(context.Background(), settings.UpdatesCheck, settings.CheckOnStart); err != nil {
		t.Fatal(err)
	}
	tester := testutil.New(t, 900, 600)
	tester.PumpWidget(NewSoft(fake, Options{Now: func() time.Time { return apptest.Now }, Version: testVersion}))
	var s *softState
	testutil.Settle(t, tester, func() bool { s = state(tester); return s.started && s.op == nil && !s.reading })
	if slices.Contains(fake.Calls(), "Check") {
		t.Error("the check ran without its time recorded")
	}
	if s.lastErr == nil || !strings.Contains(s.lastErr.Error(), "read-only") {
		t.Errorf("lastErr = %v", s.lastErr)
	}
}

// failingLastCheck is the fake application whose SetLastCheck fails.
type failingLastCheck struct{ *apptest.Fake }

func (f *failingLastCheck) SetLastCheck(ctx context.Context, t time.Time) error {
	return errors.New("TestLastCheckFailed", "the database is read-only")
}

var _ = ui.AppExitResponseExit
