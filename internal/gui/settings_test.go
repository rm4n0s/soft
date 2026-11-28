package gui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// testVersion is the version the tests give the app, so that a golden does not change with
// the version that is being developed.
const testVersion = "1.2.3"

// openSettings opens the Settings page and waits until it shows the settings and the folders.
func openSettings(t *testing.T, tester *gluttertest.Tester, s *softState) {
	t.Helper()
	tester.Tap(gluttertest.ByText("Settings"))
	testutil.Settle(t, tester, func() bool { return s.settingsLoaded && s.programsDir != "" })
}

// sets returns the settings the fake was asked to set.
func sets(fake *apptest.Fake) []string {
	var out []string
	for _, c := range fake.Calls() {
		if strings.HasPrefix(c, "Set ") {
			out = append(out, c)
		}
	}
	return out
}

func TestSettingsGolden(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "settings"
		if dark {
			name += "-dark"
		}
		t.Run(name, func(t *testing.T) {
			fake := apptest.NewFake(nil)
			fake.SetIOSTeam(app.IOSTeamInfo{Team: apptest.FakeTeam, Found: []string{apptest.FakeTeam}})
			if err := fake.SetLastCheck(context.Background(), apptest.Now.Add(-3*time.Hour)); err != nil {
				t.Fatal(err)
			}
			tester := testutil.New(t, 900, 2400) // the whole page
			if dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, fake)
			openSettings(t, tester, s)
			tester.MatchesGolden(name)
		})
	}
}

func TestEachSetting(t *testing.T) {
	tests := []struct {
		name string
		tap  string
		want string
	}{
		{name: "the tray", tap: "Keep in the system tray", want: "Set tray.enabled true"},
		{name: "start at login", tap: "Start at login", want: "Set login.start true"},
		{name: "notifications", tap: "Notify about updates", want: "Set notify.updates false"},
		{name: "on start", tap: "When an app starts", want: "Set updates.check onStart"},
		{name: "daily", tap: "Every day", want: "Set updates.check daily"},
		{name: "weekly", tap: "Every week", want: "Set updates.check weekly"},
		{name: "light", tap: "Light", want: "Set ui.theme light"},
		{name: "dark", tap: "Dark", want: "Set ui.theme dark"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.NewFake(nil)
			tester := testutil.New(t, 900, 900)
			s := pump(t, tester, fake)
			openSettings(t, tester, s)
			tester.Tap(gluttertest.ByText(tt.tap))
			testutil.Settle(t, tester, func() bool { return len(sets(fake)) == 1 && s.settingsLoaded })
			if got := sets(fake); !slices.Equal(got, []string{tt.want}) {
				t.Errorf("sets = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTheThemeTakesEffectAtOnce(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	tester.Tap(gluttertest.ByText("Dark"))
	testutil.Settle(t, tester, func() bool { return s.settings.String(settings.UITheme) == settings.ThemeDark })
	if s.themeMode() != m.ThemeModeDark {
		t.Errorf("theme mode %v", s.themeMode())
	}
	bc := tester.Element(gluttertest.ByText("Appearance"))
	if got := m.ThemeOf(bc).ColorScheme.Brightness(); got != ui.BrightnessDark {
		t.Errorf("brightness %v after choosing dark", got)
	}
	tester.MatchesGolden("settings-chosen-dark")
	tester.Tap(gluttertest.ByText("Light"))
	testutil.Settle(t, tester, func() bool { return s.settings.String(settings.UITheme) == settings.ThemeLight })
	if s.themeMode() != m.ThemeModeLight {
		t.Errorf("theme mode %v", s.themeMode())
	}
}

func TestASettingThatCannotBeChanged(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.OnSet = func(ctx context.Context, key string, value any) error {
		return errors.New("TestSetFailed", "gsoft is not installed: install it first")
	}
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	tester.Tap(gluttertest.ByText("Start at login"))
	testutil.Settle(t, tester, func() bool { return s.lastErr != nil })
	errtest.Route(t, s.lastErr, "softState.set->", "->Fake.Set->", "TestSetFailed")
	finds(t, tester, "gsoft is not installed: install it first")
	if s.settings.Bool(settings.LoginStart) {
		t.Error("the switch shows a setting that was not saved")
	}
}

func TestTheTraySwitchWithoutATray(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	s.SetState(func() { s.trayAvailable = false })
	tester.PumpAndSettle()
	finds(t, tester, "This desktop shows no tray icons, so the desktop app cannot stay in one.")
	tester.Tap(gluttertest.ByText("Keep in the system tray"))
	tester.PumpAndSettle()
	if got := sets(fake); len(got) != 0 {
		t.Errorf("sets = %q without a tray", got)
	}
}

func TestSettingsAreReadAgainWithTheFocus(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	if err := fake.Set(context.Background(), settings.UpdatesCheck, settings.CheckWeekly); err != nil {
		t.Fatal(err)
	}
	tester.SetLifecycleState(ui.AppLifecycleStateInactive)
	tester.SetLifecycleState(ui.AppLifecycleStateResumed)
	testutil.Settle(t, tester, func() bool { return s.settings.String(settings.UpdatesCheck) == settings.CheckWeekly })
}

func TestSettingsThatCannotBeRead(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.OnSettings = func(ctx context.Context) (settings.Snapshot, error) {
		return settings.Snapshot{}, errors.New("TestSettingsFailed", "the database is broken")
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tester.Tap(gluttertest.ByText("Settings"))
	testutil.Settle(t, tester, func() bool { return s.settingsFailure != "" && s.programsDir != "" })
	finds(t, tester, "the database is broken")
	finds(t, tester, "/home/user/go/bin")
}

func TestTheFoldersAndTheVersion(t *testing.T) {
	tester := testutil.New(t, 900, 2400) // the whole page, the folders and the version at its end
	s := pump(t, tester, apptest.NewFake(nil))
	openSettings(t, tester, s)
	for _, text := range []string{"/home/user/go/bin", "/home/user/.local/share", "/home/user/.local/state/soft", "Soft " + testVersion} {
		finds(t, tester, text)
	}
}
