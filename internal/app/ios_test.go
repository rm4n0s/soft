package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/ios/iostest"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
	"github.com/rm4n0s/soft/internal/core/store"
)

// otherTeam is a second made-up team.
const otherTeam = "Q7W3E9R2T5"

// deviceApp is an application with the real Go command over a proxy that holds the fake
// glutter-ios, a fake Xcode with devices and Simulators, and a clock the test moves.
type deviceApp struct {
	a     *App
	proxy *gotooltest.Proxy
	xcode *iostest.Fake
	log   string
	iso   storagetest.Isolated
	clock *testClock
}

// testClock is a clock that a test moves.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

// requireIOS skips a test on a system without iOS (Linux), and one of a Simulator on a Mac
// without Apple silicon.
func requireIOS(t *testing.T, simulator bool) {
	t.Helper()
	if err := ios.Supported(); err != nil {
		t.Skip("iOS apps are built on macOS only")
	}
	if err := ios.SimulatorSupported(); simulator && err != nil {
		t.Skip("the Simulators of glutter-ios need Apple silicon")
	}
}

// newDeviceApp opens a deviceApp with the devices and Simulators, the Apple Development
// certificate of testTeam in the keychain and the clock at iosNow; the Glutter application
// example.com/notes for ios is in the proxy at v1.0.0.
func newDeviceApp(t *testing.T, devices []iostest.Device, sims ...iostest.Simulator) deviceApp {
	t.Helper()
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	proxy.AddAndroidTools(t)
	log := filepath.Join(t.TempDir(), "tools.log")
	xcode := iostest.New(devices, sims...)
	xcode.SetCertificates(iostest.Certificate(t, testTeam, iosNow.AddDate(0, -1, 0), iosNow.AddDate(1, 0, 0)))
	clock := &testClock{t: iosNow}
	a, err := Open(context.Background(), Options{Program: "soft", Env: iso.Env.With(proxy.Env()).With(storage.Env{gotooltest.EnvToolLog: log}),
		IOSRunner: xcode, Now: clock.now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	d := deviceApp{a: a, proxy: proxy, xcode: xcode, log: log, iso: iso, clock: clock}
	d.notes(t, "v1.0.0")
	return d
}

// notes puts the Glutter application example.com/notes for ios into the proxy at version.
func (d deviceApp) notes(t *testing.T, version string) {
	t.Helper()
	d.proxy.Add(t, "example.com/notes", version, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil))
}

// built says whether glutter-ios ran.
func (d deviceApp) built(t *testing.T) bool {
	t.Helper()
	return len(mustGlob(t, d.log)) != 0
}

// deviceYes is an IOSConfirm that says yes and keeps the questions; check, when set, runs at
// each question.
type deviceYes struct {
	questions []IOSQuestion
	check     func(IOSQuestion)
}

func (y *deviceYes) confirm(_ context.Context, q IOSQuestion) (bool, error) {
	y.questions = append(y.questions, q)
	if y.check != nil {
		y.check(q)
	}
	return true, nil
}

func TestAnInstallOnAnIPhone(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	d := newDeviceApp(t, []iostest.Device{iostest.IPhone(testPhoneUDID, "Alex’s iPhone")}, iostest.Sim(testSimUDID, "iPhone 17"))
	var y deviceYes
	var st stages
	results, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, st.progress)
	if err != nil {
		t.Fatal(err)
	}
	r := results[0]
	if len(results) != 1 || r.Name != "notes" || r.AppID != "io.example.notes" || r.Label != "Notes" || r.After != "v1.0.0" || r.Before != "" ||
		r.Tool != "glutter-ios "+gotooltest.GlutterVersion || r.Device != "Alex’s iPhone" || r.Simulator || !r.Updated || !r.Expires.Equal(iostest.ProfileEnd) ||
		!slices.Equal(r.Warnings, []string{IOSTrustWords}) {
		t.Fatalf("results %+v", results)
	}
	want := "Soft will build Notes v1.0.0 for iOS with glutter-ios v1.17.16 (run with go run, from github.com/rm4n0s/glutter at that version), " +
		"sign it with your Apple development team ABCDE12345 through Xcode, and install it on Alex’s iPhone (iPhone 12, " + testPhoneUDID + "). " +
		"An app of a free team stops opening after 7 days; `soft ios update` renews it."
	if len(y.questions) != 1 || IOSQuestionWords(y.questions[0]) != want {
		t.Errorf("the question: %q", IOSQuestionWords(y.questions[0]))
	}
	wantStages := []string{"example.com/notes@latest resolving", "notes reading", "notes building", "notes signing", "notes building", "notes installing", "notes done"}
	if !slices.Equal(st.got, wantStages) {
		t.Errorf("stages %q", st.got)
	}
	if apps := d.xcode.Apps(testPhoneUDID); !slices.Equal(apps, []string{"io.example.notes"}) {
		t.Errorf("the device's apps %q", apps)
	}
	if d.xcode.Booted(testSimUDID) {
		t.Error("an install on a device booted a Simulator")
	}
	list, err := d.a.IOSApps(ctx, "")
	if err != nil || len(list) != 1 {
		t.Fatalf("IOSApps() = %+v, %v", list, err)
	}
	row := list[0]
	if row.Device != testPhoneUDID || row.Simulator || row.Model != "Alex’s iPhone (iPhone 12)" || row.Version != "v1.0.0" || row.Query != "latest" ||
		row.Package != "example.com/notes/cmd/notes" || row.Team != testTeam || !row.ExpiresAt.Equal(iostest.ProfileEnd) || !strings.HasPrefix(row.Toolchain, "go") ||
		row.Tool != "glutter-ios v1.17.16" || row.Missing || !row.InstalledAt.Equal(iosNow) {
		t.Errorf("the device's list: %+v", row)
	}
	if got := IOSExpiryWords(row.ExpiresAt, iosNow); got != "expires in 7 days" {
		t.Errorf("IOSExpiryWords() = %q", got)
	}
	// A second install asks again, replaces the app and says nothing of the trust.
	d.clock.set(iosNow.Add(time.Hour))
	results, err = d.a.IOSInstall(ctx, testPhoneUDID, []string{"example.com/notes/cmd/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil)
	if err != nil || results[0].Before != "v1.0.0" || len(results[0].Warnings) != 0 || len(y.questions) != 2 {
		t.Fatalf("the second install: %+v, %v", results, err)
	}
	if list, err := d.a.IOSApps(ctx, "Alex’s iPhone"); err != nil || !list[0].InstalledAt.Equal(iosNow) || !list[0].UpdatedAt.Equal(iosNow.Add(time.Hour)) {
		t.Errorf("the second install's list: %+v, %v", list, err)
	}
	if programs, err := d.a.Programs(ctx); err != nil || len(programs) != 0 {
		t.Errorf("an install on a device installed on the computer: %+v, %v", programs, err)
	}
}

func TestAnInstallOnTheSimulator(t *testing.T) {
	requireIOS(t, true)
	ctx := context.Background()
	d := newDeviceApp(t, nil, iostest.Sim(testSimUDID, "iPhone 17"))
	d.xcode.SetCertificates()
	_, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{}, nil)
	errtest.Route(t, err, "App.chosenDevice->findIOSDevice.IOSNoDevice")
	// The Simulator is booted after the question, before the build; it needs no team.
	y := deviceYes{check: func(IOSQuestion) {
		if d.xcode.Booted(testSimUDID) || d.built(t) {
			t.Error("the Simulator was booted, or something built, before the question")
		}
	}}
	results, err := d.a.IOSInstall(ctx, "iPhone 17", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !results[0].Simulator || !results[0].Expires.IsZero() || len(results[0].Warnings) != 0 || !d.xcode.Booted(testSimUDID) {
		t.Errorf("results %+v", results)
	}
	want := "Soft will build Notes v1.0.0 for iOS with glutter-ios v1.17.16 (run with go run, from github.com/rm4n0s/glutter at that version), " +
		"and install it on the Simulator iPhone 17 (iOS 27.2)."
	if len(y.questions) != 1 || IOSQuestionWords(y.questions[0]) != want {
		t.Errorf("the question: %+v", y.questions)
	}
	if got := IOSInstallWords(results[0]); got != "installed notes v1.0.0 on the Simulator iPhone 17" {
		t.Errorf("IOSInstallWords() = %q", got)
	}
	list, err := d.a.IOSApps(ctx, "")
	if err != nil || len(list) != 1 || !list[0].Simulator || list[0].Team != "" || !list[0].ExpiresAt.IsZero() || list[0].Model != "iPhone 17" {
		t.Errorf("the Simulator's list: %+v, %v", list, err)
	}
	// Open, remove and the list of a Simulator.
	if err := d.a.IOSOpen(ctx, "", "notes"); err != nil {
		t.Fatal(err)
	}
	if got := d.xcode.Launched(); len(got) != 1 || !strings.Contains(got[0], "io.example.notes") {
		t.Errorf("launched %q", got)
	}
	if removed, err := d.a.IOSRemove(ctx, "", []string{"notes"}, nil); err != nil || len(removed) != 1 || len(d.xcode.Apps(testSimUDID)) != 0 {
		t.Errorf("IOSRemove() = %q, %v", removed, err)
	}
}

func TestAnInstallOnAnIOSDeviceRefusals(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	no := func(context.Context, IOSQuestion) (bool, error) { return false, nil }
	phone := iostest.IPhone(testPhoneUDID, "Alex’s iPhone")
	pad := iostest.Device{UDID: "00008103-000F0E0D0C0B001E", Name: "Alex’s iPad", Model: "iPad Air", OS: "18.7", Paired: true, DevMode: true, Connected: true}
	unpaired, devOff, gone := phone, phone, phone
	unpaired.Paired = false
	devOff.DevMode = false
	gone.Connected = false
	twin := pad
	twin.Name = phone.Name
	tests := []struct {
		name    string
		devices []iostest.Device
		device  string
		setup   func(d deviceApp)
		opts    IOSInstallOptions
		route   string
	}{
		{"a no", []iostest.Device{phone}, "", nil, IOSInstallOptions{Confirm: no}, "App.installIOSTarget.IOSDeclined"},
		{"nothing to ask", []iostest.Device{phone}, "", nil, IOSInstallOptions{}, "App.installIOSTarget.IOSNotConfirmed"},
		{"an app of somebody else", []iostest.Device{phone}, "", func(d deviceApp) { d.xcode.SetApps(testPhoneUDID, "io.example.notes") },
			IOSInstallOptions{Confirm: no}, "App.installIOSTarget.IOSAppExists"},
		{"no device", nil, "", nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->findIOSDevice.IOSNoDevice"},
		{"two devices", []iostest.Device{phone, pad}, "", nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->findIOSDevice.IOSDeviceAmbiguous"},
		{"two devices of a name", []iostest.Device{phone, twin}, "Alex’s iPhone", nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->findIOSDevice.IOSDeviceNameAmbiguous"},
		{"a device that is not there", []iostest.Device{phone}, "Bo’s iPhone", nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->findIOSDevice.IOSDeviceNotFound"},
		{"an unpaired device", []iostest.Device{unpaired}, "", nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->usableDevice.IOSDeviceUnpaired"},
		{"Developer Mode off", []iostest.Device{devOff}, "", nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->usableDevice.IOSDeveloperModeOff"},
		{"a disconnected device", []iostest.Device{gone}, testPhoneUDID, nil, IOSInstallOptions{Confirm: no}, "App.chosenDevice->usableDevice.IOSDeviceDisconnected"},
		{"no team", []iostest.Device{phone}, "", func(d deviceApp) { d.xcode.SetCertificates() }, IOSInstallOptions{Confirm: no}, "App.startIOSRun->App.IOSTeam.IOSNoTeam"},
		{"two teams", []iostest.Device{phone}, "", func(d deviceApp) {
			d.xcode.SetCertificates(iostest.Certificate(t, testTeam, iosNow.AddDate(0, -1, 0), iosNow.AddDate(1, 0, 0)),
				iostest.Certificate(t, otherTeam, iosNow.AddDate(0, -1, 0), iosNow.AddDate(1, 0, 0)))
		}, IOSInstallOptions{Confirm: no}, "App.startIOSRun->App.IOSTeam.IOSTeamAmbiguous"},
		{"the device's refusal", []iostest.Device{phone}, "", func(d deviceApp) {
			d.xcode.Refuse("devicectl device install", `{"error":{"domain":"com.apple.dt.CoreDeviceError","code":3002,"userInfo":{"NSLocalizedDescription":{"string":"The app is too new."}}}}`)
		}, IOSInstallOptions{Confirm: func(context.Context, IOSQuestion) (bool, error) { return true, nil }}, "IOSInstallRefused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDeviceApp(t, tt.devices)
			if tt.setup != nil {
				tt.setup(d)
			}
			_, err := d.a.IOSInstall(ctx, tt.device, []string{"example.com/notes"}, tt.opts, nil)
			errtest.Route(t, err, tt.route)
			if list, err := d.a.store.IOSApps(ctx, testPhoneUDID); err != nil || len(list) != 0 {
				t.Errorf("the device's list: %+v, %v", list, err)
			}
			if tt.route != "IOSInstallRefused" && d.built(t) {
				t.Error("something was built")
			}
			if tt.name == "an app of somebody else" && !slices.Equal(d.xcode.Apps(testPhoneUDID), []string{"io.example.notes"}) {
				t.Error("somebody else's app was touched")
			}
		})
	}
	t.Run("an app of somebody else on a Simulator", func(t *testing.T) {
		requireIOS(t, true)
		d := newDeviceApp(t, nil, iostest.Sim(testSimUDID, "iPhone 17"))
		d.xcode.SetApps(testSimUDID, "io.example.notes")
		var y deviceYes
		_, err := d.a.IOSInstall(ctx, testSimUDID, []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil)
		errtest.Route(t, err, "App.installIOSTarget.IOSSimulatorAppExists")
		if d.built(t) || !d.xcode.Booted(testSimUDID) {
			t.Error("something was built, or the Simulator was not booted")
		}
	})
	t.Run("the only device, not ready", func(t *testing.T) {
		d := newDeviceApp(t, []iostest.Device{devOff}, iostest.Sim(testSimUDID, "iPhone 17"))
		_, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: no}, nil)
		errtest.Route(t, err, "App.chosenDevice->usableDevice.IOSDeveloperModeOff")
	})
	t.Run("a device before a Simulator", func(t *testing.T) {
		booted := iostest.Sim(testSimUDID, "iPhone 17")
		booted.Booted = true
		d := newDeviceApp(t, []iostest.Device{phone}, booted)
		var y deviceYes
		if _, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil); err != nil {
			t.Fatal(err)
		}
		if y.questions[0].Simulator || len(d.xcode.Apps(testSimUDID)) != 0 {
			t.Errorf("the question %+v", y.questions[0])
		}
	})
}

func TestPickingForAnIOSDevice(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	d := newDeviceApp(t, []iostest.Device{iostest.IPhone(testPhoneUDID, "Alex’s iPhone")})
	d.proxy.Add(t, "example.com/pair", "v1.0.0", gotooltest.GlutterApp("example.com/pair", gotooltest.GlutterVersion, map[string]string{
		"cmd/notes/main.go": "package main\n\nimport _ \"github.com/rm4n0s/glutter/foundation\"\n\nfunc main() {}\n",
		"cmd/sync/main.go":  "package main\n\nimport _ \"github.com/rm4n0s/glutter/foundation\"\n\nfunc main() {}\n",
		"cmd/desk/main.go":  "package main\n\nfunc main() {}\n",
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\nplatforms = [\"ios\"]\n" +
			"[[app]]\ncmd = \"./cmd/sync\"\nname = \"Sync\"\nid = \"io.example.sync\"\nplatforms = [\"ios\", \"android\"]\n" +
			"[[app]]\ncmd = \"./cmd/desk\"\nname = \"Desk\"\nid = \"desk\"\n",
	}))
	_, err := d.a.IOSInstall(ctx, "", []string{"example.com/pair"}, IOSInstallOptions{}, nil)
	meta := errtest.Route(t, err, "App.iosTargets->App.pickIOS.IOSPickNeeded")
	if meta["choices"] != "notes, sync" {
		t.Errorf("metadata %v", meta)
	}
	k := &asked{answer: []int{1}}
	var y deviceYes
	results, err := d.a.IOSInstall(ctx, "", []string{"example.com/pair"}, IOSInstallOptions{Pick: k.pick, Confirm: y.confirm}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(k.questions) != 1 || len(k.questions[0].Choices) != 2 || results[0].AppID != "io.example.sync" {
		t.Errorf("questions %+v, results %+v", k.questions, results)
	}
	_, err = d.a.IOSInstall(ctx, "", []string{"example.com/pair/cmd/desk"}, IOSInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.iosTargets.IOSNotSupported")
	_, err = d.a.IOSInstall(ctx, "", []string{"example.com/pair/..."}, IOSInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.iosTargets.IOSPatternRefused")
	_, err = d.a.IOSInstall(ctx, "", nil, IOSInstallOptions{}, nil)
	errtest.Route(t, err, "App.IOSInstall.IOSNoArguments")
	k = &asked{answer: nil}
	_, err = d.a.IOSInstall(ctx, "", []string{"example.com/pair"}, IOSInstallOptions{Pick: k.pick, Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.iosTargets->App.pickIOS.IOSNothingPicked")
	evil := func(context.Context, PickQuestion) ([]string, error) {
		return []string{"example.com/pair/cmd/desk"}, nil
	}
	_, err = d.a.IOSInstall(ctx, "", []string{"example.com/pair"}, IOSInstallOptions{Pick: evil, Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.iosTargets->App.pickIOS.IOSPickInvalid")
	d.proxy.Add(t, "example.com/desk", "v1.0.0", gotooltest.MainModule("example.com/desk", "desk", "desk", nil))
	_, err = d.a.IOSInstall(ctx, "", []string{"example.com/desk"}, IOSInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.iosTargets->App.pickIOS.IOSNothingToPick")
}

func TestCheckUpdateRemoveAndOpenOnAnIPhone(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	phone := iostest.IPhone(testPhoneUDID, "Alex’s iPhone")
	d := newDeviceApp(t, []iostest.Device{phone})
	var y deviceYes
	if _, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	// The developer is not trusted yet; then it is.
	d.xcode.Untrust("io.example.notes")
	errtest.Route(t, d.a.IOSOpen(ctx, "", "notes"), "App.IOSOpen->Tool.Launch.IOSLaunchUntrusted")
	d.xcode.Trust("io.example.notes")
	if err := d.a.IOSOpen(ctx, "", "notes"); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, d.a.IOSOpen(ctx, "", "viewer"), "App.IOSOpen->findIOSApps.IOSAppNotInList")

	// The check needs no device; it records what it found for that device.
	d.xcode.SetDevices()
	d.notes(t, "v1.1.0")
	checks, err := d.a.IOSCheck(ctx, testPhoneUDID, nil, nil)
	if err != nil || len(checks) != 1 || checks[0].State != Outdated || checks[0].Available != "v1.1.0" {
		t.Fatalf("IOSCheck() = %+v, %v", checks, err)
	}
	if list, err := d.a.IOSApps(ctx, testPhoneUDID); err != nil || list[0].AvailableVersion != "v1.1.0" || list[0].Missing ||
		IOSAppStateWords(list[0], iosNow) != "update available (v1.1.0)" {
		t.Errorf("the check was not recorded: %+v, %v", list, err)
	}
	_, err = d.a.IOSCheck(ctx, "", nil, nil)
	errtest.Route(t, err, "App.listedDevice->findIOSDevice.IOSNoDevice")
	_, err = d.a.IOSCheck(ctx, testPhoneUDID, []string{"viewer"}, nil)
	errtest.Route(t, err, "App.IOSCheck->findIOSApps.IOSAppNotInList")

	d.xcode.SetDevices(phone)
	results, err := d.a.IOSUpdate(ctx, "", nil, y.confirm, nil)
	if err != nil || len(results) != 1 || !results[0].Updated || results[0].Before != "v1.0.0" || results[0].After != "v1.1.0" || results[0].State != Outdated {
		t.Fatalf("IOSUpdate() = %+v, %v", results, err)
	}
	if got := IOSUpdateWords(results[0]); got != "updated notes v1.0.0 -> v1.1.0 on Alex’s iPhone" {
		t.Errorf("IOSUpdateWords() = %q", got)
	}
	list, err := d.a.IOSApps(ctx, "")
	if err != nil || list[0].Version != "v1.1.0" || list[0].AvailableVersion != "" || !list[0].InstalledAt.Equal(iosNow) || len(y.questions) != 2 {
		t.Errorf("after the update: %+v, %v", list, err)
	}

	// Six days later the profile ends within two days; eight days later it ended.
	d.clock.set(iosNow.AddDate(0, 0, 6))
	if checks, err := d.a.IOSCheck(ctx, "", nil, nil); err != nil || checks[0].State != Expiring {
		t.Errorf("an expiring app: %+v, %v", checks, err)
	}
	d.clock.set(iosNow.AddDate(0, 0, 8))
	if checks, err := d.a.IOSCheck(ctx, "", nil, nil); err != nil || checks[0].State != Expired {
		t.Errorf("an expired app: %+v, %v", checks, err)
	}
	if list, err := d.a.IOSApps(ctx, ""); err != nil || IOSAppStateWords(list[0], d.clock.now()) != "expired" || IOSExpiryWords(list[0].ExpiresAt, d.clock.now()) != "expired" {
		t.Errorf("the list of an expired app: %+v, %v", list, err)
	}
	errtest.Route(t, d.a.IOSOpen(ctx, "", "notes"), "App.IOSOpen.IOSAppExpired")
	// An update renews it at the version installed, and asks again.
	renewed := iosNow.AddDate(0, 0, 15)
	d.xcode.SetProfileEnd(renewed)
	results, err = d.a.IOSUpdate(ctx, "", nil, y.confirm, nil)
	if err != nil || !results[0].Updated || results[0].State != Expired || results[0].After != "v1.1.0" || !results[0].Expires.Equal(renewed) ||
		len(y.questions) != 3 || !y.questions[2].Renewal {
		t.Fatalf("the renewal: %+v, %v", results, err)
	}
	if got := IOSUpdateWords(results[0]); got != "renewed notes v1.1.0 on Alex’s iPhone" {
		t.Errorf("IOSUpdateWords() = %q", got)
	}
	if !strings.HasSuffix(IOSQuestionWords(y.questions[2]), " This builds the version installed again, for a new profile.") {
		t.Errorf("the renewal's question: %q", IOSQuestionWords(y.questions[2]))
	}
	if err := d.a.IOSOpen(ctx, "", "notes"); err != nil {
		t.Errorf("the renewed app does not open: %v", err)
	}
	if results, err := d.a.IOSUpdate(ctx, "", nil, y.confirm, nil); err != nil || results[0].Updated || results[0].State != UpToDate || len(y.questions) != 3 {
		t.Errorf("an update of nothing: %+v, %v", results, err)
	}

	// An app its owner removed on the device is missing; an update installs it again.
	d.xcode.Forget(testPhoneUDID, "io.example.notes")
	if list, err := d.a.IOSApps(ctx, ""); err != nil || !list[0].Missing {
		t.Errorf("a missing app: %+v, %v", list, err)
	}
	if results, err := d.a.IOSUpdate(ctx, "", []string{"io.example.notes"}, y.confirm, nil); err != nil || results[0].State != Missing || !results[0].Updated {
		t.Errorf("the update of a missing app: %+v, %v", results, err)
	}

	removed, err := d.a.IOSRemove(ctx, "", []string{"notes"}, nil)
	if err != nil || !slices.Equal(removed, []string{"notes"}) || len(d.xcode.Apps(testPhoneUDID)) != 0 {
		t.Errorf("IOSRemove() = %q, %v; the device has %q", removed, err, d.xcode.Apps(testPhoneUDID))
	}
	if list, err := d.a.IOSApps(ctx, ""); err != nil || len(list) != 0 {
		t.Errorf("the list after the removal: %+v, %v", list, err)
	}
	_, err = d.a.IOSRemove(ctx, "", nil, nil)
	errtest.Route(t, err, "App.IOSRemove.IOSRemoveNoNames")
	_, err = d.a.IOSRemove(ctx, "", []string{"notes"}, nil)
	errtest.Route(t, err, "App.IOSRemove->findIOSApps.IOSAppNotInList")
}

func TestRemovingAnIOSAppAlreadyGone(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	d := newDeviceApp(t, []iostest.Device{iostest.IPhone(testPhoneUDID, "Alex’s iPhone")})
	var y deviceYes
	if _, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	d.xcode.Forget(testPhoneUDID, "io.example.notes")
	if removed, err := d.a.IOSRemove(ctx, "", []string{"notes"}, nil); err != nil || len(removed) != 1 {
		t.Errorf("IOSRemove() = %q, %v", removed, err)
	}
	for _, c := range d.xcode.Calls() {
		if strings.Contains(c, "uninstall") {
			t.Errorf("an app that is gone was uninstalled: %q", c)
		}
	}
}

func TestAnIOSUpdateWhoseAppIsGone(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	d := newDeviceApp(t, []iostest.Device{iostest.IPhone(testPhoneUDID, "Alex’s iPhone")})
	var y deviceYes
	if _, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	d.proxy.Add(t, "example.com/notes", "v1.1.0", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\nplatforms = [\"android\"]\n",
	}))
	results, err := d.a.IOSUpdate(ctx, "", nil, y.confirm, nil)
	errtest.Route(t, err, "App.IOSUpdate->App.updateIOSApp.IOSUpdateGone")
	if len(results) != 1 || results[0].Updated || results[0].Err == nil || len(y.questions) != 1 {
		t.Errorf("results %+v", results)
	}
}

// TestSomebodyElsesIOSAppIsNeverTouched checks that an app on the device that Soft's list does
// not hold is neither removed, updated, checked nor started, by its name or its bundle
// identifier (docs/SPEC.md §17, §23.5).
func TestSomebodyElsesIOSAppIsNeverTouched(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	d := newDeviceApp(t, []iostest.Device{iostest.IPhone(testPhoneUDID, "Alex’s iPhone")})
	var y deviceYes
	if _, err := d.a.IOSInstall(ctx, "", []string{"example.com/notes"}, IOSInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	d.xcode.SetApps(testPhoneUDID, "com.bank.app")
	before := len(d.xcode.Calls())
	for _, name := range []string{"com.bank.app", "app", "bank"} {
		_, err := d.a.IOSRemove(ctx, "", []string{name}, nil)
		errtest.Route(t, err, "App.IOSRemove->findIOSApps.IOSAppNotInList")
		_, err = d.a.IOSUpdate(ctx, "", []string{name}, y.confirm, nil)
		errtest.Route(t, err, "App.IOSUpdate->findIOSApps.IOSAppNotInList")
		errtest.Route(t, d.a.IOSOpen(ctx, "", name), "App.IOSOpen->findIOSApps.IOSAppNotInList")
		_, err = d.a.IOSCheck(ctx, "", []string{name}, nil)
		errtest.Route(t, err, "App.IOSCheck->findIOSApps.IOSAppNotInList")
	}
	for _, c := range d.xcode.Calls()[before:] {
		if strings.Contains(c, "com.bank.app") || strings.Contains(c, "uninstall") || strings.Contains(c, "install app") || strings.Contains(c, "launch") {
			t.Errorf("somebody else's app was touched: %q", c)
		}
	}
	if _, err := d.a.IOSRemove(ctx, "", []string{"notes"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := d.xcode.Apps(testPhoneUDID); !slices.Equal(got, []string{"com.bank.app"}) {
		t.Errorf("the device has %q", got)
	}
}

func TestTheIOSTeam(t *testing.T) {
	requireIOS(t, false)
	ctx := context.Background()
	d := newDeviceApp(t, nil)
	team, err := d.a.IOSTeam(ctx)
	if err != nil || team.Team != testTeam || team.FromSetting || !slices.Equal(team.Found, []string{testTeam}) {
		t.Errorf("IOSTeam() = %+v, %v", team, err)
	}
	if got := IOSTeamWords(team); got != "ABCDE12345 (the Apple Development certificate in the keychain)" {
		t.Errorf("IOSTeamWords() = %q", got)
	}
	if err := d.a.Set(ctx, settings.IOSTeam, otherTeam); err != nil {
		t.Fatal(err)
	}
	team, err = d.a.IOSTeam(ctx)
	if err != nil || team.Team != otherTeam || !team.FromSetting || IOSTeamWords(team) != "Q7W3E9R2T5 (the setting ios.team)" {
		t.Errorf("IOSTeam() with the setting = %+v, %v", team, err)
	}
	// The setting gives the team even when the keychain cannot be read.
	d.xcode.Fail("find-certificate", "security: SecKeychainSearchCopyNext", 44, "")
	if team, err := d.a.IOSTeam(ctx); err != nil || team.Team != otherTeam {
		t.Errorf("IOSTeam() without the keychain = %+v, %v", team, err)
	}
}

func TestFindIOSDevice(t *testing.T) {
	phone := ios.Device{UDID: "P1", Name: "Phone", State: ios.StateAvailable}
	off := ios.Device{UDID: "P2", Name: "Old", State: ios.StateDisconnected}
	sim := ios.Device{UDID: "S1", Name: "iPhone 17", State: ios.StateBooted, Simulator: true}
	down := ios.Device{UDID: "S2", Name: "iPad", State: ios.StateShutdown, Simulator: true}
	tests := []struct {
		devices []ios.Device
		device  string
		want    string
		tag     string
	}{
		{[]ios.Device{off, phone, sim}, "", "P1", ""},
		{[]ios.Device{off, sim, down}, "", "S1", ""},
		{[]ios.Device{off, down}, "", "P2", ""},
		{[]ios.Device{down}, "", "", "IOSNoDevice"},
		{[]ios.Device{off, off, down}, "", "", "IOSNoDevice"},
		{[]ios.Device{phone, sim}, "S1", "S1", ""},
		{[]ios.Device{phone, down}, "iPad", "S2", ""},
		{[]ios.Device{phone, phone}, "", "", "IOSDeviceAmbiguous"},
		{[]ios.Device{phone}, "Nope", "", "IOSDeviceNotFound"},
	}
	for _, tt := range tests {
		d, err := findIOSDevice(tt.devices, tt.device)
		if tt.tag != "" {
			errtest.Route(t, err, "findIOSDevice."+tt.tag)
			continue
		}
		if err != nil || d.UDID != tt.want {
			t.Errorf("findIOSDevice(%v, %q) = %+v, %v", tt.devices, tt.device, d, err)
		}
	}
}

func TestIOSWords(t *testing.T) {
	evil := "\x1b[2J"
	now := iosNow
	tests := []struct{ got, want string }{
		{IOSExpiryWords(time.Time{}, now), ""},
		{IOSExpiryWords(now.Add(5*24*time.Hour+time.Hour), now), "expires in 5 days"},
		{IOSExpiryWords(now.Add(30*time.Hour), now), "expires in 1 day"},
		{IOSExpiryWords(now.Add(time.Hour), now), "expires in less than a day"},
		{IOSExpiryWords(now, now), "expired"},
		{IOSDeviceStateWords(ios.Device{State: ios.StateAvailable}), "ready"},
		{IOSDeviceStateWords(ios.Device{State: ios.StateUnpaired}), "not trusted yet: unlock it and tap Trust"},
		{IOSDeviceStateWords(ios.Device{State: ios.StateShutdown, Simulator: true}), "shut down"},
		{IOSDeviceStateWords(ios.Device{State: ios.StateDisconnected}), "disconnected"},
		{IOSDeviceWords(ios.Device{Name: "Alex’s iPhone" + evil, Model: "iPhone 12", OSVersion: "18.7"}), "Alex’s iPhone�[2J (iPhone 12), iOS 18.7"},
		{IOSDeviceWords(ios.Device{Name: "iPhone 17", Model: "iPhone 17", OSVersion: "27.2", Simulator: true}), "Simulator iPhone 17, iOS 27.2"},
		{IOSKindWords(ios.Device{Simulator: true}), "simulator"},
		{IOSInstallWords(IOSResult{Name: "notes", After: "v1"}), "notes was not installed"},
		{IOSInstallWords(IOSResult{Name: "notes", Before: "v1", After: "v1", Updated: true, Device: "Pad"}), "installed notes v1 again on Pad"},
		{IOSUpdateWords(IOSResult{Name: "notes", After: "v1", State: UpToDate}), "notes v1 is up to date"},
		{IOSUpdateWords(IOSResult{Name: "notes", After: "v1", State: CheckFailed}), "notes was not updated"},
		{IOSAppStateWords(IOSApp{Missing: true}, now), "missing"},
		{IOSAppStateWords(IOSApp{}, now), ""},
		{StateWords(Expiring), "about to expire"},
		{IOSDeviceAdviceWords(ios.Device{Name: "Pad", State: ios.StateAvailable}), ""},
		{IOSDeviceAdviceWords(ios.Device{Name: "Sim", State: ios.StateShutdown, Simulator: true}), ""},
		{IOSDeviceAdviceWords(ios.Device{Name: "Pad" + evil, State: ios.StateUnpaired}), "Pad�[2J does not trust this Mac yet. Unlock it and tap Trust when it asks."},
		{IOSDeviceAdviceWords(ios.Device{Name: "Pad", State: ios.StateDeveloperModeOff}), "Developer Mode is off on Pad. Turn it on in Settings, Privacy & Security, Developer Mode, and let the device restart."},
		{IOSDeviceAdviceWords(ios.Device{State: ios.StateDeveloperModeOff}), "Developer Mode is off on the device. Turn it on in Settings, Privacy & Security, Developer Mode, and let the device restart."},
		{IOSDeviceAdviceWords(ios.Device{State: ios.StateDisconnected}), "The device is not connected. Connect it with its cable and unlock it."},
	}
	for i, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%d: %q, want %q", i, tt.got, tt.want)
		}
	}
}

func TestFindIOSApps(t *testing.T) {
	a := store.IOSApp{AppID: "io.example.notes", Name: "notes"}
	b := store.IOSApp{AppID: "org.other.notes", Name: "notes"}
	c := store.IOSApp{AppID: "io.example.sync", Name: "sync"}
	list := []store.IOSApp{a, b, c}
	_, err := findIOSApps(list, []string{"notes"})
	meta := errtest.Route(t, err, "findIOSApps.IOSNameAmbiguous")
	if meta["ids"] != "io.example.notes, org.other.notes" {
		t.Errorf("metadata %v", meta)
	}
	got, err := findIOSApps(list, []string{"org.other.notes", "sync", "io.example.sync"})
	if err != nil || len(got) != 2 || got[0].AppID != "org.other.notes" || got[1].AppID != "io.example.sync" {
		t.Errorf("findIOSApps() = %+v, %v", got, err)
	}
	if got, err := findIOSApps(list, nil); err != nil || len(got) != 3 {
		t.Errorf("findIOSApps(nil) = %+v, %v", got, err)
	}
}
