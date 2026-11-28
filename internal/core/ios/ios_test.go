package ios_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/ios/iostest"
)

// The made-up devices and Simulators of the tests.
const (
	phoneUDID = "00008101-000A1B2C3D4E001E"
	padUDID   = "00008103-000F0E0D0C0B001E"
	simUDID   = "79F7118A-DDFC-4488-92A0-85E67937C472"
	appID     = "io.example.notes"
)

// tool returns a Tool over the fake, with its own work folder.
func tool(t *testing.T, f *iostest.Fake) ios.Tool {
	t.Helper()
	return ios.Tool{Runner: f, WorkDir: t.TempDir()}
}

// recorded returns a file of testdata: what Xcode 27.2 answered, with the names made up.
func recorded(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// noAnswersLeft fails the test if devicectl's JSON answers were left in the work folder.
func noAnswersLeft(t *testing.T, tl ios.Tool) {
	t.Helper()
	entries, err := os.ReadDir(tl.WorkDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("left in the work folder: %v", entries)
	}
}

// phone and sim are the Devices of the fake's iPhone and Simulator.
var (
	phone = ios.Device{UDID: phoneUDID, Name: "Alex’s iPhone", Model: "iPhone 12", OSVersion: "18.7.3", State: ios.StateAvailable}
	sim   = ios.Device{UDID: simUDID, Name: "iPhone 17", Model: "iPhone 17", OSVersion: "27.2", State: ios.StateShutdown, Simulator: true}
)

func TestFind(t *testing.T) {
	f := iostest.New(nil)
	dir, err := tool(t, f).Find(context.Background())
	if err != nil || dir != "/Applications/Xcode.app/Contents/Developer" {
		t.Fatalf("Find() = %q, %v", dir, err)
	}
	want := []string{"xcode-select -p", "xcrun --find devicectl", "xcrun --find simctl", "xcrun --find xcodebuild"}
	if calls := f.Calls(); !slices.Equal(calls, want) {
		t.Errorf("calls %q", calls)
	}
}

func TestFindRefuses(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *iostest.Fake)
		ctx   context.Context
		route string
	}{
		{"xcode-select does not start", func(f *iostest.Fake) { f.FailStart("-p") }, nil, "Tool.Find.IOSXcodeStartFailed"},
		{"no developer folder", func(f *iostest.Fake) { f.SetXcode("") }, nil, "Tool.Find.IOSXcodeMissing"},
		{"only the command-line tools", func(f *iostest.Fake) { f.SetXcode("/Library/Developer/CommandLineTools") }, nil, "Tool.Find.IOSXcodeNotApp"},
		{"a relative folder", func(f *iostest.Fake) { f.SetXcode("Xcode.app/Contents/Developer") }, nil, "Tool.Find.IOSXcodeNotApp"},
		{"no simctl", func(f *iostest.Fake) { f.Fail("--find simctl", "xcrun: error: unable to find utility", 72, "") }, nil, "Tool.Find.IOSXcodeToolMissing"},
		{"no devicectl", func(f *iostest.Fake) { f.FailStart("--find devicectl") }, nil, "Tool.Find.IOSXcodeToolMissing"},
		{"cancelled", func(*iostest.Fake) {}, errtest.Cancelled(), "Tool.Find.IOSXcodeCancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New(nil)
			tt.setup(f)
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			_, err := tool(t, f).Find(ctx)
			errtest.Route(t, err, tt.route)
		})
	}
}

func TestDevicesAsXcodeListsThem(t *testing.T) {
	f := iostest.New(nil)
	f.Answer("devicectl list devices", recorded(t, "devicectl-list-devices.json"))
	f.Answer("simctl list devices available --json", recorded(t, "simctl-list-devices.json"))
	tl := tool(t, f)
	devices, err := tl.Devices(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// devicectl lists four Simulators too: they are not devices.
	if devices[0] != phone {
		t.Errorf("the iPhone is %+v", devices[0])
	}
	sims := devices[1:]
	if len(sims) != 14 {
		t.Fatalf("%d Simulators: %+v", len(sims), sims)
	}
	byName := map[string]ios.Device{}
	for i, d := range sims {
		if !d.Simulator || d.State != ios.StateShutdown || d.OSVersion != "27.2" {
			t.Errorf("Simulator %+v", d)
		}
		if i > 0 && sims[i-1].Name > d.Name {
			t.Errorf("%q comes before %q", sims[i-1].Name, d.Name)
		}
		byName[d.Name] = d
	}
	if d := byName["glutter-iphone"]; d.UDID != simUDID || d.Model != "iPhone 17" {
		t.Errorf("glutter-iphone is %+v", d)
	}
	if d := byName["iPad Pro 13-inch (M5)"]; d.Model != "iPad Pro 13 inch M5 12GB" {
		t.Errorf("the iPad is %+v", d)
	}
	// The runtime of the iPhone Duo has a suffix; it is still iOS 27.2.
	if d := byName["iPhone Duo"]; d.Model != "iPhone Duo" {
		t.Errorf("the iPhone Duo is %+v", d)
	}
	calls := f.Calls()
	if len(calls) != 2 || !strings.HasPrefix(calls[0], "xcrun devicectl list devices --json-output "+tl.WorkDir+"/devicectl-") ||
		calls[1] != "xcrun simctl list devices available --json" {
		t.Errorf("calls %q", calls)
	}
	noAnswersLeft(t, tl)

	f.Answer("devicectl list devices", recorded(t, "devicectl-list-devices-developer-mode-off.json"))
	devices, err = tl.Devices(context.Background(), nil, nil)
	if err != nil || devices[0].State != ios.StateDeveloperModeOff || devices[0].UDID != phoneUDID {
		t.Errorf("with Developer Mode off: %+v, %v", devices[0], err)
	}

	// The same iPhone on its cable before devicectl opened a tunnel to it, as Xcode 27.2 lists it
	// then: "available (paired)" in devicectl's table.
	closed := recorded(t, "devicectl-list-devices.json")
	for _, r := range [][2]string{{`"tunnelState": "connected"`, `"tunnelState": "disconnected"`}, {`"state": "connected"`, `"state": "disconnected"`}} {
		if !strings.Contains(closed, r[0]) {
			t.Fatalf("the recorded list has no %s", r[0])
		}
		closed = strings.ReplaceAll(closed, r[0], r[1])
	}
	f.Answer("devicectl list devices", closed)
	f.Answer("simctl list devices available --json", recorded(t, "simctl-list-devices.json"))
	devices, err = tl.Devices(context.Background(), nil, nil)
	if err != nil || devices[0] != phone {
		t.Errorf("with its tunnel closed: %+v, %v", devices[0], err)
	}
}

func TestDeviceStates(t *testing.T) {
	on := iostest.IPhone(phoneUDID, "Alex’s iPhone")
	unpaired, devModeOff, disconnected, tunnelClosed := on, on, on, on
	unpaired.Paired = false
	devModeOff.DevMode = false
	disconnected.Connected = false
	tunnelClosed.TunnelClosed = true
	tests := []struct {
		name   string
		device iostest.Device
		state  string
		usable bool
	}{
		{"available", on, ios.StateAvailable, true},
		// devicectl opens the tunnel when a command needs it: a phone on its cable is ready before.
		{"on its cable, before devicectl opened a tunnel", tunnelClosed, ios.StateAvailable, true},
		{"unpaired", unpaired, ios.StateUnpaired, false},
		{"Developer Mode off", devModeOff, ios.StateDeveloperModeOff, false},
		{"disconnected", disconnected, ios.StateDisconnected, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			devices, err := tool(t, iostest.New([]iostest.Device{tt.device})).Devices(context.Background(), nil, nil)
			if err != nil || len(devices) != 1 {
				t.Fatalf("Devices() = %+v, %v", devices, err)
			}
			if d := devices[0]; d.State != tt.state || d.Usable() != tt.usable || d.Model != "iPhone 12" || d.OSVersion != "18.7.3" {
				t.Errorf("device %+v (usable %v)", d, d.Usable())
			}
		})
	}
	booted := iostest.Sim(simUDID, "iPhone 17")
	booted.Booted = true
	devices, err := tool(t, iostest.New(nil, booted)).Devices(context.Background(), nil, nil)
	if err != nil || len(devices) != 1 || devices[0].State != ios.StateBooted || !devices[0].Usable() {
		t.Errorf("a booted Simulator: %+v, %v", devices, err)
	}
}

func TestOnlyTheNewestSimulatorsAndThoseKept(t *testing.T) {
	old1 := iostest.Sim("A0000000-0000-4000-8000-000000000001", "Old iPhone")
	old1.Runtime = "26-4"
	old2 := iostest.Sim("A0000000-0000-4000-8000-000000000002", "Older iPad")
	old2.Runtime, old2.Type = "9-3", "iPad-Air"
	watch := iostest.Sim("A0000000-0000-4000-8000-000000000003", "Watch")
	watch.Type = "Apple-Watch-Series-11-46mm"
	newest := iostest.Sim(simUDID, "iPhone 17")
	f := iostest.New(nil, old1, old2, watch, newest)
	devices, err := tool(t, f).Devices(context.Background(), []string{old2.UDID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range devices {
		got = append(got, d.Name+" "+d.OSVersion+" "+d.Model)
	}
	if want := []string{"Older iPad 9.3 iPad Air", "iPhone 17 27.2 iPhone 17"}; !slices.Equal(got, want) {
		t.Errorf("Simulators %q, want %q", got, want)
	}
}

func TestHostileDevices(t *testing.T) {
	evil := iostest.IPhone(phoneUDID, "Evil\x1b[2J\u202e"+strings.Repeat("x", 500))
	evil.Model = "iPhone\x07 12"
	dash := iostest.IPhone("-rf", "Dash")
	many := []iostest.Device{evil, dash}
	for i := range ios.MaxDevices + 10 {
		many = append(many, iostest.IPhone("00008101-0000000000"+string(rune('A'+i/26))+string(rune('A'+i%26))+"001E", "Phone"))
	}
	devices, err := tool(t, iostest.New(many)).Devices(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != ios.MaxDevices {
		t.Errorf("%d devices, want at most %d", len(devices), ios.MaxDevices)
	}
	for _, d := range devices {
		if d.UDID == "-rf" {
			t.Error("a device of the UDID -rf was listed")
		}
		if d.UDID == phoneUDID {
			if strings.ContainsAny(d.Name+d.Model, "\x1b\x07\u202e") || utf8.RuneCountInString(d.Name) > 100 || !strings.HasSuffix(d.Name, "…") {
				t.Errorf("the hostile name was kept: %q %q", d.Name, d.Model)
			}
		}
	}

	// Only the deprecated fields, as an older Xcode writes them, and a simulated device.
	f := iostest.New(nil)
	f.Answer("devicectl list devices", `{"info":{"outcome":"success"},"result":{"devices":[
		{"hardwareProperties":{"reality":"physical","platform":"iOS","udid":"`+padUDID+`","marketingName":"iPad Air"},
		 "deviceProperties":{"name":"Pad","osVersionNumber":"17.5","developerModeStatus":"enabled"},
		 "connectionProperties":{"pairingState":"paired","tunnelState":"disconnected"}},
		{"hardwareProperties":{"reality":"simulated","platform":"iOS","udid":"`+simUDID+`"}},
		{"hardwareProperties":{"reality":"physical","platform":"watchOS","udid":"`+phoneUDID+`"}}]}}`)
	devices, err = tool(t, f).Devices(context.Background(), nil, nil)
	want := ios.Device{UDID: padUDID, Name: "Pad", Model: "iPad Air", OSVersion: "17.5", State: ios.StateDisconnected}
	if err != nil || len(devices) != 1 || devices[0] != want {
		t.Errorf("Devices() = %+v, %v", devices, err)
	}
}

func TestDevicesRefuse(t *testing.T) {
	nsError := `{"code":1,"domain":"com.apple.dt.CoreDeviceError","userInfo":{"NSLocalizedDescription":{"string":"No\u001b[2J way."}}}`
	tests := []struct {
		name  string
		setup func(f *iostest.Fake)
		route string
		words string
	}{
		{"devicectl does not start", func(f *iostest.Fake) { f.FailStart("devicectl list") }, "Tool.Devices.IOSDevicesStartFailed", ""},
		{"devicectl fails", func(f *iostest.Fake) { f.Fail("devicectl list", "ERROR: it broke", 1, nsError) }, "Tool.Devices.IOSDevicesFailed", "No�[2J way."},
		{"devicectl fails and says nothing", func(f *iostest.Fake) { f.Fail("devicectl list", "first\nERROR: it broke\n", 1, "") }, "Tool.Devices.IOSDevicesFailed", "ERROR: it broke"},
		{"the outcome is not a success", func(f *iostest.Fake) { f.Answer("devicectl list", `{"info":{"outcome":"failed"}}`) }, "Tool.Devices.IOSDevicesFailed", ""},
		{"no answer", func(f *iostest.Fake) { f.Answer("devicectl list", " ") }, "Tool.Devices->Tool.devicectl.IOSAnswerTooLarge", ""},
		{"an answer too large", func(f *iostest.Fake) { f.Answer("devicectl list", strings.Repeat(" ", ios.MaxAnswerBytes+1)) }, "Tool.Devices->Tool.devicectl.IOSAnswerTooLarge", ""},
		{"an answer that is not JSON", func(f *iostest.Fake) { f.Answer("devicectl list", "{nope") }, "Tool.Devices->Tool.devicectl.IOSAnswerInvalid", ""},
		{"a list that is not one", func(f *iostest.Fake) {
			f.Answer("devicectl list", `{"info":{"outcome":"success"},"result":{"devices":5}}`)
		}, "Tool.Devices.IOSDevicesInvalid", ""},
		{"simctl does not start", func(f *iostest.Fake) { f.FailStart("simctl list") }, "Tool.Devices->Tool.simulators.IOSSimulatorsFailed", ""},
		{"simctl fails", func(f *iostest.Fake) { f.Fail("simctl list", "simctl: it broke", 1, "") }, "Tool.Devices->Tool.simulators.IOSSimulatorsFailed", "simctl: it broke"},
		{"simctl's list is not JSON", func(f *iostest.Fake) { f.Answer("simctl list", "{nope") }, "Tool.Devices->Tool.simulators.IOSSimulatorsInvalid", ""},
		{"simctl's list is too large", func(f *iostest.Fake) {
			f.Answer("simctl list", `{"devices":{}}`+strings.Repeat(" ", ios.MaxAnswerBytes))
		}, "Tool.Devices->Tool.simulators.IOSSimulatorsInvalid", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
			tt.setup(f)
			tl := tool(t, f)
			_, err := tl.Devices(context.Background(), nil, nil)
			meta := errtest.Route(t, err, tt.route)
			if tt.words != "" && meta["words"] != tt.words {
				t.Errorf("words %q, want %q", meta["words"], tt.words)
			}
			noAnswersLeft(t, tl)
		})
	}
	t.Run("no work folder", func(t *testing.T) {
		tl := ios.Tool{Runner: iostest.New(nil), WorkDir: filepath.Join(t.TempDir(), "gone")}
		_, err := tl.Devices(context.Background(), nil, nil)
		errtest.Route(t, err, "Tool.Devices->Tool.devicectl.IOSAnswerFileFailed")
	})
	t.Run("cancelled", func(t *testing.T) {
		_, err := tool(t, iostest.New(nil)).Devices(errtest.Cancelled(), nil, nil)
		errtest.Route(t, err, "Tool.Devices.IOSDevicesCancelled")
	})
	t.Run("cancelled while the Simulators are listed", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		tl := tool(t, iostest.New(nil))
		tl.Runner = cancelOn{Runner: tl.Runner, args: "simctl list", cancel: cancel}
		_, err := tl.Devices(ctx, nil, nil)
		errtest.Route(t, err, "Tool.Devices->Tool.simulators.IOSSimulatorsCancelled")
	})
}

func TestBoot(t *testing.T) {
	ctx := context.Background()
	f := iostest.New(nil, iostest.Sim(simUDID, "iPhone 17"))
	tl := tool(t, f)
	if err := tl.Boot(ctx, simUDID, nil); err != nil || !f.Booted(simUDID) {
		t.Fatalf("Boot() = %v, booted %v", err, f.Booted(simUDID))
	}
	// One already booted is no error.
	if err := tl.Boot(ctx, simUDID, nil); err != nil {
		t.Errorf("a second Boot() = %v", err)
	}
	want := []string{"xcrun simctl boot " + simUDID, "xcrun simctl bootstatus " + simUDID + " -b",
		"xcrun simctl boot " + simUDID, "xcrun simctl bootstatus " + simUDID + " -b"}
	if calls := f.Calls(); !slices.Equal(calls, want) {
		t.Errorf("calls %q", calls)
	}

	tests := []struct {
		name  string
		udid  string
		setup func(f *iostest.Fake)
		route string
	}{
		{"an argument", "-h", func(*iostest.Fake) {}, "Tool.Boot.IOSBootArgInvalid"},
		{"an unknown Simulator", "B0000000-0000-4000-8000-000000000000", func(*iostest.Fake) {}, "Tool.Boot.IOSBootFailed"},
		{"simctl does not start", simUDID, func(f *iostest.Fake) { f.FailStart("simctl boot") }, "Tool.Boot.IOSBootFailed"},
		{"it does not finish", simUDID, func(f *iostest.Fake) { f.Fail("simctl bootstatus", "it hung", 1, "") }, "Tool.Boot.IOSBootWaitFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New(nil, iostest.Sim(simUDID, "iPhone 17"))
			tt.setup(f)
			errtest.Route(t, tool(t, f).Boot(ctx, tt.udid, nil), tt.route)
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		errtest.Route(t, tool(t, iostest.New(nil)).Boot(errtest.Cancelled(), simUDID, nil), "Tool.Boot.IOSBootCancelled")
	})
	t.Run("cancelled while it boots", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		tl := tool(t, iostest.New(nil, iostest.Sim(simUDID, "iPhone 17")))
		tl.Runner = cancelOn{Runner: tl.Runner, args: "bootstatus", cancel: cancel}
		errtest.Route(t, tl.Boot(ctx, simUDID, nil), "Tool.Boot.IOSBootWaitCancelled")
	})
}

func TestAnAppOnADevice(t *testing.T) {
	ctx := context.Background()
	f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
	tl := tool(t, f)
	app := iostest.App(t, t.TempDir(), "Notes", appID)
	if on, err := tl.AppInstalled(ctx, phone, appID, nil); err != nil || on {
		t.Fatalf("AppInstalled() before = %v, %v", on, err)
	}
	if err := tl.Install(ctx, phone, app, nil); err != nil {
		t.Fatal(err)
	}
	if on, err := tl.AppInstalled(ctx, phone, appID, nil); err != nil || !on {
		t.Fatalf("AppInstalled() after = %v, %v", on, err)
	}
	if err := tl.Launch(ctx, phone, appID, nil); err != nil {
		t.Fatal(err)
	}
	if err := tl.Uninstall(ctx, phone, appID, nil); err != nil {
		t.Fatal(err)
	}
	if apps := f.Apps(phoneUDID); len(apps) != 0 {
		t.Errorf("apps left %q", apps)
	}
	if got := f.Launched(); !slices.Equal(got, []string{phoneUDID + " " + appID}) {
		t.Errorf("launched %q", got)
	}
	var got []string
	for _, c := range f.Calls() {
		c, _, _ = strings.Cut(c, " --json-output ")
		got = append(got, c)
	}
	want := []string{
		"xcrun devicectl device info apps --device " + phoneUDID + " --bundle-id " + appID,
		"xcrun devicectl device install app --device " + phoneUDID + " " + app,
		"xcrun devicectl device info apps --device " + phoneUDID + " --bundle-id " + appID,
		"xcrun devicectl device process launch --device " + phoneUDID + " " + appID,
		"xcrun devicectl device uninstall app --device " + phoneUDID + " " + appID,
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls\n%q\nwant\n%q", got, want)
	}
	noAnswersLeft(t, tl)
}

func TestAppsAsXcodeAnswers(t *testing.T) {
	ctx := context.Background()
	f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
	tl := tool(t, f)
	f.Answer("devicectl device info apps", recorded(t, "devicectl-apps-one.json"))
	if on, err := tl.AppInstalled(ctx, phone, "io.example.hello", nil); err != nil || !on {
		t.Errorf("with the app: %v, %v", on, err)
	}
	// The answer names another app than the one asked for.
	if on, err := tl.AppInstalled(ctx, phone, appID, nil); err != nil || on {
		t.Errorf("with another app: %v, %v", on, err)
	}
	f.Answer("devicectl device info apps", recorded(t, "devicectl-apps-none.json"))
	if on, err := tl.AppInstalled(ctx, phone, "io.example.hello", nil); err != nil || on {
		t.Errorf("without the app: %v, %v", on, err)
	}
	f.Refuse("devicectl device process launch", recorded(t, "devicectl-launch-untrusted.json"))
	errtest.Route(t, tl.Launch(ctx, phone, "io.example.hello", nil), "Tool.Launch.IOSLaunchUntrusted")
}

func TestAnAppOnASimulator(t *testing.T) {
	ctx := context.Background()
	f := iostest.New(nil, iostest.Sim(simUDID, "iPhone 17"))
	tl := tool(t, f)
	app := iostest.App(t, t.TempDir(), "Notes", appID)
	if err := tl.Boot(ctx, simUDID, nil); err != nil {
		t.Fatal(err)
	}
	if on, err := tl.AppInstalled(ctx, sim, appID, nil); err != nil || on {
		t.Fatalf("AppInstalled() before = %v, %v", on, err)
	}
	if err := tl.Install(ctx, sim, app, nil); err != nil {
		t.Fatal(err)
	}
	if on, err := tl.AppInstalled(ctx, sim, appID, nil); err != nil || !on {
		t.Fatalf("AppInstalled() after = %v, %v", on, err)
	}
	if err := tl.Launch(ctx, sim, appID, nil); err != nil {
		t.Fatal(err)
	}
	if err := tl.Uninstall(ctx, sim, appID, nil); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"xcrun simctl boot " + simUDID,
		"xcrun simctl bootstatus " + simUDID + " -b",
		"xcrun simctl get_app_container " + simUDID + " " + appID,
		"xcrun simctl install " + simUDID + " " + app,
		"xcrun simctl get_app_container " + simUDID + " " + appID,
		"open -b com.apple.iphonesimulator --args -CurrentDeviceUDID " + simUDID,
		"xcrun simctl launch " + simUDID + " " + appID,
		"xcrun simctl uninstall " + simUDID + " " + appID,
	}
	if got := f.Calls(); !slices.Equal(got, want) {
		t.Errorf("calls\n%q\nwant\n%q", got, want)
	}
	if got := f.Launched(); !slices.Equal(got, []string{simUDID + " " + appID}) {
		t.Errorf("launched %q", got)
	}
}

func TestTheRefusalsOfADevice(t *testing.T) {
	ctx := context.Background()
	notThere := iostest.App(t, t.TempDir(), "Broken", appID)
	if err := os.Remove(filepath.Join(notThere, "Info.plist")); err != nil {
		t.Fatal(err)
	}
	f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
	f.Untrust("io.example.untrusted")
	f.SetApps(phoneUDID, "io.example.untrusted")
	tl := tool(t, f)
	meta := errtest.Route(t, tl.Install(ctx, phone, notThere, nil), "Tool.Install.IOSInstallRefused")
	if meta["words"] != "Failed to install the app on the device." {
		t.Errorf("words %q", meta["words"])
	}
	errtest.Route(t, tl.Launch(ctx, phone, "io.example.untrusted", nil), "Tool.Launch.IOSLaunchUntrusted")
	meta = errtest.Route(t, tl.Launch(ctx, phone, appID, nil), "Tool.Launch.IOSLaunchRefused")
	if meta["words"] != "The application failed to launch. The request to open the app failed." {
		t.Errorf("words %q", meta["words"])
	}
	// A device that is not there any more.
	gone := phone
	gone.UDID = padUDID
	_, err := tl.AppInstalled(ctx, gone, appID, nil)
	meta = errtest.Route(t, err, "Tool.AppInstalled.IOSInstalledFailed")
	if meta["words"] != "The device is not available." {
		t.Errorf("words %q", meta["words"])
	}
	errtest.Route(t, tl.Uninstall(ctx, gone, appID, nil), "Tool.Uninstall.IOSUninstallRefused")

	f.Answer("devicectl device info apps", "{nope")
	_, err = tl.AppInstalled(ctx, phone, appID, nil)
	errtest.Route(t, err, "Tool.AppInstalled->Tool.devicectl.IOSAnswerInvalid")
	f.Answer("devicectl device install", "{nope")
	errtest.Route(t, tl.Install(ctx, phone, notThere, nil), "Tool.Install->Tool.devicectl.IOSAnswerInvalid")
	f.Answer("devicectl device uninstall", "{nope")
	errtest.Route(t, tl.Uninstall(ctx, phone, appID, nil), "Tool.Uninstall->Tool.devicectl.IOSAnswerInvalid")
	f.Answer("devicectl device process", "{nope")
	errtest.Route(t, tl.Launch(ctx, phone, appID, nil), "Tool.Launch->Tool.devicectl.IOSAnswerInvalid")
	noAnswersLeft(t, tl)
}

func TestTheRefusalsOfASimulator(t *testing.T) {
	ctx := context.Background()
	booted := iostest.Sim(simUDID, "iPhone 17")
	booted.Booted = true
	app := iostest.App(t, t.TempDir(), "Notes", appID)
	tests := []struct {
		name  string
		setup func(f *iostest.Fake)
		fn    func(tl ios.Tool) error
		route string
	}{
		{"get_app_container fails", func(f *iostest.Fake) { f.Fail("simctl get_app_container", "it broke", 1, "") },
			func(tl ios.Tool) error { _, err := tl.AppInstalled(ctx, sim, appID, nil); return err }, "Tool.AppInstalled.IOSSimInstalledFailed"},
		{"get_app_container does not start", func(f *iostest.Fake) { f.FailStart("simctl get_app_container") },
			func(tl ios.Tool) error { _, err := tl.AppInstalled(ctx, sim, appID, nil); return err }, "Tool.AppInstalled.IOSSimInstalledFailed"},
		{"install fails", func(f *iostest.Fake) { f.Fail("simctl install", "it broke", 1, "") },
			func(tl ios.Tool) error { return tl.Install(ctx, sim, app, nil) }, "Tool.Install.IOSInstallRefused"},
		{"uninstall of an app that is not there", func(*iostest.Fake) {},
			func(tl ios.Tool) error { return tl.Uninstall(ctx, sim, appID, nil) }, "Tool.Uninstall.IOSUninstallRefused"},
		{"neither the Simulator app nor DeviceHub opens", func(f *iostest.Fake) { f.Fail("-b com.apple", "LSOpenURLsWithRole() failed", 1, "") },
			func(tl ios.Tool) error { return tl.Launch(ctx, sim, appID, nil) }, "Tool.Launch.IOSSimulatorOpenFailed"},
		{"launch of an app that is not there", func(*iostest.Fake) {},
			func(tl ios.Tool) error { return tl.Launch(ctx, sim, appID, nil) }, "Tool.Launch.IOSSimLaunchRefused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New(nil, booted)
			tt.setup(f)
			errtest.Route(t, tt.fn(tool(t, f)), tt.route)
		})
	}
	t.Run("Xcode 27, without the Simulator app, opens DeviceHub", func(t *testing.T) {
		f := iostest.New(nil, booted)
		f.WithoutSimulatorApp()
		f.SetApps(simUDID, appID)
		if err := tool(t, f).Launch(ctx, sim, appID, nil); err != nil {
			t.Fatal(err)
		}
		want := []string{"open -b com.apple.iphonesimulator --args -CurrentDeviceUDID " + simUDID, "open -b com.apple.dt.Devices", "xcrun simctl launch " + simUDID + " " + appID}
		if got := f.Calls(); !slices.Equal(got, want) {
			t.Errorf("calls\n%q\nwant\n%q", got, want)
		}
	})
	t.Run("a Simulator that is shut down", func(t *testing.T) {
		_, err := tool(t, iostest.New(nil, iostest.Sim(simUDID, "iPhone 17"))).AppInstalled(ctx, sim, appID, nil)
		errtest.Route(t, err, "Tool.AppInstalled.IOSSimInstalledFailed")
	})
	t.Run("cancelled while the app opens", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := iostest.New(nil, booted)
		f.SetApps(simUDID, appID)
		tl := tool(t, f)
		tl.Runner = cancelOn{Runner: f, args: "simctl launch", cancel: cancel}
		errtest.Route(t, tl.Launch(ctx, sim, appID, nil), "Tool.Launch.IOSSimLaunchCancelled")
	})
}

func TestCancelled(t *testing.T) {
	ctx := errtest.Cancelled()
	app := filepath.Join(t.TempDir(), "Notes.app")
	tests := []struct {
		name  string
		fn    func(tl ios.Tool) error
		route string
	}{
		{"installed on a Simulator", func(tl ios.Tool) error { _, err := tl.AppInstalled(ctx, sim, appID, nil); return err }, "Tool.AppInstalled.IOSInstalledCancelled"},
		{"installed on a device", func(tl ios.Tool) error { _, err := tl.AppInstalled(ctx, phone, appID, nil); return err }, "Tool.AppInstalled.IOSInstalledDeviceCancelled"},
		{"install on a Simulator", func(tl ios.Tool) error { return tl.Install(ctx, sim, app, nil) }, "Tool.Install.IOSInstallCancelled"},
		{"install on a device", func(tl ios.Tool) error { return tl.Install(ctx, phone, app, nil) }, "Tool.Install.IOSInstallCancelled"},
		{"uninstall on a Simulator", func(tl ios.Tool) error { return tl.Uninstall(ctx, sim, appID, nil) }, "Tool.Uninstall.IOSUninstallCancelled"},
		{"uninstall on a device", func(tl ios.Tool) error { return tl.Uninstall(ctx, phone, appID, nil) }, "Tool.Uninstall.IOSUninstallCancelled"},
		{"launch on a Simulator", func(tl ios.Tool) error { return tl.Launch(ctx, sim, appID, nil) }, "Tool.Launch.IOSSimulatorOpenCancelled"},
		{"launch on a device", func(tl ios.Tool) error { return tl.Launch(ctx, phone, appID, nil) }, "Tool.Launch.IOSLaunchCancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tl := tool(t, iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")}, iostest.Sim(simUDID, "iPhone 17")))
			errtest.Route(t, tt.fn(tl), tt.route)
			noAnswersLeft(t, tl)
		})
	}
}

func TestArgumentsSoftDoesNotGive(t *testing.T) {
	ctx := context.Background()
	f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
	tl := tool(t, f)
	app := iostest.App(t, t.TempDir(), "Notes", appID)
	dash := phone
	dash.UDID = "-rf"
	spaced := phone
	spaced.UDID = "0000 1"
	for _, id := range []string{"-h", "notes", "io.example.notes;reboot", "io.example.notes $(reboot)", "io..x", strings.Repeat("a.", 60) + "b"} {
		_, err := tl.AppInstalled(ctx, phone, id, nil)
		errtest.Route(t, err, "Tool.AppInstalled.IOSInstalledArgInvalid")
		errtest.Route(t, tl.Uninstall(ctx, phone, id, nil), "Tool.Uninstall.IOSUninstallArgInvalid")
		errtest.Route(t, tl.Launch(ctx, phone, id, nil), "Tool.Launch.IOSLaunchArgInvalid")
	}
	for _, d := range []ios.Device{dash, spaced} {
		_, err := tl.AppInstalled(ctx, d, appID, nil)
		errtest.Route(t, err, "Tool.AppInstalled.IOSInstalledArgInvalid")
		errtest.Route(t, tl.Install(ctx, d, app, nil), "Tool.Install.IOSInstallArgInvalid")
		errtest.Route(t, tl.Uninstall(ctx, d, appID, nil), "Tool.Uninstall.IOSUninstallArgInvalid")
		errtest.Route(t, tl.Launch(ctx, d, appID, nil), "Tool.Launch.IOSLaunchArgInvalid")
		errtest.Route(t, tl.Boot(ctx, d.UDID, nil), "Tool.Boot.IOSBootArgInvalid")
	}
	for _, a := range []string{"Notes.app", "-Notes.app", filepath.Join(t.TempDir(), "notes.ipa")} {
		errtest.Route(t, tl.Install(ctx, phone, a, nil), "Tool.Install.IOSInstallArgInvalid")
	}
	if calls := f.Calls(); len(calls) != 0 {
		t.Errorf("an argument Soft does not give reached Xcode: %q", calls)
	}
}

// cancelOn is a Runner that cancels a context before it runs a command whose arguments hold
// args.
type cancelOn struct {
	ios.Runner
	args   string
	cancel context.CancelFunc
}

func (c cancelOn) Run(ctx context.Context, cmd ios.Command, out ios.Output) ios.Result {
	if strings.Contains(strings.Join(cmd.Args, " "), c.args) {
		c.cancel()
	}
	return c.Runner.Run(ctx, cmd, out)
}
