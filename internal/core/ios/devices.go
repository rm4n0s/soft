package ios

import (
	"cmp"
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
)

// deviceEntry is a device of devicectl's list: the deprecated fields, which Xcode 27 still
// writes, and the properties that replace them.
type deviceEntry struct {
	Hardware struct {
		Reality       string `json:"reality"`
		Platform      string `json:"platform"`
		UDID          string `json:"udid"`
		MarketingName string `json:"marketingName"`
	} `json:"hardwareProperties"`
	DeviceProps struct {
		Name                string `json:"name"`
		OSVersionNumber     string `json:"osVersionNumber"`
		DeveloperModeStatus string `json:"developerModeStatus"`
	} `json:"deviceProperties"`
	Connection struct {
		PairingState  string `json:"pairingState"`
		TunnelState   string `json:"tunnelState"`
		TransportType string `json:"transportType"`
	} `json:"connectionProperties"`
	Properties *struct {
		Hardware struct {
			Reality       string `json:"reality"`
			Platform      string `json:"platform"`
			UDID          string `json:"udid"`
			MarketingName string `json:"marketingName"`
		} `json:"hardware"`
		Software struct {
			OSVersionNumber struct {
				StringValue string `json:"stringValue"`
			} `json:"osVersionNumber"`
		} `json:"software"`
		State struct {
			Name                string                     `json:"name"`
			DeveloperModeStatus map[string]json.RawMessage `json:"developerModeStatus"`
		} `json:"state"`
		Connection struct {
			PairingState  string `json:"pairingState"`
			State         string `json:"state"`
			TransportType string `json:"transportType"`
		} `json:"connection"`
	} `json:"properties"`
}

// device turns an entry into a Device; ok is false for one that is not a physical iPhone or iPad
// with a UDID Soft accepts.
func (e deviceEntry) device() (Device, bool) {
	reality, platform, udid, model := e.Hardware.Reality, e.Hardware.Platform, e.Hardware.UDID, e.Hardware.MarketingName
	name, version, devMode := e.DeviceProps.Name, e.DeviceProps.OSVersionNumber, e.DeviceProps.DeveloperModeStatus
	// A device is reached when devicectl names how (a cable, the network): its tunnel is opened by
	// devicectl itself when a command needs it, so a closed tunnel is no disconnected device.
	pairing := e.Connection.PairingState
	connected := e.Connection.TunnelState == "connected" || e.Connection.TransportType != ""
	if p := e.Properties; p != nil {
		reality, platform = cmp.Or(p.Hardware.Reality, reality), cmp.Or(p.Hardware.Platform, platform)
		udid, model = cmp.Or(p.Hardware.UDID, udid), cmp.Or(p.Hardware.MarketingName, model)
		name, version = cmp.Or(p.State.Name, name), cmp.Or(p.Software.OSVersionNumber.StringValue, version)
		pairing = cmp.Or(p.Connection.PairingState, pairing)
		if p.Connection.State != "" {
			connected = p.Connection.State == "connected" || p.Connection.TransportType != ""
		}
		for _, status := range []string{"enabled", "disabled"} {
			if _, ok := p.State.DeveloperModeStatus[status]; ok {
				devMode = status
			}
		}
	}
	if reality != "physical" || platform != "iOS" || !ValidUDID(udid) {
		return Device{}, false
	}
	d := Device{UDID: udid, Name: text(name), Model: text(model), OSVersion: text(version)}
	switch {
	case pairing != "paired":
		d.State = StateUnpaired
	case devMode == "disabled":
		d.State = StateDeveloperModeOff
	case !connected:
		d.State = StateDisconnected
	default:
		d.State = StateAvailable
	}
	return d, true
}

// simEntry is a Simulator of simctl's list.
type simEntry struct {
	UDID        string `json:"udid"`
	Name        string `json:"name"`
	State       string `json:"state"`
	IsAvailable bool   `json:"isAvailable"`
	DeviceType  string `json:"deviceTypeIdentifier"`
}

// iosRuntime matches simctl's name of an iOS runtime and takes its version.
var iosRuntime = regexp.MustCompile(`^com\.apple\.CoreSimulator\.SimRuntime\.iOS-([0-9]{1,3})-([0-9]{1,3})(?:-[A-Za-z0-9-]+)?$`)

// simDeviceType matches an iPhone's or iPad's device type and takes its name.
var simDeviceType = regexp.MustCompile(`^com\.apple\.CoreSimulator\.SimDeviceType\.((?:iPhone|iPad)[A-Za-z0-9-]*)$`)

// Devices lists the physical iPhones and iPads that devicectl knows, then the iPhone and iPad
// Simulators of the newest iOS runtime and those named in keep (docs/SPEC.md §23.2): devices by
// name, then UDID, and Simulators the same way.
func (t Tool) Devices(ctx context.Context, keep []string, out Output) ([]Device, error) {
	a, res, err := t.devicectl(ctx, out, "list", "devices")
	if err != nil {
		return nil, err
	}
	if res.StartErr != nil {
		return nil, errors.NewErr(TagDevicesStartFailed, res.StartErr).SetMetadata("path", Xcrun)
	}
	if ctx.Err() != nil {
		return nil, errors.NewErr(TagDevicesCancelled, ctx.Err())
	}
	if res.ExitErr != nil || a.Info.Outcome != "success" {
		return nil, errors.New(TagDevicesFailed, "devicectl could not list the devices", "words", refusal(a, res))
	}
	var list struct {
		Devices []deviceEntry `json:"devices"`
	}
	if err := json.Unmarshal(a.Result, &list); err != nil {
		return nil, errors.NewErr(TagDevicesInvalid, err)
	}
	var devices []Device
	for _, e := range list.Devices {
		if d, ok := e.device(); ok && len(devices) < MaxDevices {
			devices = append(devices, d)
		}
	}
	sortDevices(devices)
	sims, err := t.simulators(ctx, keep, out)
	if err != nil {
		return nil, err
	}
	return append(devices, sims...), nil
}

// simulators lists the Simulators of Devices.
func (t Tool) simulators(ctx context.Context, keep []string, out Output) ([]Device, error) {
	res := t.run(ctx, Xcrun, out, "simctl", "list", "devices", "available", "--json")
	if ctx.Err() != nil {
		return nil, errors.NewErr(TagSimulatorsCancelled, ctx.Err())
	}
	if res.StartErr != nil || res.ExitErr != nil {
		return nil, errors.New(TagSimulatorsFailed, "simctl could not list the Simulators", "words", refusal(answer{}, res))
	}
	var list struct {
		Devices map[string][]simEntry `json:"devices"`
	}
	if len(res.Stdout) >= MaxAnswerBytes || json.Unmarshal(res.Stdout, &list) != nil {
		return nil, errors.New(TagSimulatorsInvalid, "simctl's list of Simulators is not one Soft reads", "bytes", len(res.Stdout))
	}
	newest := [2]int{-1, -1}
	versions := map[string][2]int{}
	for runtime := range list.Devices {
		m := iosRuntime.FindStringSubmatch(runtime)
		if m == nil {
			continue
		}
		major, _ := strconv.Atoi(m[1])
		minor, _ := strconv.Atoi(m[2])
		v := [2]int{major, minor}
		versions[runtime] = v
		if cmp.Compare(v[0], newest[0]) > 0 || (v[0] == newest[0] && v[1] > newest[1]) {
			newest = v
		}
	}
	var sims []Device
	for runtime, v := range versions {
		for _, e := range list.Devices[runtime] {
			m := simDeviceType.FindStringSubmatch(e.DeviceType)
			if m == nil || !e.IsAvailable || !ValidUDID(e.UDID) || (v != newest && !slices.Contains(keep, e.UDID)) || len(sims) >= MaxDevices {
				continue
			}
			state := StateShutdown
			if e.State == "Booted" {
				state = StateBooted
			}
			sims = append(sims, Device{UDID: e.UDID, Name: text(e.Name), Model: text(strings.ReplaceAll(m[1], "-", " ")),
				OSVersion: strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]), State: state, Simulator: true})
		}
	}
	sortDevices(sims)
	return sims, nil
}

// sortDevices orders devices by name, then UDID.
func sortDevices(devices []Device) {
	slices.SortFunc(devices, func(a, b Device) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.UDID, b.UDID))
	})
}

// Boot boots a Simulator and waits until it has booted. One already booted is no error.
func (t Tool) Boot(ctx context.Context, udid string, out Output) error {
	if !ValidUDID(udid) {
		return errors.New(TagBootArgInvalid, "a Simulator to boot needs a UDID Soft gives", "udid", udid)
	}
	res := t.run(ctx, Xcrun, out, "simctl", "boot", udid)
	if ctx.Err() != nil {
		return errors.NewErr(TagBootCancelled, ctx.Err())
	}
	if res.StartErr != nil || (res.ExitErr != nil && !strings.Contains(res.Tail, "current state: Booted")) {
		return errors.New(TagBootFailed, "simctl could not boot the Simulator", "udid", udid, "words", refusal(answer{}, res))
	}
	if res := t.run(ctx, Xcrun, out, "simctl", "bootstatus", udid, "-b"); res.StartErr != nil || res.ExitErr != nil {
		if ctx.Err() != nil {
			return errors.NewErr(TagBootWaitCancelled, ctx.Err())
		}
		return errors.New(TagBootWaitFailed, "the Simulator did not finish booting", "udid", udid, "words", refusal(answer{}, res))
	}
	return nil
}

// AppInstalled says whether an app of the bundle identifier is on the device. A Simulator must
// be booted.
func (t Tool) AppInstalled(ctx context.Context, d Device, id string, out Output) (bool, error) {
	if !ValidUDID(d.UDID) || !ValidBundleID(id) {
		return false, errors.New(TagInstalledArgInvalid, "asking for an app needs a UDID and a bundle identifier Soft gives", "udid", d.UDID, "id", id)
	}
	if d.Simulator {
		// The answer is not shown: "No such file or directory" is the usual one, and only says no.
		res := t.run(ctx, Xcrun, nil, "simctl", "get_app_container", d.UDID, id)
		if ctx.Err() != nil {
			return false, errors.NewErr(TagInstalledCancelled, ctx.Err())
		}
		switch {
		case res.StartErr == nil && res.ExitErr == nil:
			return true, nil
		case res.ExitCode == 2 && strings.Contains(res.Tail, "NSPOSIXErrorDomain, code=2"):
			return false, nil
		}
		return false, errors.New(TagSimInstalledFailed, "simctl could not say whether the app is on the Simulator", "udid", d.UDID, "id", id, "words", refusal(answer{}, res))
	}
	a, res, err := t.devicectl(ctx, out, "device", "info", "apps", "--device", d.UDID, "--bundle-id", id)
	if err != nil {
		return false, err
	}
	if ctx.Err() != nil {
		return false, errors.NewErr(TagInstalledDeviceCancelled, ctx.Err())
	}
	var apps struct {
		Apps []struct {
			BundleIdentifier string `json:"bundleIdentifier"`
		} `json:"apps"`
	}
	if res.StartErr != nil || res.ExitErr != nil || json.Unmarshal(a.Result, &apps) != nil {
		return false, errors.New(TagInstalledFailed, "devicectl could not say whether the app is on the device", "udid", d.UDID, "id", id, "words", refusal(a, res))
	}
	for _, app := range apps.Apps {
		if app.BundleIdentifier == id {
			return true, nil
		}
	}
	return false, nil
}

// Install installs the app bundle on the device. A Simulator must be booted.
func (t Tool) Install(ctx context.Context, d Device, app string, out Output) error {
	if !ValidUDID(d.UDID) || !filepath.IsAbs(app) || filepath.Ext(app) != ".app" {
		return errors.New(TagInstallArgInvalid, "an install needs a UDID and the full path of an app bundle", "udid", d.UDID, "app", app)
	}
	var a answer
	var res Result
	if d.Simulator {
		res = t.run(ctx, Xcrun, out, "simctl", "install", d.UDID, app)
	} else {
		var err error
		if a, res, err = t.devicectl(ctx, out, "device", "install", "app", "--device", d.UDID, app); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return errors.NewErr(TagInstallCancelled, ctx.Err())
	}
	if res.StartErr != nil || res.ExitErr != nil {
		return errors.New(TagInstallRefused, "the device refused the app", "udid", d.UDID, "words", refusal(a, res))
	}
	return nil
}

// Uninstall removes the app of the bundle identifier from the device. A Simulator must be
// booted. The caller makes sure that the app is there: simctl waits forever for one that is not.
func (t Tool) Uninstall(ctx context.Context, d Device, id string, out Output) error {
	if !ValidUDID(d.UDID) || !ValidBundleID(id) {
		return errors.New(TagUninstallArgInvalid, "an uninstall needs a UDID and a bundle identifier Soft gives", "udid", d.UDID, "id", id)
	}
	var a answer
	var res Result
	if d.Simulator {
		res = t.run(ctx, Xcrun, out, "simctl", "uninstall", d.UDID, id)
	} else {
		var err error
		if a, res, err = t.devicectl(ctx, out, "device", "uninstall", "app", "--device", d.UDID, id); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return errors.NewErr(TagUninstallCancelled, ctx.Err())
	}
	if res.StartErr != nil || res.ExitErr != nil {
		return errors.New(TagUninstallRefused, "the device did not remove the app", "udid", d.UDID, "id", id, "words", refusal(a, res))
	}
	return nil
}

// Launch opens the app of the bundle identifier on the device; on a Simulator, which must be
// booted, the Simulator app is opened on it first, or DeviceHub when Xcode has no Simulator app.
func (t Tool) Launch(ctx context.Context, d Device, id string, out Output) error {
	if !ValidUDID(d.UDID) || !ValidBundleID(id) {
		return errors.New(TagLaunchArgInvalid, "opening an app needs a UDID and a bundle identifier Soft gives", "udid", d.UDID, "id", id)
	}
	if d.Simulator {
		res := t.run(ctx, Open, out, "-b", SimulatorAppID, "--args", "-CurrentDeviceUDID", d.UDID)
		if res.StartErr == nil && res.ExitErr != nil && ctx.Err() == nil {
			// Xcode 27 has no Simulator app; its DeviceHub shows the Simulators.
			res = t.run(ctx, Open, out, "-b", DeviceHubID)
		}
		if res.StartErr != nil || res.ExitErr != nil {
			if ctx.Err() != nil {
				return errors.NewErr(TagSimulatorOpenCancelled, ctx.Err())
			}
			return errors.New(TagSimulatorOpenFailed, "the Simulator app did not open", "udid", d.UDID, "words", refusal(answer{}, res))
		}
		res = t.run(ctx, Xcrun, out, "simctl", "launch", d.UDID, id)
		if ctx.Err() != nil {
			return errors.NewErr(TagSimLaunchCancelled, ctx.Err())
		}
		if res.StartErr != nil || res.ExitErr != nil {
			return errors.New(TagSimLaunchRefused, "the Simulator did not open the app", "udid", d.UDID, "id", id, "words", refusal(answer{}, res))
		}
		return nil
	}
	a, res, err := t.devicectl(ctx, out, "device", "process", "launch", "--device", d.UDID, id)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return errors.NewErr(TagLaunchCancelled, ctx.Err())
	}
	if res.StartErr != nil || res.ExitErr != nil {
		if a.Error != nil && a.Error.has("FBSOpenApplicationErrorDomain", 3) {
			return errors.New(TagLaunchUntrusted, "the device has not trusted the developer of the app yet", "udid", d.UDID, "id", id)
		}
		return errors.New(TagLaunchRefused, "the device did not open the app", "udid", d.UDID, "id", id, "words", refusal(a, res))
	}
	return nil
}
