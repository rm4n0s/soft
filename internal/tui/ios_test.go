package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
)

// iosFake is a fake with the fixed programs, the Pixel 9, the fixed iOS devices and the fixed
// apps on each. On the page, Tab chooses the iPhone, then the iPad, then the Simulator.
func iosFake() *apptest.Fake {
	fake := phoneFake(apptest.Phones()[:1]...)
	fake.SetIOSDevices(apptest.IOSDevices())
	for _, d := range apptest.IOSDevices() {
		fake.SetIOSApps(d.UDID, apptest.IOSDeviceApps(d.UDID, d.Name, d.Simulator))
	}
	return fake
}

// iosHarness is a harness over fake whose clock is the fake's, on the Phones page.
func iosHarness(t *testing.T, fake *apptest.Fake, keys ...string) *harness {
	t.Helper()
	h := newHarness(t, fake, 80, 24)
	h.m.now = func() time.Time { return apptest.Now }
	h.press("p")
	h.press(keys...)
	return h
}

func TestThePhonesPageWithIOSDevices(t *testing.T) {
	tests := []struct {
		name   string
		keys   []string
		golden string
		says   []string
	}{
		{name: "an iPhone", keys: []string{"tab"}, golden: "phones-iphone",
			says: []string{"Alex’s iPhone (iPhone 12), iOS 18.7.3 · ready", "PROFILE", "expired", "about to expire", "expires in 5 days", "update available (v1.1.0)"}},
		{name: "Developer Mode off", keys: []string{"tab", "tab"}, golden: "phones-developer-mode",
			says: []string{"Developer Mode is off on Alex’s iPad. Turn it on in Settings"}},
		{name: "a Simulator", keys: []string{"tab", "tab", "tab"}, golden: "phones-simulator",
			says: []string{"● Simulator iPhone 17, iOS 27.2 · booted"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := iosHarness(t, iosFake(), tt.keys...)
			h.checkSize(80, 24)
			golden(t, tt.golden, h.screen())
			for _, want := range tt.says {
				if !strings.Contains(h.screen(), want) {
					t.Errorf("the screen does not say %q:\n%s", want, h.screen())
				}
			}
		})
	}
}

func TestTheSimulatorHasNoProfiles(t *testing.T) {
	h := iosHarness(t, iosFake(), "tab", "tab", "tab")
	if strings.Contains(h.screen(), "PROFILE") || strings.Contains(h.screen(), "expire") {
		t.Errorf("the apps of a Simulator show profiles:\n%s", h.screen())
	}
}

func TestTheKeysOfThePhonesPageOnAnIPhone(t *testing.T) {
	iphone, sim := apptest.IPhoneUDID, apptest.SimulatorUDID
	tests := []struct {
		name  string
		keys  []string
		calls []string
		says  string
	}{
		{name: "check", keys: []string{"tab", "c"}, calls: []string{"IOSCheck " + iphone}, says: "1 update available"},
		{name: "remove", keys: []string{"tab", "down", "down", "d", "y"}, calls: []string{"IOSRemove " + iphone + " notes"}, says: "removed notes"},
		{name: "open", keys: []string{"tab", "down", "down", "o"}, calls: []string{"IOSOpen " + iphone + " notes"}, says: "Started notes on Alex’s iPhone."},
		{name: "open an expired app", keys: []string{"tab", "o"}, calls: []string{"IOSOpen " + iphone + " clock"}, says: "profile has ended"},
		{name: "update an up-to-date app", keys: []string{"tab", "down", "down", "u"}, calls: []string{"IOSUpdate " + iphone + " notes"}, says: "notes v1.3.0 is up to date"},
		{name: "open on the Simulator", keys: []string{"tab", "tab", "tab", "o"}, calls: []string{"IOSOpen " + sim + " clock"}, says: "Started clock on the Simulator iPhone 17."},
		{name: "on Developer Mode off", keys: []string{"tab", "tab", "down", "d", "y"}, calls: []string{"IOSRemove " + apptest.IPadUDID + " editor"}, says: "Developer Mode is off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := iosFake()
			h := iosHarness(t, fake, tt.keys...)
			phoneCalls(t, fake, tt.calls...)
			if !strings.Contains(h.screen(), tt.says) {
				t.Errorf("the screen does not say %q:\n%s", tt.says, h.screen())
			}
			if h.m.mode != modePhones {
				t.Errorf("mode %d, want the Phones page", h.m.mode)
			}
		})
	}
}

func TestInstallOnAnIPhone(t *testing.T) {
	fake := iosFake()
	h := iosHarness(t, fake, "tab", "i")
	h.typeText("example.com/maps/cmd/maps")
	if !strings.Contains(h.screen(), "Install on Alex’s iPhone: ") || !strings.Contains(h.screen(), "soft.toml lists ios") {
		t.Errorf("the install field is not the iPhone's:\n%s", h.screen())
	}
	h.askPhone("enter")
	h.checkSize(80, 24)
	golden(t, "phones-ios-question", h.screen())
	if !strings.Contains(h.screen(), "Install on iPhone or iPad") || !strings.Contains(h.screen(), "team "+apptest.FakeTeam) {
		t.Errorf("the question is not the iPhone's:\n%s", h.screen())
	}
	h.press("y")
	phoneCalls(t, fake, "IOSInstall "+apptest.IPhoneUDID+" example.com/maps/cmd/maps", "Built maps")
	if !strings.Contains(h.screen(), "installed maps v1.0.0 on Alex’s iPhone") || !strings.Contains(h.screen(), "  maps ") && !strings.Contains(h.screen(), "> maps ") {
		t.Errorf("the install is not shown or the list not read again:\n%s", h.screen())
	}
}

func TestInstallOnTheSimulator(t *testing.T) {
	fake := iosFake()
	h := iosHarness(t, fake, "tab", "tab", "tab", "i")
	h.typeText("example.com/maps/cmd/maps")
	h.askPhone("enter")
	if !strings.Contains(h.screen(), "Install on the Simulator") || strings.Contains(h.screen(), "team ") {
		t.Errorf("the question is not the Simulator's:\n%s", h.screen())
	}
	h.press("n")
	phoneCalls(t, fake, "IOSInstall "+apptest.SimulatorUDID+" example.com/maps/cmd/maps")
	if !strings.Contains(h.screen(), nothingBuilt) {
		t.Errorf("the screen does not say that nothing was built:\n%s", h.screen())
	}
}

func TestUpdateOnAnIPhoneRenews(t *testing.T) {
	fake := iosFake()
	h := iosHarness(t, fake, "tab")
	h.askPhone("U")
	if !strings.Contains(h.screen(), "Soft will build clock v0.9.0 for iOS") || !strings.Contains(h.screen(), "for a new profile") {
		t.Errorf("the question is not the renewal of clock:\n%s", h.screen())
	}
	for _, next := range []string{"editor", "viewer"} {
		h.pressNoWait("y")
		h.until(func() bool { return h.m.phoneQuestion != nil && h.m.phoneQuestion.app == next })
	}
	h.press("y")
	phoneCalls(t, fake, "IOSUpdate "+apptest.IPhoneUDID, "Built clock", "Built editor", "Built viewer")
	for _, want := range []string{"renewed clock v0.9.0 on Alex’s iPhone", "renewed editor v2.3.0", "updated viewer v1.0.0 -> v1.1.0 on Alex’s iPhone"} {
		if !strings.Contains(h.screen(), want) {
			t.Errorf("the screen does not say %q:\n%s", want, h.screen())
		}
	}
}

func TestTheRemoveQuestionOfAnIPhone(t *testing.T) {
	h := iosHarness(t, iosFake(), "tab", "end", "d")
	if !strings.Contains(h.screen(), "Remove viewer from Alex’s iPhone? Its data on the device goes with it.") {
		t.Errorf("the question is not the iPhone's:\n%s", h.screen())
	}
}

// TestOnLinuxThereIsNoIOS lists the phones where iOS is not supported: nothing of iOS is said.
func TestOnLinuxThereIsNoIOS(t *testing.T) {
	fake := phoneFake()
	fake.OnIOSDevices = func(context.Context) ([]ios.Device, error) {
		return nil, errors.New(app.TagIOSNotSupported, "iOS apps are built on macOS only")
	}
	h := iosHarness(t, fake)
	if strings.Contains(h.screen(), "iPhone") || strings.Contains(h.screen(), "macOS") {
		t.Errorf("the page speaks of iOS where it is not supported:\n%s", h.screen())
	}
	if !strings.Contains(h.screen(), app.NoPhonesWords[:30]) {
		t.Errorf("the page does not say that no phone is connected:\n%s", h.screen())
	}
}

// TestOneListingFails lists the devices when adb or Xcode cannot be asked: the other's devices
// are shown, and the failure under them, dim; with no device at all, it is a failure.
func TestOneListingFails(t *testing.T) {
	noSDK := func(context.Context) ([]android.Phone, error) {
		return nil, errors.New(android.TagSDKMissing, "the Android SDK is missing")
	}
	noXcode := func(context.Context) ([]ios.Device, error) {
		return nil, errors.New("FakeXcodeMissing", "Xcode is missing")
	}
	t.Run("no Android SDK", func(t *testing.T) {
		fake := iosFake()
		fake.OnAndroidPhones = noSDK
		h := iosHarness(t, fake)
		golden(t, "phones-ios-only", h.screen())
		if !strings.Contains(h.screen(), "SDK") || !strings.Contains(h.screen(), "● Alex’s iPhone") {
			t.Errorf("the iPhone is not chosen or the SDK not named:\n%s", h.screen())
		}
		errtest.Route(t, h.m.lastErr, "Model.loadPhones.func1")
	})
	t.Run("no Xcode", func(t *testing.T) {
		fake := iosFake()
		fake.OnIOSDevices = noXcode
		h := iosHarness(t, fake)
		if !strings.Contains(h.screen(), "Xcode is missing") || !strings.Contains(h.screen(), "● Pixel 9") {
			t.Errorf("the phone is not chosen or Xcode not named:\n%s", h.screen())
		}
		errtest.Route(t, h.m.lastErr, "Model.loadPhones.func2->Fake.IOSDevices->TestOneListingFails.func2.FakeXcodeMissing")
	})
	t.Run("neither", func(t *testing.T) {
		fake := iosFake()
		fake.OnAndroidPhones, fake.OnIOSDevices = noSDK, noXcode
		h := iosHarness(t, fake)
		if !strings.Contains(h.screen(), "SDK") || !strings.Contains(h.screen(), "Xcode is missing") {
			t.Errorf("the failures are not shown:\n%s", h.screen())
		}
		h.press("i")
		if !strings.Contains(h.screen(), "No phone is chosen") {
			t.Errorf("i without a device:\n%s", h.screen())
		}
	})
}

func TestAnIOSBuildQuestionCancelledByItsContext(t *testing.T) {
	op := &operation{id: 1, msgs: make(chan tea.Msg)} // nobody reads it
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := iosConfirmOn(op)(ctx, app.IOSQuestion{App: "clock"})
	errtest.Route(t, err, "iosConfirmOn.func1.TUIIOSQuestionCancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
}

// TestAHostileIOSDeviceIsMadeSafe draws a device and an app whose texts hold escape, bidi and
// bell characters: the screen gets none of them (docs/SPEC.md §17).
func TestAHostileIOSDeviceIsMadeSafe(t *testing.T) {
	evil := "\x1b[2J\u202e\a"
	d := ios.Device{UDID: apptest.IPhoneUDID, Name: "iPhone" + evil, Model: "iPhone 12" + evil, OSVersion: "18" + evil, State: ios.StateUnpaired}
	fake := phoneFake()
	fake.SetIOSDevices([]ios.Device{d})
	apps := apptest.IOSDeviceApps(d.UDID, d.Name, false)
	apps[0].Name, apps[0].Label, apps[0].Version = "evil"+evil, "Evil"+evil, "v1"+evil
	fake.SetIOSApps(d.UDID, apps)
	h := iosHarness(t, fake)
	screen := h.screen() // fails on an escape sequence that is not a style
	for _, bad := range []string{"\u202e", "\a"} {
		if strings.Contains(screen, bad) {
			t.Errorf("the screen holds %q:\n%s", bad, screen)
		}
	}
	if !strings.Contains(screen, "evil\uFFFD[2J\uFFFD\uFFFD") || !strings.Contains(screen, "does not trust this Mac") {
		t.Errorf("the hostile device is not drawn made safe:\n%s", screen)
	}
	h.checkSize(80, 24)
}
