package gui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// iosFake is the fake application with the Pixel 9, the fixed iOS devices and the fixed apps on
// each.
func iosFake(t *testing.T) *apptest.Fake {
	fake := phonesFake(t, apptest.Phones()[0])
	fake.SetIOSDevices(apptest.IOSDevices())
	for _, d := range apptest.IOSDevices() {
		fake.SetIOSApps(d.UDID, apptest.IOSDeviceApps(d.UDID, d.Name, d.Simulator))
	}
	return fake
}

// openIOSDevice shows the Phones page and chooses the iOS device udid.
func openIOSDevice(t *testing.T, tester *gluttertest.Tester, s *softState, udid string) {
	t.Helper()
	openPhones(t, tester, s)
	s.choosePhone("ios:" + udid)
	phonesSettle(t, tester, s)
	if d, ok := s.chosenDevice(); !ok || !d.isIOS || d.ios.UDID != udid {
		t.Fatalf("chosen %q, want %s", s.ph.chosen, udid)
	}
}

func TestPhonesWithIOSDevicesGolden(t *testing.T) {
	tests := []struct {
		name string
		udid string
		dark bool
	}{
		{"phones-iphone", apptest.IPhoneUDID, false},
		{"phones-iphone-dark", apptest.IPhoneUDID, true},
		{"phones-simulator", apptest.SimulatorUDID, false},
		{"phones-simulator-dark", apptest.SimulatorUDID, true},
		{"phones-developer-mode", apptest.IPadUDID, false},
		{"phones-developer-mode-dark", apptest.IPadUDID, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			if tt.dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, iosFake(t))
			openIOSDevice(t, tester, s, tt.udid)
			tester.MatchesGolden(tt.name)
		})
	}
}

func TestTheIOSDevicesSayWhatTheyShow(t *testing.T) {
	tests := []struct {
		name  string
		udid  string
		texts []string
		not   []string
	}{
		{"an iPhone", apptest.IPhoneUDID, []string{
			"5 devices", "Clock", "expired", "Editor", "about to expire", "Viewer", "update available (v1.1.0)",
			"notes · v1.3.0 · io.example.Notes · expires in 5 days", "clock · v0.9.0 · io.example.Clock · expired",
		}, []string{"Developer Mode"}},
		{"a Simulator", apptest.SimulatorUDID, []string{"notes · v1.3.0 · io.example.Notes", "Viewer"}, []string{"expires in", "expired", "Renew"}},
		{"Developer Mode off", apptest.IPadUDID, []string{
			"Developer Mode is off on Alex’s iPad. Turn it on in Settings, Privacy & Security, Developer Mode, and let the device restart.",
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			s := pump(t, tester, iosFake(t))
			openIOSDevice(t, tester, s, tt.udid)
			for _, text := range tt.texts {
				finds(t, tester, text)
			}
			for _, text := range tt.not {
				if tester.Exists(gluttertest.ByTextContaining(text)) {
					t.Errorf("%q is shown", text)
				}
			}
		})
	}
}

func TestChoosingAnIOSDeviceInTheMenu(t *testing.T) {
	fake := iosFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	if s.ph.chosen != "android:"+apptest.PixelSerial {
		t.Fatalf("chosen first %q, want the Pixel", s.ph.chosen)
	}
	tap(tester, gluttertest.ByType[*m.DropdownButton[string]]())
	for _, d := range apptest.IOSDevices() {
		finds(t, tester, app.IOSDeviceWords(d))
	}
	finds(t, tester, "Simulator iPhone 17, iOS 27.2") // a Simulator is marked as one
	tap(tester, gluttertest.Last(gluttertest.ByText("Simulator iPhone 17, iOS 27.2")))
	phonesSettle(t, tester, s)
	if s.ph.chosen != "ios:"+apptest.SimulatorUDID {
		t.Fatalf("chosen %q, want the Simulator", s.ph.chosen)
	}
	tap(tester, gluttertest.ByTooltip("Open Notes"))
	phonesSettle(t, tester, s)
	phoneCalls(t, fake, "IOSOpen "+apptest.SimulatorUDID+" notes")
	finds(t, tester, "Started notes on the Simulator iPhone 17.")
}

func TestTheButtonsOnAnIPhone(t *testing.T) {
	iphone := apptest.IPhoneUDID
	tests := []struct {
		name  string
		do    func(t *testing.T, tester *gluttertest.Tester)
		calls []string
		says  string
	}{
		{"check", func(_ *testing.T, tester *gluttertest.Tester) { tap(tester, gluttertest.ByText("Check for updates")) },
			[]string{"IOSCheck " + iphone}, "1 update available, 1 app about to expire, 1 app expired."},
		{"open", func(_ *testing.T, tester *gluttertest.Tester) { tap(tester, gluttertest.ByTooltip("Open Notes")) },
			[]string{"IOSOpen " + iphone + " notes"}, "Started notes on Alex’s iPhone."},
		{"open of an expired app", func(_ *testing.T, tester *gluttertest.Tester) { tap(tester, gluttertest.ByTooltip("Open Clock")) },
			[]string{"IOSOpen " + iphone + " clock"}, "Opening clock on Alex’s iPhone failed"},
		{"remove", func(_ *testing.T, tester *gluttertest.Tester) {
			tap(tester, gluttertest.ByTooltip("Remove Notes"))
			finds(t, tester, "Remove Notes from Alex’s iPhone?")
			finds(t, tester, "The app io.example.Notes and its data on the device are removed.")
			tap(tester, gluttertest.Last(gluttertest.ByText("Remove")))
		}, []string{"IOSRemove " + iphone + " notes"}, "removed notes"},
		{"remove cancelled", func(_ *testing.T, tester *gluttertest.Tester) {
			tap(tester, gluttertest.ByTooltip("Remove Notes"))
			tap(tester, gluttertest.ByText("Cancel"))
		}, nil, "Notes"},
		{"renew", func(t *testing.T, tester *gluttertest.Tester) {
			askBuild(t, tester, gluttertest.First(gluttertest.ByText("Renew"))) // the expired clock comes first
			finds(t, tester, "Renew clock on Alex’s iPhone?")
			tester.Tap(gluttertest.ByText("Build and install"))
		}, []string{"IOSUpdate " + iphone + " clock", "Built clock"}, "renewed clock v0.9.0 on Alex’s iPhone"},
		{"update", func(t *testing.T, tester *gluttertest.Tester) {
			askBuild(t, tester, gluttertest.ByText("Update"))
			finds(t, tester, "Build viewer for Alex’s iPhone?")
			tester.Tap(gluttertest.ByText("Build and install"))
		}, []string{"IOSUpdate " + iphone + " viewer", "Built viewer"}, "updated viewer v1.0.0 -> v1.1.0 on Alex’s iPhone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := iosFake(t)
			tester := testutil.New(t, 900, 600)
			s := pump(t, tester, fake)
			openIOSDevice(t, tester, s, iphone)
			tt.do(t, tester)
			phonesSettle(t, tester, s)
			phoneCalls(t, fake, tt.calls...)
			finds(t, tester, tt.says)
		})
	}
}

func TestInstallOnAnIPhoneInTheWindow(t *testing.T) {
	fake := iosFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openIOSDevice(t, tester, s, apptest.IPhoneUDID)
	tap(tester, gluttertest.ByText("Install on phone…"))
	finds(t, tester, "Install on Alex’s iPhone")
	finds(t, tester, "An application whose soft.toml lists ios; several with spaces")
	if tester.Exists(gluttertest.ByText("Without a menu entry")) {
		t.Error("the install dialog of an iOS device has the switch of a menu entry")
	}
	tester.EnterText(gluttertest.ByType[*m.TextField](), "example.com/maps/cmd/maps@latest")
	tester.PumpAndSettle()
	askBuild(t, tester, gluttertest.Last(gluttertest.ByText("Install")))
	finds(t, tester, "Build maps for Alex’s iPhone?")
	if !tester.Exists(gluttertest.ByTextContaining("sign it with your Apple development team " + apptest.FakeTeam)) {
		t.Error("the question does not name the team")
	}
	tester.MatchesGolden("phones-ios-question")
	tester.Tap(gluttertest.ByText("Build and install"))
	phonesSettle(t, tester, s)
	phoneCalls(t, fake, "IOSInstall "+apptest.IPhoneUDID+" example.com/maps/cmd/maps@latest", "Built maps")
	finds(t, tester, "installed maps v1.0.0 on Alex’s iPhone")
	finds(t, tester, "maps · v1.0.0 · io.example.maps · expires in 7 days")
}

func TestInstallOnTheSimulatorCancelled(t *testing.T) {
	fake := iosFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openIOSDevice(t, tester, s, apptest.SimulatorUDID)
	tap(tester, gluttertest.ByText("Install on phone…"))
	finds(t, tester, "Install on the Simulator iPhone 17")
	tester.EnterText(gluttertest.ByType[*m.TextField](), "example.com/maps/cmd/maps")
	tester.PumpAndSettle()
	askBuild(t, tester, gluttertest.Last(gluttertest.ByText("Install")))
	finds(t, tester, "Build maps for the Simulator iPhone 17?")
	tester.Tap(gluttertest.Last(gluttertest.ByText("Cancel"))) // the dialog's, above the operation's
	phonesSettle(t, tester, s)
	phoneCalls(t, fake, "IOSInstall "+apptest.SimulatorUDID+" example.com/maps/cmd/maps")
	finds(t, tester, nothingBuilt)
	if tester.Exists(gluttertest.ByType[*failureDialog]()) {
		t.Error("a no is shown as a failure")
	}
}

func TestAnIOSBuildQuestionCancelledInTheWindow(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, iosFake(t))
	openPhones(t, tester, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.iosConfirmOn(s.home, &operation{noun: "A test", title: "Testing"})(ctx, app.IOSQuestion{App: "maps"})
	errtest.Route(t, err, "softState.iosConfirmOn.func1.GUIIOSQuestionCancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
}

// TestWhereIOSIsNotSupported lists the phones and opens Settings where iOS is not supported:
// nothing of iOS is said.
func TestWhereIOSIsNotSupported(t *testing.T) {
	fake := phonesFake(t)
	fake.OnIOSDevices = func(context.Context) ([]ios.Device, error) {
		return nil, errors.New(ios.TagNotOnThisSystem, "iOS apps are built and installed on macOS only")
	}
	fake.OnIOSTeam = func(context.Context) (app.IOSTeamInfo, error) {
		return app.IOSTeamInfo{}, errors.New(ios.TagNotOnThisSystem, "iOS apps are built and installed on macOS only")
	}
	tester := testutil.New(t, 900, 2400)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	finds(t, tester, "Connect a phone")
	openSettings(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.teamKnown })
	for _, text := range shownTexts(tester) {
		if strings.Contains(text, "iPhone") || strings.Contains(text, "iOS") || strings.Contains(text, "macOS") || strings.Contains(text, "Xcode") {
			t.Errorf("iOS is spoken of where it is not supported: %q", text)
		}
	}
	tap(tester, gluttertest.ByText("Phones"))
	phonesSettle(t, tester, s)
	for _, text := range shownTexts(tester) {
		if strings.Contains(text, "iPhone") || strings.Contains(text, "Xcode") {
			t.Errorf("the Phones page speaks of iOS where it is not supported: %q", text)
		}
	}
}

func TestOneListingOfDevicesFails(t *testing.T) {
	sdkMissing := func(context.Context) ([]android.Phone, error) {
		return nil, errors.New(android.TagSDKMissing, "the Android SDK is missing", "missing", "adb")
	}
	noXcode := func(context.Context) ([]ios.Device, error) {
		return nil, errors.New(ios.TagXcodeMissing, "Xcode is not installed")
	}
	adbWords := app.Message(errors.New(android.TagSDKMissing, "the Android SDK is missing", "missing", "adb"))
	xcodeWords := app.Message(errors.New(ios.TagXcodeMissing, "Xcode is not installed"))
	tests := []struct {
		name    string
		fake    func(f *apptest.Fake)
		title   string
		texts   []string
		route   string
		chosen  string
		install bool
	}{
		{"no Android SDK", func(f *apptest.Fake) { f.OnAndroidPhones = sdkMissing },
			"", []string{adbWords, "4 devices", "Clock"},
			"TestOneListingOfDevicesFails.func1.AndroidSDKMissing", "ios:" + apptest.IPhoneUDID, true},
		{"no Xcode", func(f *apptest.Fake) { f.OnIOSDevices = noXcode },
			"", []string{xcodeWords, "1 phone", "Viewer"},
			"TestOneListingOfDevicesFails.func2.IOSXcodeMissing", "android:" + apptest.PixelSerial, true},
		{"neither", func(f *apptest.Fake) { f.OnAndroidPhones, f.OnIOSDevices = sdkMissing, noXcode },
			"The phones cannot be listed", []string{adbWords + "\n" + xcodeWords},
			"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := iosFake(t)
			tt.fake(fake)
			tester := testutil.New(t, 900, 600)
			s := pump(t, tester, fake)
			openPhones(t, tester, s)
			if tt.title != "" {
				finds(t, tester, tt.title)
			}
			for _, text := range tt.texts {
				finds(t, tester, text)
			}
			if tt.route != "" {
				errtest.Route(t, s.lastErr, tt.route)
			}
			if s.ph.chosen != tt.chosen {
				t.Errorf("chosen %q, want %q", s.ph.chosen, tt.chosen)
			}
			if enabled(tester, "Install on phone…") != tt.install {
				t.Errorf("Install on phone… enabled: %v, want %v", !tt.install, tt.install)
			}
		})
	}
}

// TestAHostileIOSDeviceIsShownSafe shows a device and an app whose every text holds control and
// format characters: nothing on the screen keeps them (docs/SPEC.md §17).
func TestAHostileIOSDeviceIsShownSafe(t *testing.T) {
	evil := "\x1b[2J\u202e\u200b\x7f"
	d := ios.Device{UDID: "00008101-0000000000EE001E", Name: "Evil" + evil, Model: "iPhone" + evil, OSVersion: "18" + evil, State: ios.StateDeveloperModeOff}
	fake := iosFake(t)
	fake.SetIOSDevices(append(apptest.IOSDevices(), d))
	apps := apptest.IOSDeviceApps(d.UDID, d.Name, false)
	apps[0].Label, apps[0].Name, apps[0].Version, apps[0].AppID, apps[0].AvailableVersion = "Evil"+evil, "evil"+evil, "v1"+evil, "io.evil"+evil, "v2"+evil
	fake.SetIOSApps(d.UDID, apps)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openIOSDevice(t, tester, s, d.UDID)
	texts := noUnsafeText(t, tester)
	if !slices.ContainsFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Evil") }) {
		t.Errorf("the hostile app is not shown: %q", texts)
	}
	tap(tester, gluttertest.ByType[*m.DropdownButton[string]]())
	noUnsafeText(t, tester)
	tap(tester, gluttertest.ByTooltip("Remove "+safe("Evil"+evil)))
	noUnsafeText(t, tester)
}

func TestTheIOSTeamInSettings(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.SetIOSTeam(app.IOSTeamInfo{Team: apptest.FakeTeam, Found: []string{apptest.FakeTeam, "Q7W3E9R2T5"}})
	tester := testutil.New(t, 900, 2400)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.teamKnown })
	finds(t, tester, "Builds for a device are signed with the team "+apptest.FakeTeam+
		" (the Apple Development certificate in the keychain). The keychain has certificates of the teams "+apptest.FakeTeam+", Q7W3E9R2T5.")
	if enabled(tester, "Save") {
		t.Error("a Save can be pressed without a change")
	}
	tester.EnterText(gluttertest.Last(gluttertest.ByType[*m.TextField]()), "q7w3e9r2t5")
	tester.PumpAndSettle()
	fake.OnIOSTeam = func(context.Context) (app.IOSTeamInfo, error) {
		return app.IOSTeamInfo{Team: "Q7W3E9R2T5", FromSetting: true, Found: []string{apptest.FakeTeam, "Q7W3E9R2T5"}}, nil
	}
	tap(tester, gluttertest.Last(gluttertest.ByText("Save")))
	testutil.Settle(t, tester, func() bool { return len(sets(fake)) == 1 && s.team.FromSetting })
	tester.PumpAndSettle()
	if got := sets(fake); !slices.Equal(got, []string{"Set ios.team Q7W3E9R2T5"}) {
		t.Errorf("sets %q", got)
	}
	finds(t, tester, "Builds for a device are signed with the team Q7W3E9R2T5 (the setting ios.team). The keychain has certificates of the teams "+apptest.FakeTeam+", Q7W3E9R2T5.")

	fake.OnIOSTeam = func(context.Context) (app.IOSTeamInfo, error) {
		return app.IOSTeamInfo{}, errors.New(app.TagIOSNoTeam, "the keychain has no Apple Development certificate that has not expired")
	}
	s.loadIOSTeam()
	testutil.Settle(t, tester, func() bool { return s.teamFailure != "" })
	finds(t, tester, app.Message(errors.New(app.TagIOSNoTeam, "")))
	errtest.Route(t, s.teamErr, "TestTheIOSTeamInSettings.func4.IOSNoTeam")
}

// shownTexts are the texts of the screen.
func shownTexts(tester *gluttertest.Tester) []string {
	var out []string
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		out = append(out, w.(*m.Text).Data().Value())
	}
	return out
}
