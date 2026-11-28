package gui

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// phonesFake is the fake application with the fixed programs, the phones given and the fixed
// apps on each.
func phonesFake(t *testing.T, phones ...android.Phone) *apptest.Fake {
	fake := fakeWithIcons(t)
	fake.SetPhones(phones)
	for _, p := range apptest.Phones() {
		fake.SetPhoneApps(p.Serial, apptest.PhoneApps(p.Serial, p.Model))
	}
	return fake
}

// phoneCalls fails the test unless the fake was called with want, besides reading.
func phoneCalls(t *testing.T, fake *apptest.Fake, want ...string) {
	t.Helper()
	var got []string
	for _, c := range fake.Calls() {
		switch {
		case c == "Programs", c == "Settings", c == "KeyStatus", c == "GitHubTokenStatus", c == "SigningKeyStatus", c == "AndroidPhones",
			c == "IOSDevices", c == "IOSTeam", strings.HasPrefix(c, "AndroidApps "), strings.HasPrefix(c, "IOSApps "), strings.HasPrefix(c, "Reports "): // reads
		default:
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

// openPhones shows the Phones page and waits until it has the phones and the chosen one's list.
func openPhones(t *testing.T, tester *gluttertest.Tester, s *softState) {
	t.Helper()
	tap(tester, gluttertest.ByText("Phones"))
	phonesSettle(t, tester, s)
}

// phonesSettle waits until no operation runs and the page has what it asked for.
func phonesSettle(t *testing.T, tester *gluttertest.Tester, s *softState) {
	t.Helper()
	testutil.Settle(t, tester, func() bool {
		return s.op == nil && !s.reading && s.ph.loaded && !s.ph.loading && (s.ph.chosen == "" || s.ph.appsLoaded)
	})
}

func TestPhonesGolden(t *testing.T) {
	all := apptest.Phones()
	tests := []struct {
		name   string
		phones []android.Phone
		dark   bool
	}{
		{name: "phones-none"},
		{name: "phones-none-dark", dark: true},
		{name: "phones", phones: all},
		{name: "phones-dark", phones: all, dark: true},
		{name: "phones-one", phones: all[:1]},
		{name: "phones-unauthorized", phones: all[2:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			if tt.dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, phonesFake(t, tt.phones...))
			openPhones(t, tester, s)
			if s.page != pagePhones {
				t.Fatalf("page %d after a tap on Phones", s.page)
			}
			tester.MatchesGolden(tt.name)
		})
	}
}

func TestThePhonesPageSaysWhatItShows(t *testing.T) {
	tests := []struct {
		name   string
		phones []android.Phone
		texts  []string
	}{
		{"no phone", nil, []string{"Connect a phone", "no phones"}},
		{"several", apptest.Phones(), []string{"3 phones", "Pixel 9 (PIXEL9A1), Android 15", "Viewer", "update available (v1.1.0)", "missing", "notes · v1.3.0 · io.example.Notes"}},
		{"unauthorized", apptest.Phones()[2:], []string{"ZX1G22: not allowed yet: accept the prompt on the phone.", "Editor"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			s := pump(t, tester, phonesFake(t, tt.phones...))
			openPhones(t, tester, s)
			for _, text := range tt.texts {
				finds(t, tester, text)
			}
		})
	}
}

func TestPhonesCannotBeListedInTheWindow(t *testing.T) {
	fake := phonesFake(t)
	fake.OnAndroidPhones = func(context.Context) ([]android.Phone, error) {
		return nil, errors.New(android.TagSDKMissing, "the Android SDK is missing", "missing", "adb")
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	finds(t, tester, "The phones cannot be listed")
	if enabled(tester, "Install on phone…") {
		t.Error("Install on phone… can be pressed without a phone")
	}
	errtest.Route(t, s.lastErr, "TestPhonesCannotBeListedInTheWindow.func1.AndroidSDKMissing")
}

func TestRefreshAsksAgain(t *testing.T) {
	fake := phonesFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	finds(t, tester, "Connect a phone")
	fake.SetPhones(apptest.Phones()[:1])
	tap(tester, gluttertest.ByText("Refresh"))
	phonesSettle(t, tester, s)
	finds(t, tester, "1 phone")
	finds(t, tester, "Viewer")
	asked := 0
	for _, c := range fake.Calls() {
		if c == "AndroidPhones" {
			asked++
		}
	}
	if asked != 2 {
		t.Errorf("adb was asked %d times, want 2 (when shown and on Refresh)", asked)
	}
}

func TestChoosingAPhone(t *testing.T) {
	fake := phonesFake(t, apptest.Phones()...)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	tap(tester, gluttertest.ByType[*m.DropdownButton[string]]())
	tap(tester, gluttertest.Last(gluttertest.ByText("Galaxy S24 (R5CX12AB), Android 14")))
	phonesSettle(t, tester, s)
	if s.ph.chosen != "android:"+apptest.GalaxySerial {
		t.Fatalf("chosen %q, want the Galaxy", s.ph.chosen)
	}
	tap(tester, gluttertest.ByTooltip("Open Notes"))
	phonesSettle(t, tester, s)
	phoneCalls(t, fake, "AndroidOpen "+apptest.GalaxySerial+" notes")
	finds(t, tester, "Started notes on Galaxy S24.")
}

func TestTheButtonsOfThePhonesPage(t *testing.T) {
	pixel := apptest.PixelSerial
	tests := []struct {
		name  string
		do    func(tester *gluttertest.Tester)
		calls []string
		says  string
	}{
		{"check", func(tester *gluttertest.Tester) { tap(tester, gluttertest.ByText("Check for updates")) },
			[]string{"AndroidCheck " + pixel}, "1 update available, 1 program missing."},
		{"open", func(tester *gluttertest.Tester) { tap(tester, gluttertest.ByTooltip("Open Viewer")) },
			[]string{"AndroidOpen " + pixel + " viewer"}, "Started viewer on Pixel 9."},
		{"remove", func(tester *gluttertest.Tester) {
			tap(tester, gluttertest.ByTooltip("Remove Notes"))
			tap(tester, gluttertest.Last(gluttertest.ByText("Remove")))
		}, []string{"AndroidRemove " + pixel + " notes"}, "removed notes"},
		{"remove cancelled", func(tester *gluttertest.Tester) {
			tap(tester, gluttertest.ByTooltip("Remove Notes"))
			tap(tester, gluttertest.ByText("Cancel"))
		}, nil, "Notes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := phonesFake(t, apptest.Phones()...)
			tester := testutil.New(t, 900, 600)
			s := pump(t, tester, fake)
			openPhones(t, tester, s)
			tt.do(tester)
			phonesSettle(t, tester, s)
			phoneCalls(t, fake, tt.calls...)
			finds(t, tester, tt.says)
		})
	}
}

func TestRemoveFromAPhoneGolden(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, phonesFake(t, apptest.Phones()...))
	openPhones(t, tester, s)
	tap(tester, gluttertest.ByTooltip("Remove Notes"))
	finds(t, tester, "Remove Notes from Pixel 9?")
	tester.MatchesGolden("phones-remove-dialog")
}

func TestInstallOnAPhoneInTheWindow(t *testing.T) {
	fake := phonesFake(t, apptest.Phones()...)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	tap(tester, gluttertest.ByText("Install on phone…"))
	if tester.Exists(gluttertest.ByText("Without a menu entry")) {
		t.Error("the install dialog of a phone has the switch of a menu entry")
	}
	tester.EnterText(gluttertest.ByType[*m.TextField](), "example.com/clock/cmd/clock@latest")
	tester.PumpAndSettle()
	tester.MatchesGolden("phones-install-dialog")
	askBuild(t, tester, gluttertest.Last(gluttertest.ByText("Install")))
	finds(t, tester, "Build clock for Pixel 9?")
	tester.MatchesGolden("phones-question")
	tester.Tap(gluttertest.ByText("Build and install"))
	phonesSettle(t, tester, s)
	phoneCalls(t, fake, "AndroidInstall "+apptest.PixelSerial+" example.com/clock/cmd/clock@latest", "Built clock")
	finds(t, tester, "installed clock v1.0.0 on Pixel 9")
	finds(t, tester, "clock · v1.0.0 · io.example.clock")
}

func TestCancelBuildsNothing(t *testing.T) {
	fake := phonesFake(t, apptest.Phones()...)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	askBuild(t, tester, gluttertest.First(gluttertest.ByText("Update"))) // the missing editor comes first
	finds(t, tester, "Build editor for Pixel 9?")
	tester.Tap(gluttertest.Last(gluttertest.ByText("Cancel"))) // the dialog's, above the operation's
	phonesSettle(t, tester, s)
	phoneCalls(t, fake, "AndroidUpdate "+apptest.PixelSerial+" editor")
	finds(t, tester, nothingBuilt)
	if tester.Exists(gluttertest.ByType[*failureDialog]()) {
		t.Error("a no is shown as a failure")
	}
	finds(t, tester, "missing")
}

func TestABuildQuestionCancelledInTheWindow(t *testing.T) {
	fake := phonesFake(t, apptest.Phones()...)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	op := &operation{noun: "A test", title: "Testing"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.androidConfirmOn(s.home, op)(ctx, app.AndroidQuestion{App: "clock"})
	errtest.Route(t, err, "softState.androidConfirmOn.func1.GUIAndroidQuestionCancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
}

func TestAFailureOnAPhoneIsADialog(t *testing.T) {
	fake := phonesFake(t, apptest.Phones()[2:]...)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	tap(tester, gluttertest.ByTooltip("Remove Notes"))
	tap(tester, gluttertest.Last(gluttertest.ByText("Remove")))
	phonesSettle(t, tester, s)
	errtest.Route(t, s.lastErr, "Fake.phone.FakeAndroidPhoneUnauthorized")
	finds(t, tester, "Removing notes from ZX1G22 failed")
}

// askBuild taps what f finds and waits for the question before a build.
func askBuild(t *testing.T, tester *gluttertest.Tester, f gluttertest.Finder) {
	t.Helper()
	tester.Tap(f)
	testutil.WaitFor(t, tester, "the question", func() bool { return tester.Exists(gluttertest.ByText("Build and install")) })
	tester.Pump(time.Second) // the dialog's entrance; the operation's progress bar never settles
}

// openSigningKey opens Settings on a fake desktop, with a signing key stored or not.
func openSigningKey(t *testing.T, stored bool) (*gluttertest.Tester, *gluttertest.FakeDesktop, *apptest.Fake, *softState) {
	t.Helper()
	fake := apptest.NewFake(nil)
	fake.SetSigningKey(stored)
	fake.SetIOSTeam(app.IOSTeamInfo{Team: apptest.FakeTeam, Found: []string{apptest.FakeTeam}})
	tester, fd := testutil.NewWithDesktop(t, 900, 2000)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.signingKnown })
	return tester, fd, fake, s
}

// keyCalls are the calls of the signing key the fake was given.
func keyCalls(fake *apptest.Fake) []string {
	var out []string
	for _, c := range fake.Calls() {
		if strings.HasPrefix(c, "ExportSigningKey") || strings.HasPrefix(c, "ImportSigningKey") {
			out = append(out, c)
		}
	}
	return out
}

func TestTheSigningKeyInSettings(t *testing.T) {
	tester, _, _, _ := openSigningKey(t, false)
	finds(t, tester, "No signing key is stored yet: Soft makes one at the first install on a phone.")
	if enabled(tester, "Export…") {
		t.Error("Export… can be pressed without a key")
	}
	if !enabled(tester, "Import…") {
		t.Error("Import… cannot be pressed")
	}
	tester, _, _, _ = openSigningKey(t, true)
	finds(t, tester, "A signing key is stored in the keyring. Every app Soft installs on a phone is signed with it, and updates need the same key: export it and keep the file safe.")
}

func TestExportingTheSigningKey(t *testing.T) {
	tester, fd, fake, s := openSigningKey(t, true)
	tap(tester, gluttertest.ByText("Export…"))
	fd.WaitFor("the file dialog", func() bool { return fd.PendingFileChoosers() == 1 })
	if c := fd.FileChoosers()[0]; c.Method != "SaveFile" || c.CurrentName != keyFileName {
		t.Errorf("the file dialog: %+v", c)
	}
	fd.AnswerFileChooser("/backup/key.pem")
	testutil.Settle(t, tester, func() bool { return len(keyCalls(fake)) == 1 })
	tester.PumpAndSettle()
	if got := keyCalls(fake); !slices.Equal(got, []string{"ExportSigningKey /backup/key.pem"}) {
		t.Errorf("calls %q", got)
	}
	finds(t, tester, "The Android signing key was written to /backup/key.pem. Keep it safe: whoever has it can sign updates of your apps.")
	_ = s

	tap(tester, gluttertest.ByText("Export…"))
	fd.WaitFor("the second file dialog", func() bool { return fd.PendingFileChoosers() == 1 })
	fd.CancelFileChooser()
	tester.PumpAndSettle()
	if got := keyCalls(fake); len(got) != 1 {
		t.Errorf("a cancelled dialog exported: %q", got)
	}
}

func TestImportingTheSigningKey(t *testing.T) {
	tester, fd, fake, s := openSigningKey(t, false)
	tap(tester, gluttertest.ByText("Import…"))
	fd.WaitFor("the file dialog", func() bool { return fd.PendingFileChoosers() == 1 })
	if c := fd.FileChoosers()[0]; c.Method != "OpenFile" || c.Multiple || c.Directory {
		t.Errorf("the file dialog: %+v", c)
	}
	fd.AnswerFileChooser("/backup/key.pem")
	testutil.Settle(t, tester, func() bool { return s.signingStored })
	tester.PumpAndSettle()
	finds(t, tester, "The Android signing key of /backup/key.pem is stored in the keyring.")

	// A stored key is replaced only after the question; keeping it imports nothing.
	tap(tester, gluttertest.ByText("Import…"))
	fd.WaitFor("the second file dialog", func() bool { return fd.PendingFileChoosers() == 1 })
	fd.AnswerFileChooser("/backup/other.pem")
	testutil.Settle(t, tester, func() bool { return tester.Exists(gluttertest.ByText("Replace the signing key?")) })
	finds(t, tester, app.ReplaceKeyWords)
	tester.MatchesGolden("settings-replace-key")
	tap(tester, gluttertest.ByText("Keep the stored key"))
	tap(tester, gluttertest.ByText("Import…"))
	fd.WaitFor("the third file dialog", func() bool { return fd.PendingFileChoosers() == 1 })
	fd.AnswerFileChooser("/backup/other.pem")
	testutil.Settle(t, tester, func() bool { return tester.Exists(gluttertest.ByText("Replace the signing key?")) })
	tap(tester, gluttertest.ByText("Replace"))
	testutil.Settle(t, tester, func() bool { return len(keyCalls(fake)) == 2 })
	if got := keyCalls(fake); !slices.Equal(got, []string{"ImportSigningKey /backup/key.pem", "ImportSigningKey --replace /backup/other.pem"}) {
		t.Errorf("calls %q", got)
	}
}

func TestAFileDialogThatFails(t *testing.T) {
	tester, fd, fake, s := openSigningKey(t, true)
	fd.DisableFileChooser()
	tap(tester, gluttertest.ByText("Export…"))
	testutil.Settle(t, tester, func() bool { return s.lastErr != nil })
	tester.PumpAndSettle()
	finds(t, tester, "Exporting the signing key failed")
	if got := keyCalls(fake); len(got) != 0 {
		t.Errorf("calls %q", got)
	}
}

// TestTheSigningKeyIsNeverInTheWindow checks that the desktop app has no way to get the key: no
// method of Application gives bytes or a key, and after an export and an import no text on the
// screen looks like one.
func TestTheSigningKeyIsNeverInTheWindow(t *testing.T) {
	keyType := reflect.TypeFor[android.SigningKey]()
	appType := reflect.TypeFor[Application]()
	for i := range appType.NumMethod() {
		mt := appType.Method(i).Type
		for j := range mt.NumOut() {
			if out := mt.Out(j); out == keyType || out == reflect.TypeFor[[]byte]() {
				t.Errorf("Application.%s returns %v", appType.Method(i).Name, out)
			}
		}
	}
	tester, fd, _, s := openSigningKey(t, true)
	tap(tester, gluttertest.ByText("Export…"))
	fd.WaitFor("the file dialog", func() bool { return fd.PendingFileChoosers() == 1 })
	fd.AnswerFileChooser("/backup/key.pem")
	testutil.Settle(t, tester, func() bool { return s.lastErr == nil && !tester.Exists(gluttertest.ByType[*m.AlertDialog]()) })
	tester.PumpAndSettle()
	for _, text := range noUnsafeText(t, tester) {
		if strings.Contains(text, "PRIVATE KEY") || strings.Contains(text, "CERTIFICATE") {
			t.Errorf("a key is shown: %q", text)
		}
	}
}

// TestAHostilePhoneIsShownSafe shows a phone and an app whose every text holds control and
// format characters: nothing on the screen keeps them (docs/SPEC.md §17).
func TestAHostilePhoneIsShownSafe(t *testing.T) {
	evil := "\x1b[2J\u202e\u200b\x7f"
	phone := android.Phone{Serial: "EVIL1", State: android.StateDevice, Model: "Pixel" + evil, Release: "15" + evil, API: 35, ABIs: []string{android.ABIArm64}}
	fake := phonesFake(t, phone, apptest.Phones()[0])
	apps := apptest.PhoneApps("EVIL1", "Pixel")
	apps[0].Label, apps[0].Name, apps[0].Version, apps[0].AppID, apps[0].AvailableVersion = "Evil"+evil, "evil"+evil, "v1"+evil, "io.evil"+evil, "v2"+evil
	apps[0].Missing = false
	fake.SetPhoneApps("EVIL1", apps)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openPhones(t, tester, s)
	if texts := noUnsafeText(t, tester); !slices.ContainsFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Evil") }) {
		t.Errorf("the hostile app is not shown: %q", texts)
	}
	tap(tester, gluttertest.ByType[*m.DropdownButton[string]]())
	noUnsafeText(t, tester)
}
