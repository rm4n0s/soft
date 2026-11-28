package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// phoneFake is a fake with the fixed programs, the phones given and the fixed apps on each.
func phoneFake(phones ...android.Phone) *apptest.Fake {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetPhones(phones)
	for _, p := range apptest.Phones() {
		fake.SetPhoneApps(p.Serial, apptest.PhoneApps(p.Serial, p.Model))
	}
	return fake
}

// phoneCalls checks the calls the fake was given, leaving out the reads.
func phoneCalls(t *testing.T, fake *apptest.Fake, want ...string) {
	t.Helper()
	var got []string
	for _, c := range fake.Calls() {
		if c != "Programs" && c != "Settings" && c != "AndroidPhones" && c != "IOSDevices" && !strings.HasPrefix(c, "AndroidApps ") && !strings.HasPrefix(c, "IOSApps ") {
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

// askPhone presses keys and waits for the question before a build.
func (h *harness) askPhone(keys ...string) {
	h.t.Helper()
	h.pressNoWait(keys...)
	h.until(func() bool { return h.m.mode == modePhoneAsk })
}

func TestThePhonesPage(t *testing.T) {
	all := apptest.Phones()
	tests := []struct {
		name   string
		phones []android.Phone
		keys   []string
		golden string
	}{
		{name: "no phone", golden: "phones-none"},
		{name: "one", phones: all[:1], golden: "phones-one"},
		{name: "several", phones: all, golden: "phones-several"},
		{name: "the second chosen", phones: all, keys: []string{"tab", "down"}, golden: "phones-second"},
		{name: "unauthorized", phones: all[2:], golden: "phones-unauthorized"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := phoneFake(tt.phones...)
			h := newHarness(t, fake, 80, 20)
			h.press("p")
			h.press(tt.keys...)
			if h.m.mode != modePhones {
				t.Fatalf("mode %d, want the Phones page", h.m.mode)
			}
			h.checkSize(80, 20)
			golden(t, tt.golden, h.screen())
			h.press("esc")
			if h.m.mode != modeList {
				t.Errorf("mode %d after Esc, want the list", h.m.mode)
			}
		})
	}
}

func TestThePhonesPageIsSmall(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	h := newHarness(t, fake, MinWidth, MinHeight)
	h.press("p", "end")
	h.checkSize(MinWidth, MinHeight)
	if !strings.Contains(h.screen(), "> viewer") {
		t.Errorf("the selected app is not drawn:\n%s", h.screen())
	}
}

func TestPhonesCannotBeListed(t *testing.T) {
	fake := phoneFake()
	fake.OnAndroidPhones = func(context.Context) ([]android.Phone, error) {
		return nil, errors.New(android.TagSDKMissing, "the Android SDK is missing")
	}
	h := newHarness(t, fake, 80, 20)
	h.press("p")
	if !strings.Contains(h.screen(), "SDK") {
		t.Errorf("the page does not say why:\n%s", h.screen())
	}
	h.press("i")
	if h.m.mode != modePhones || !strings.Contains(h.screen(), "No phone is chosen") {
		t.Errorf("i without a phone: mode %d\n%s", h.m.mode, h.screen())
	}
	phoneCalls(t, fake)
}

func TestTheKeysOfThePhonesPage(t *testing.T) {
	pixel := apptest.PixelSerial
	tests := []struct {
		name  string
		keys  []string
		calls []string
		says  string
	}{
		{name: "check", keys: []string{"c"}, calls: []string{"AndroidCheck " + pixel}, says: "1 update available"},
		{name: "remove", keys: []string{"down", "d", "y"}, calls: []string{"AndroidRemove " + pixel + " notes"}, says: "removed notes"},
		{name: "remove declined", keys: []string{"d", "n"}},
		{name: "open", keys: []string{"down", "o"}, calls: []string{"AndroidOpen " + pixel + " notes"}, says: "Started notes on Pixel 9."},
		{name: "update an up-to-date app", keys: []string{"down", "u"}, calls: []string{"AndroidUpdate " + pixel + " notes"}, says: "notes v1.3.0 is up to date"},
		{name: "on the second phone", keys: []string{"tab", "o"}, calls: []string{"AndroidOpen " + apptest.GalaxySerial + " editor"}, says: "Started editor on Galaxy S24."},
		{name: "on a phone not allowed", keys: []string{"tab", "tab", "o"}, calls: []string{"AndroidOpen " + apptest.LockedSerial + " editor"}, says: "debug it"},
		{name: "ask again", keys: []string{"p"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := phoneFake(apptest.Phones()...)
			h := newHarness(t, fake, 80, 24)
			h.press("p")
			h.press(tt.keys...)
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

func TestRemoveIsGoneFromTheList(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	h := newHarness(t, fake, 80, 24)
	h.press("p", "end", "d")
	if !strings.Contains(h.screen(), "Remove viewer from Pixel 9?") {
		t.Errorf("the question is not shown:\n%s", h.screen())
	}
	h.press("y")
	if strings.Contains(h.screen(), "Viewer") {
		t.Errorf("the list was not read again:\n%s", h.screen())
	}
}

func TestInstallOnAPhone(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	h := newHarness(t, fake, 80, 24)
	h.press("p", "i")
	h.typeText("example.com/clock/cmd/clock@latest")
	h.checkSize(80, 24)
	golden(t, "phones-install-field", h.screen())
	h.askPhone("enter")
	h.checkSize(80, 24)
	golden(t, "phones-question", h.screen())
	h.press("y")
	phoneCalls(t, fake, "AndroidInstall "+apptest.PixelSerial+" example.com/clock/cmd/clock@latest", "Built clock")
	golden(t, "phones-installed", h.screen())
	if h.m.mode != modePhones || !strings.Contains(h.screen(), "> clock") && !strings.Contains(h.screen(), "  clock ") {
		t.Errorf("the list of the phone was not read again (mode %d):\n%s", h.m.mode, h.screen())
	}
}

func TestANoBuildsNothing(t *testing.T) {
	for _, key := range []string{"n", "esc", "x"} {
		t.Run(key, func(t *testing.T) {
			fake := phoneFake(apptest.Phones()...)
			h := newHarness(t, fake, 80, 24)
			h.press("p", "i")
			h.typeText("example.com/clock/cmd/clock")
			h.askPhone("enter")
			h.press(key)
			phoneCalls(t, fake, "AndroidInstall "+apptest.PixelSerial+" example.com/clock/cmd/clock")
			if h.m.mode != modePhones || h.m.phoneQuestion != nil {
				t.Errorf("mode %d, question %v after %q", h.m.mode, h.m.phoneQuestion, key)
			}
			if !strings.Contains(h.screen(), nothingBuilt) {
				t.Errorf("the screen does not say that nothing was built:\n%s", h.screen())
			}
			if strings.Contains(h.screen(), "declined") {
				t.Errorf("a no is shown as a failure:\n%s", h.screen())
			}
			apps, err := fake.AndroidApps(context.Background(), apptest.PixelSerial)
			if err != nil || slices.ContainsFunc(apps, func(a app.AndroidApp) bool { return a.Name == "clock" }) {
				t.Errorf("something was installed: %v %+v", err, apps)
			}
		})
	}
}

func TestUpdateOnAPhoneAsks(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	h := newHarness(t, fake, 80, 24)
	h.press("p")
	h.askPhone("U")
	if !strings.Contains(h.screen(), "Soft will build editor v2.3.0 for Android") {
		t.Errorf("the question is not about the missing editor:\n%s", h.screen())
	}
	h.pressNoWait("y")
	h.until(func() bool { return h.m.phoneQuestion != nil && h.m.phoneQuestion.app == "viewer" })
	if !strings.Contains(h.screen(), "viewer v1.1.0") {
		t.Errorf("the question is not about viewer:\n%s", h.screen())
	}
	h.press("y")
	phoneCalls(t, fake, "AndroidUpdate "+apptest.PixelSerial, "Built editor", "Built viewer")
	screen := h.screen()
	for _, want := range []string{"installed editor v2.3.0 again on Pixel 9", "updated viewer v1.0.0 -> v1.1.0 on Pixel 9"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen does not say %q:\n%s", want, screen)
		}
	}
}

func TestQuittingWhileTheBuildQuestionWaits(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	h := newHarness(t, fake, 80, 24)
	h.press("p")
	h.askPhone("U")
	h.pressNoWait("ctrl+c")
	if h.m.mode != modeQuit {
		t.Fatalf("mode %d after Ctrl+C, want the quit question", h.m.mode)
	}
	h.pressNoWait("n")
	if h.m.mode != modePhoneAsk {
		t.Fatalf("mode %d after keeping it running, want the question again", h.m.mode)
	}
	h.pressNoWait("ctrl+c")
	h.press("y")
	if !h.quit {
		t.Error("the TUI did not quit")
	}
	phoneCalls(t, fake, "AndroidUpdate "+apptest.PixelSerial)
}

func TestABuildQuestionCancelledByItsContext(t *testing.T) {
	op := &operation{id: 1, msgs: make(chan tea.Msg)} // nobody reads it
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := androidConfirmOn(op)(ctx, app.AndroidQuestion{App: "clock"})
	errtest.Route(t, err, "androidConfirmOn.func1.TUIAndroidQuestionCancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
}

func TestABuildQuestionOfAnOperationThatEnded(t *testing.T) {
	h := newHarness(t, phoneFake(), 80, 24)
	answer := make(chan bool, 1)
	h.send(phoneQuestionMsg{id: 99, answer: answer})
	if h.m.mode != modeList || <-answer {
		t.Errorf("mode %d: a question of no operation was shown or answered yes", h.m.mode)
	}
}

func TestOnePhoneOperationAtATime(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	fake.Hold()
	h := newHarness(t, fake, 80, 24)
	h.press("p")
	h.pressNoWait("c")
	h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage != "" })
	h.pressNoWait("u")
	if !strings.Contains(h.screen(), "Wait until looking for updates") {
		t.Errorf("a second operation is not refused:\n%s", h.screen())
	}
	fake.Release()
	h.settle()
	phoneCalls(t, fake, "AndroidCheck "+apptest.PixelSerial)
}

func TestAFailureOnAPhoneHasItsRoute(t *testing.T) {
	fake := phoneFake(apptest.Phones()...)
	h := newHarness(t, fake, 80, 24)
	h.press("p", "tab", "tab", "d", "y")
	errtest.Route(t, h.m.lastErr, "Fake.phone.FakeAndroidPhoneUnauthorized")
	if !strings.Contains(h.screen(), "debug it") {
		t.Errorf("the failure is not shown:\n%s", h.screen())
	}
}

// TestAHostilePhoneIsMadeSafe draws a phone and an app whose every text holds escape, bidi and
// bell characters: the screen gets none of them (docs/SPEC.md §17).
func TestAHostilePhoneIsMadeSafe(t *testing.T) {
	evil := "\x1b[2J\u202e\a"
	phone := android.Phone{Serial: "EVIL1", State: android.StateDevice, Model: "Pixel" + evil, Release: "15" + evil, API: 35, ABIs: []string{android.ABIArm64}}
	fake := phoneFake(phone)
	apps := apptest.PhoneApps("EVIL1", "Pixel")
	apps[0].Name, apps[0].Label, apps[0].Version, apps[0].AvailableVersion = "evil"+evil, "Evil"+evil, "v1"+evil, "v2"+evil
	apps[0].Missing = false
	fake.SetPhoneApps("EVIL1", apps)
	h := newHarness(t, fake, 80, 24)
	h.press("p")
	screen := h.screen() // fails on an escape sequence that is not a style
	for _, bad := range []string{"\u202e", "\a"} {
		if strings.Contains(screen, bad) {
			t.Errorf("the screen holds %q:\n%s", bad, screen)
		}
	}
	if !strings.Contains(screen, "evil\uFFFD[2J\uFFFD\uFFFD") {
		t.Errorf("the hostile app is not drawn made safe:\n%s", screen)
	}
	h.checkSize(80, 24)
}
