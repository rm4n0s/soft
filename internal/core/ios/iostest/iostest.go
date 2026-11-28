// Package iostest fakes Xcode's programs for tests: devicectl with its iPhones and iPads, simctl
// with its Simulators, their apps, states and refusals, security with its certificates and
// profiles, and open. Nothing reaches a device, a Simulator, Xcode or the user's keychain. A fake
// app bundle is a folder whose Info.plist names its bundle identifier; a fake profile is the
// property list that security cms would decode, written as is.
package iostest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/ios"
)

// Device is a physical iPhone or iPad of the fake devicectl.
type Device struct {
	// UDID, Name, Model and OS are what devicectl says of it.
	UDID, Name, Model, OS string
	// Paired, DevMode and Connected are its pairing, its Developer Mode and its connection (by
	// cable).
	Paired, DevMode, Connected bool
	// TunnelClosed says that devicectl has no tunnel to it open yet, as before its first command.
	TunnelClosed bool
}

// IPhone is an iPhone 12 of iOS 18.7.3, paired, with Developer Mode on, connected.
func IPhone(udid, name string) Device {
	return Device{UDID: udid, Name: name, Model: "iPhone 12", OS: "18.7.3", Paired: true, DevMode: true, Connected: true}
}

// Simulator is a Simulator of the fake simctl.
type Simulator struct {
	// UDID and Name are its; Type is its device type (iPhone-17); Runtime its iOS version
	// (27-2).
	UDID, Name, Type, Runtime string
	// Booted says that it runs.
	Booted bool
}

// Sim is a shut-down iPhone 17 Simulator of iOS 27.2.
func Sim(udid, name string) Simulator {
	return Simulator{UDID: udid, Name: name, Type: "iPhone-17", Runtime: "27-2"}
}

// fail is a refusal of a command: what it prints on standard error, its exit status and, for
// devicectl, the error of its answer.
type fail struct {
	tail   string
	code   int
	error  string
	answer string
	start  bool
}

// Fake is a Runner that answers like xcode-select, xcrun (devicectl, simctl, --find), security
// and open.
type Fake struct {
	mu        sync.Mutex
	devices   []Device
	sims      []Simulator
	apps      map[string]map[string]bool
	certs     []byte
	untrusted map[string]bool
	fails     map[string]fail
	answers   map[string]string
	xcode     string
	// noSimulatorApp is an Xcode without the Simulator app (Xcode 27).
	noSimulatorApp bool
	calls          []string
	launched       []string
	// profileEnd is the end of the profiles xcodebuild makes.
	profileEnd time.Time
}

// New returns a fake with the devices and Simulators, and Xcode installed.
func New(devices []Device, sims ...Simulator) *Fake {
	return &Fake{devices: devices, sims: sims, apps: map[string]map[string]bool{}, untrusted: map[string]bool{},
		fails: map[string]fail{}, answers: map[string]string{}, xcode: "/Applications/Xcode.app/Contents/Developer"}
}

// SetXcode makes xcode-select -p print dir; empty makes it fail.
func (f *Fake) SetXcode(dir string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.xcode = dir
}

// WithoutSimulatorApp makes Xcode one without the Simulator app, as Xcode 27 is: open does not
// find it, and finds DeviceHub.
func (f *Fake) WithoutSimulatorApp() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noSimulatorApp = true
}

// SetDevices replaces the devices.
func (f *Fake) SetDevices(devices ...Device) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devices = devices
}

// SetApps puts apps on a device or Simulator, as another program installed them.
func (f *Fake) SetApps(udid string, ids ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		f.app(udid)[id] = true
	}
}

// Forget takes an app off a device or Simulator, as its owner removed it there.
func (f *Fake) Forget(udid, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.app(udid), id)
}

// Apps returns the bundle identifiers on a device or Simulator, sorted.
func (f *Fake) Apps(udid string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for id := range f.apps[udid] {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// app returns the apps of a device. f.mu is held.
func (f *Fake) app(udid string) map[string]bool {
	if f.apps[udid] == nil {
		f.apps[udid] = map[string]bool{}
	}
	return f.apps[udid]
}

// Booted says whether the Simulator runs.
func (f *Fake) Booted(udid string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.sims {
		if s.UDID == udid {
			return s.Booted
		}
	}
	return false
}

// Untrust makes the devices refuse to open the app of id, as iOS does for the apps of a team
// whose developer the user has not trusted.
func (f *Fake) Untrust(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.untrusted[id] = true
}

// Trust makes the devices open the app of id again, as after the user trusted its developer.
func (f *Fake) Trust(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.untrusted, id)
}

// Fail makes the command whose arguments start with prefix ("devicectl list", "simctl boot",
// "find-certificate", "-p" for xcode-select) fail with the exit status code, printing tail on
// standard error; for devicectl, nsError is the JSON of its answer's error (may be empty).
func (f *Fake) Fail(prefix, tail string, code int, nsError string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails[prefix] = fail{tail: tail, code: code, error: nsError}
}

// FailStart makes the command whose arguments start with prefix fail to start.
func (f *Fake) FailStart(prefix string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails[prefix] = fail{start: true}
}

// Refuse makes the devicectl command whose arguments start with prefix write answer, a whole
// JSON answer (one that devicectl wrote, for example), and exit with the status 1.
func (f *Fake) Refuse(prefix, answer string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails[prefix] = fail{tail: "ERROR: refused", code: 1, answer: answer}
}

// Answer makes the command whose arguments start with prefix answer text: on standard output,
// or in devicectl's JSON file.
func (f *Fake) Answer(prefix, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[prefix] = text
}

// SetCertificates sets what security find-certificate prints: PEM certificates.
func (f *Fake) SetCertificates(pemCerts ...[]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.certs = bytes.Join(pemCerts, nil)
}

// SetProfileEnd sets the end of the profiles that xcodebuild makes; they end on
// ProfileEnd otherwise.
func (f *Fake) SetProfileEnd(end time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.profileEnd = end
}

// ProfileEnd is the end of the profiles that xcodebuild makes unless SetProfileEnd says
// another: seven days after the tests' now, 2026-11-28 12:00 UTC.
var ProfileEnd = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// Calls returns the commands run, each as its arguments joined by spaces (the program's base
// name first).
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Launched returns the apps opened, each as "<udid> <id>".
func (f *Fake) Launched() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.launched)
}

// exitError is the error of a fake program that failed, as the operating system says it.
type exitError struct{}

func (exitError) Error() string { return "exit status 1" }

// errExit is the error of a fake program that failed.
var errExit error = exitError{}

// Run answers the command like the program would.
func (f *Fake) Run(ctx context.Context, c ios.Command, out ios.Output) ios.Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ios.Result{ExitErr: err, ExitCode: -1}
	}
	args := slices.Clone(c.Args)
	jsonFile := ""
	if i := slices.Index(args, "--json-output"); i >= 0 && i+1 < len(args) {
		jsonFile = args[i+1]
		args = slices.Delete(args, i, i+2)
	}
	line := strings.Join(args, " ")
	f.calls = append(f.calls, filepath.Base(c.Path)+" "+strings.Join(c.Args, " "))
	for prefix, fl := range f.fails {
		if strings.HasPrefix(line, prefix) {
			if fl.start {
				return ios.Result{StartErr: os.ErrNotExist}
			}
			if jsonFile != "" && fl.answer != "" {
				_ = os.WriteFile(jsonFile, []byte(fl.answer), 0o600)
			}
			if out != nil {
				for _, l := range strings.Split(fl.tail, "\n") {
					out(l)
				}
			}
			if jsonFile != "" && fl.error != "" {
				writeAnswer(jsonFile, "failed", "", fl.error)
			}
			return ios.Result{Tail: fl.tail, ExitErr: errExit, ExitCode: fl.code}
		}
	}
	for prefix, text := range f.answers {
		if strings.HasPrefix(line, prefix) {
			if jsonFile != "" {
				_ = os.WriteFile(jsonFile, []byte(text), 0o600)
				return ios.Result{}
			}
			return ios.Result{Stdout: []byte(text)}
		}
	}
	switch c.Path {
	case ios.XcodeSelect:
		if f.xcode == "" {
			return ios.Result{Tail: "xcode-select: error: unable to get active developer directory", ExitErr: errExit, ExitCode: 2}
		}
		return ios.Result{Stdout: []byte(f.xcode + "\n")}
	case ios.Security:
		return f.security(args)
	case ios.Open:
		if f.noSimulatorApp && slices.Contains(args, ios.SimulatorAppID) {
			return ios.Result{Tail: "LSCopyApplicationURLsForBundleIdentifier() failed while trying to determine the application with bundle identifier " +
				ios.SimulatorAppID + ".", ExitErr: errExit, ExitCode: 1}
		}
		return ios.Result{}
	case ios.Xcrun:
		if len(args) == 2 && args[0] == "--find" {
			return ios.Result{Stdout: []byte(f.xcode + "/usr/bin/" + args[1] + "\n")}
		}
		if len(args) > 0 && args[0] == "devicectl" {
			return f.devicectl(args[1:], jsonFile)
		}
		if len(args) > 0 && args[0] == "simctl" {
			return f.simctl(args[1:])
		}
		if len(args) > 0 && args[0] == "xcodebuild" {
			return f.xcodebuild(c.Dir, args[1:])
		}
	}
	return ios.Result{Tail: "fake: unknown command " + line, ExitErr: errExit, ExitCode: 64}
}

// xcodebuild builds the stub project of dir for a device: it checks that the project is there,
// that the destination is a device it knows, connected and in Developer Mode, and writes a
// development profile of the team for the identifier and the device where Xcode embeds it.
func (f *Fake) xcodebuild(dir string, args []string) ios.Result {
	value := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	setting := func(name string) string {
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, name+"="); ok {
				return v
			}
		}
		return ""
	}
	if _, err := os.Stat(filepath.Join(dir, "Stub.xcodeproj", "project.pbxproj")); err != nil {
		return ios.Result{Tail: "xcodebuild: error: 'Stub.xcodeproj' does not exist.", ExitErr: errExit, ExitCode: 66}
	}
	udid := strings.TrimPrefix(value("-destination"), "id=")
	d, ok := f.device(udid)
	if !ok || !d.Connected || !d.Paired || !d.DevMode {
		return ios.Result{Tail: "xcodebuild: error: Unable to find a destination matching the provided destination specifier:\n\t\t{ id:" + udid + " }",
			ExitErr: errExit, ExitCode: 70}
	}
	team, id, derived := setting("DEVELOPMENT_TEAM"), setting("PRODUCT_BUNDLE_IDENTIFIER"), value("-derivedDataPath")
	app := filepath.Join(derived, "Build", "Products", "Release-iphoneos", "Stub.app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		return ios.Result{Tail: "error: " + err.Error(), ExitErr: errExit, ExitCode: 65}
	}
	end := f.profileEnd
	if end.IsZero() {
		end = ProfileEnd
	}
	if err := os.WriteFile(filepath.Join(app, "embedded.mobileprovision"), []byte(profileText(team, team+"."+id, end, udid)), 0o644); err != nil {
		return ios.Result{Tail: "error: " + err.Error(), ExitErr: errExit, ExitCode: 65}
	}
	return ios.Result{Stdout: []byte("** BUILD SUCCEEDED **\n")}
}

// security answers find-certificate and cms -D.
func (f *Fake) security(args []string) ios.Result {
	switch {
	case len(args) > 0 && args[0] == "find-certificate":
		return ios.Result{Stdout: slices.Clone(f.certs)}
	case len(args) == 4 && args[0] == "cms" && args[1] == "-D" && args[2] == "-i":
		data, err := os.ReadFile(args[3])
		if err != nil {
			return ios.Result{Tail: "security: failed to open " + args[3], ExitErr: errExit, ExitCode: 1}
		}
		return ios.Result{Stdout: data}
	}
	return ios.Result{Tail: "security: unknown command", ExitErr: errExit, ExitCode: 2}
}

// devicectl answers list devices, device info apps, device install app, device uninstall app
// and device process launch, writing its JSON answer to file.
func (f *Fake) devicectl(args []string, file string) ios.Result {
	if file == "" {
		return ios.Result{Tail: "fake devicectl: no --json-output", ExitErr: errExit, ExitCode: 64}
	}
	if len(args) == 2 && args[0] == "list" && args[1] == "devices" {
		var entries []string
		for _, d := range f.devices {
			entries = append(entries, deviceJSON(d))
		}
		writeAnswer(file, "success", `{"devices":[`+strings.Join(entries, ",")+`]}`, "")
		return ios.Result{}
	}
	device := ""
	if i := slices.Index(args, "--device"); i >= 0 && i+1 < len(args) {
		device = args[i+1]
	}
	d, ok := f.device(device)
	if !ok || !d.Paired || !d.DevMode || !d.Connected {
		writeAnswer(file, "failed", "", `{"code":4000,"domain":"com.apple.dt.CoreDeviceError","userInfo":{"NSLocalizedDescription":{"string":"The device is not available."}}}`)
		return ios.Result{Tail: "ERROR: The device is not available.", ExitErr: errExit, ExitCode: 1}
	}
	last := args[len(args)-1]
	switch {
	case len(args) > 2 && args[0] == "device" && args[1] == "info" && args[2] == "apps":
		id := ""
		if i := slices.Index(args, "--bundle-id"); i >= 0 && i+1 < len(args) {
			id = args[i+1]
		}
		apps := "[]"
		if f.apps[device][id] {
			b, _ := json.Marshal(id)
			apps = `[{"bundleIdentifier":` + string(b) + `,"builtByDeveloper":true,"removable":true}]`
		}
		writeAnswer(file, "success", `{"apps":`+apps+`,"matchingBundleIdentifier":"`+id+`"}`, "")
		return ios.Result{}
	case len(args) > 2 && args[0] == "device" && args[1] == "install" && args[2] == "app":
		id, err := bundleID(last)
		if err != nil {
			writeAnswer(file, "failed", "", `{"code":3002,"domain":"com.apple.dt.CoreDeviceError","userInfo":{"NSLocalizedDescription":{"string":"Failed to install the app on the device."}}}`)
			return ios.Result{Tail: "ERROR: Failed to install the app on the device.", ExitErr: errExit, ExitCode: 1}
		}
		f.app(device)[id] = true
		writeAnswer(file, "success", `{"installedApplications":[{"bundleID":"`+id+`"}]}`, "")
		return ios.Result{}
	case len(args) > 2 && args[0] == "device" && args[1] == "uninstall" && args[2] == "app":
		delete(f.apps[device], last)
		writeAnswer(file, "success", `{}`, "")
		return ios.Result{}
	case len(args) > 2 && args[0] == "device" && args[1] == "process" && args[2] == "launch":
		if f.untrusted[last] {
			writeAnswer(file, "failed", "", untrustedError(last))
			return ios.Result{Tail: "ERROR: The application failed to launch.", ExitErr: errExit, ExitCode: 1}
		}
		if !f.apps[device][last] {
			writeAnswer(file, "failed", "", `{"code":10002,"domain":"com.apple.dt.CoreDeviceError","userInfo":{"NSLocalizedDescription":{"string":"The application failed to launch."},"NSUnderlyingError":{"error":{"code":4,"domain":"FBSOpenApplicationServiceErrorDomain","userInfo":{"NSLocalizedDescription":{"string":"The request to open the app failed."}}}}}}`)
			return ios.Result{Tail: "ERROR: The application failed to launch.", ExitErr: errExit, ExitCode: 1}
		}
		f.launched = append(f.launched, device+" "+last)
		writeAnswer(file, "success", `{"process":{"processIdentifier":4242}}`, "")
		return ios.Result{}
	}
	return ios.Result{Tail: "fake devicectl: unknown command", ExitErr: errExit, ExitCode: 64}
}

// untrustedError is devicectl's error of a launch that iOS refused because the developer is not
// trusted yet, as an iPhone of iOS 18 answered it.
func untrustedError(id string) string {
	return `{"code":10002,"domain":"com.apple.dt.CoreDeviceError","userInfo":{"BundleIdentifier":{"string":"` + id + `"},` +
		`"NSLocalizedDescription":{"string":"The application failed to launch."},"NSUnderlyingError":{"error":{"code":1,` +
		`"domain":"FBSOpenApplicationServiceErrorDomain","userInfo":{"BSErrorCodeDescription":{"string":"RequestDenied"},` +
		`"NSLocalizedDescription":{"string":"The request to open \"` + id + `\" failed."},"NSUnderlyingError":{"error":{"code":3,` +
		`"domain":"FBSOpenApplicationErrorDomain","userInfo":{"BSErrorCodeDescription":{"string":"Security"},` +
		`"NSLocalizedFailureReason":{"string":"Unable to launch ` + id + ` because it has an invalid code signature, inadequate entitlements or its profile has not been explicitly trusted by the user."}}}}}}}}}`
}

// device returns the device of the UDID.
func (f *Fake) device(udid string) (Device, bool) {
	for _, d := range f.devices {
		if d.UDID == udid {
			return d, true
		}
	}
	return Device{}, false
}

// simctl answers list devices available --json, boot, bootstatus, get_app_container, install,
// uninstall and launch.
func (f *Fake) simctl(args []string) ios.Result {
	if len(args) == 4 && args[0] == "list" && args[1] == "devices" && args[2] == "available" && args[3] == "--json" {
		runtimes := map[string][]map[string]any{}
		for _, s := range f.sims {
			state := "Shutdown"
			if s.Booted {
				state = "Booted"
			}
			key := "com.apple.CoreSimulator.SimRuntime.iOS-" + s.Runtime
			runtimes[key] = append(runtimes[key], map[string]any{"udid": s.UDID, "name": s.Name, "state": state, "isAvailable": true,
				"deviceTypeIdentifier": "com.apple.CoreSimulator.SimDeviceType." + s.Type})
		}
		b, _ := json.Marshal(map[string]any{"devices": runtimes})
		return ios.Result{Stdout: b}
	}
	if len(args) < 2 {
		return ios.Result{Tail: "fake simctl: unknown command", ExitErr: errExit, ExitCode: 64}
	}
	i := slices.IndexFunc(f.sims, func(s Simulator) bool { return s.UDID == args[1] })
	if i < 0 {
		return ios.Result{Tail: "Invalid device or device pair: " + args[1], ExitErr: errExit, ExitCode: 148}
	}
	sim := &f.sims[i]
	if args[0] == "boot" {
		if sim.Booted {
			return ios.Result{Tail: "An error was encountered processing the command (domain=com.apple.CoreSimulator.SimError, code=405):\nUnable to boot device in current state: Booted", ExitErr: errExit, ExitCode: 149}
		}
		sim.Booted = true
		return ios.Result{}
	}
	if !sim.Booted {
		return ios.Result{Tail: "An error was encountered processing the command (domain=com.apple.CoreSimulator.SimError, code=405):\nUnable to lookup in current state: Shutdown", ExitErr: errExit, ExitCode: 149}
	}
	switch {
	case args[0] == "bootstatus":
		return ios.Result{}
	case args[0] == "get_app_container" && len(args) == 3:
		if !f.apps[sim.UDID][args[2]] {
			return ios.Result{Tail: "An error was encountered processing the command (domain=NSPOSIXErrorDomain, code=2):\nThe operation couldn’t be completed. No such file or directory\nNo such file or directory", ExitErr: errExit, ExitCode: 2}
		}
		return ios.Result{Stdout: []byte("/fake/containers/" + args[2] + ".app\n")}
	case args[0] == "install" && len(args) == 3:
		id, err := bundleID(args[2])
		if err != nil {
			return ios.Result{Tail: "An error was encountered processing the command (domain=IXUserPresentableErrorDomain, code=4):\nThis app could not be installed at this time.", ExitErr: errExit, ExitCode: 4}
		}
		f.app(sim.UDID)[id] = true
		return ios.Result{}
	case args[0] == "uninstall" && len(args) == 3:
		if !f.apps[sim.UDID][args[2]] {
			// The real simctl waits forever here; the fake says so at once.
			return ios.Result{Tail: "fake simctl: uninstall of an app that is not there would never end", ExitErr: errExit, ExitCode: 124}
		}
		delete(f.apps[sim.UDID], args[2])
		return ios.Result{}
	case args[0] == "launch" && len(args) == 3:
		if !f.apps[sim.UDID][args[2]] {
			return ios.Result{Tail: "An error was encountered processing the command (domain=FBSOpenApplicationServiceErrorDomain, code=4):\nSimulator device failed to launch " + args[2] + ".", ExitErr: errExit, ExitCode: 4}
		}
		f.launched = append(f.launched, sim.UDID+" "+args[2])
		return ios.Result{Stdout: []byte(args[2] + ": 4242\n")}
	}
	return ios.Result{Tail: "fake simctl: unknown command", ExitErr: errExit, ExitCode: 64}
}

// deviceJSON is a device as devicectl of Xcode 27 lists it: the deprecated fields and the
// properties.
func deviceJSON(d Device) string {
	pairing, devMode, tunnel, state, transport := "unpaired", "disabled", "disconnected", "unavailable", ""
	if d.Paired {
		pairing = "paired"
	}
	if d.DevMode {
		devMode = "enabled"
	}
	if d.Connected {
		transport = `,"transportType":"wired"`
		if !d.TunnelClosed {
			tunnel, state = "connected", "connected"
		} else {
			tunnel, state = "disconnected", "disconnected"
		}
	}
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	return `{"identifier":"` + strings.ToUpper(d.UDID) + `-ID",` +
		`"hardwareProperties":{"reality":"physical","platform":"iOS","deviceType":"iPhone","udid":` + q(d.UDID) + `,"marketingName":` + q(d.Model) + `},` +
		`"deviceProperties":{"name":` + q(d.Name) + `,"osVersionNumber":` + q(d.OS) + `,"developerModeStatus":"` + devMode + `","bootState":"booted"},` +
		`"connectionProperties":{"pairingState":"` + pairing + `","tunnelState":"` + tunnel + `"` + transport + `},` +
		`"properties":{"hardware":{"reality":"physical","platform":"iOS","udid":` + q(d.UDID) + `,"marketingName":` + q(d.Model) + `},` +
		`"software":{"osVersionNumber":{"stringValue":` + q(d.OS) + `}},` +
		`"state":{"name":` + q(d.Name) + `,"developerModeStatus":{"` + devMode + `":{}},"bootState":"booted"},` +
		`"connection":{"pairingState":"` + pairing + `","state":"` + state + `"` + transport + `}},"visibilityClass":"default"}`
}

// writeAnswer writes devicectl's JSON answer: its outcome, result and error.
func writeAnswer(file, outcome, result, nsError string) {
	text := `{"info":{"outcome":"` + outcome + `","jsonVersion":5}`
	if result != "" {
		text += `,"result":` + result
	}
	if nsError != "" {
		text += `,"error":` + nsError
	}
	_ = os.WriteFile(file, []byte(text+"}"), 0o600)
}

// bundleIDLine finds the bundle identifier in a fake app's Info.plist.
var bundleIDLine = regexp.MustCompile(`<key>CFBundleIdentifier</key>\s*<string>([^<]+)</string>`)

// bundleID returns the bundle identifier of a fake app bundle.
func bundleID(app string) (string, error) {
	data, err := os.ReadFile(filepath.Join(app, "Info.plist"))
	if err != nil {
		return "", err
	}
	m := bundleIDLine.FindSubmatch(data)
	if m == nil {
		return "", os.ErrInvalid
	}
	return string(m[1]), nil
}

// App writes a fake app bundle of the bundle identifier into dir and returns its path.
func App(t testing.TB, dir, name, id string) string {
	t.Helper()
	app := filepath.Join(dir, name+".app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + id + `</string><key>CFBundleExecutable</key><string>` + name + `</string></dict></plist>
`
	if err := os.WriteFile(filepath.Join(app, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

// Certificate returns a PEM certificate like an Apple Development one of the team, valid from
// notBefore to notAfter, signed by itself.
func Certificate(t testing.TB, team string, notBefore, notAfter time.Time) []byte {
	t.Helper()
	return CertificateNamed(t, "Apple Development: Alex Example ("+team[:9]+"X)", team, notBefore, notAfter)
}

// CertificateNamed returns a PEM certificate of the common name and the team (its
// organizational unit), valid from notBefore to notAfter, signed by itself.
func CertificateNamed(t testing.TB, commonName, team string, notBefore, notAfter time.Time) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), NotBefore: notBefore, NotAfter: notAfter,
		Subject: pkix.Name{CommonName: commonName, OrganizationalUnit: []string{team},
			Organization: []string{"Alex Example"}, Country: []string{"US"}}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// Profile writes into dir a fake provisioning profile, the property list that security cms
// decodes, for the team and application identifier, ending at expires, naming the devices, and
// returns its path.
func Profile(t testing.TB, dir, team, appID string, expires time.Time, devices ...string) string {
	t.Helper()
	path := filepath.Join(dir, "profile.mobileprovision")
	if err := os.WriteFile(path, []byte(profileText(team, appID, expires, devices...)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// profileText is the text of a provisioning profile, as security cms -D prints it.
func profileText(team, appID string, expires time.Time, devices ...string) string {
	var list strings.Builder
	for _, d := range devices {
		list.WriteString("<string>" + d + "</string>")
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AppIDName</key><string>XC ` + appID + `</string>
	<key>CreationDate</key><date>` + expires.Add(-7*24*time.Hour).UTC().Format(time.RFC3339) + `</date>
	<key>DeveloperCertificates</key><array><data>AAEC
	AwQ=</data></array>
	<key>Entitlements</key><dict>
		<key>application-identifier</key><string>` + appID + `</string>
		<key>com.apple.developer.team-identifier</key><string>` + team + `</string>
		<key>get-task-allow</key><true/>
		<key>keychain-access-groups</key><array><string>` + team + `.*</string></array>
	</dict>
	<key>ExpirationDate</key><date>` + expires.UTC().Format(time.RFC3339) + `</date>
	<key>Name</key><string>iOS Team Provisioning Profile: ` + appID + `</string>
	<key>ProvisionedDevices</key><array>` + list.String() + `</array>
	<key>TeamIdentifier</key><array><string>` + team + `</string></array>
	<key>TeamName</key><string>Alex Example</string>
	<key>TimeToLive</key><integer>7</integer>
	<key>UUID</key><string>64ac483a-0000-4000-8000-000000000000</string>
	<key>Version</key><integer>1</integer>
</dict>
</plist>
`
	return plist
}
