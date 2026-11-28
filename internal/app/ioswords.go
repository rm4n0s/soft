package app

import (
	"strconv"
	"time"

	"github.com/rm4n0s/soft/internal/core/ios"
)

// onIOSDevice says on which device: " on Alex’s iPhone", " on the Simulator iPhone 17", or
// nothing for a device without a name.
func onIOSDevice(name string, simulator bool) string {
	switch {
	case name == "":
		return ""
	case simulator:
		return " on the Simulator " + safeValue(name)
	}
	return " on " + safeValue(name)
}

// IOSInstallWords says what an install did on a device: "installed notes v1.4.2 on Alex’s
// iPhone", "updated notes v1.4.1 -> v1.4.2 on Alex’s iPhone", "notes was not installed".
func IOSInstallWords(r IOSResult) string {
	on := onIOSDevice(r.Device, r.Simulator)
	switch {
	case !r.Updated:
		return safeValue(r.Name) + " was not installed" + on
	case r.Before == "":
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + on
	case r.Before == r.After:
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + " again" + on
	}
	return "updated " + safeValue(r.Name) + " " + safeValue(r.Before) + " -> " + safeValue(r.After) + on
}

// IOSUpdateWords says what an update did to one app of a device, as UpdateWords does, with the
// renewals: "renewed notes v1.4.2 on Alex’s iPhone".
func IOSUpdateWords(r IOSResult) string {
	on := onIOSDevice(r.Device, r.Simulator)
	switch {
	case r.Updated && (r.State == Expiring || r.State == Expired):
		return "renewed " + safeValue(r.Name) + " " + safeValue(r.After) + on
	case r.Updated && r.State == Missing:
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + " again" + on
	case r.Updated:
		return "updated " + safeValue(r.Name) + " " + safeValue(r.Before) + " -> " + safeValue(r.After) + on
	case r.Err != nil || r.State == CheckFailed:
		return safeValue(r.Name) + " was not updated"
	}
	return safeValue(r.Name) + " " + safeValue(r.After) + " is " + StateWords(r.State)
}

// IOSExpiryWords says when an app's profile ends, seen at now: "expires in 5 days", "expires in
// less than a day", "expired", or nothing for an app of a Simulator.
func IOSExpiryWords(expires, now time.Time) string {
	switch {
	case expires.IsZero():
		return ""
	case !now.Before(expires):
		return "expired"
	}
	days := int(expires.Sub(now) / (24 * time.Hour))
	switch days {
	case 0:
		return "expires in less than a day"
	case 1:
		return "expires in 1 day"
	}
	return "expires in " + strconv.Itoa(days) + " days"
}

// IOSAppState is the state the UIs show for an app of a device's list without asking the Go
// command: from the device, what the last check recorded and the end of its profile at now.
func IOSAppState(a IOSApp, now time.Time) State {
	switch {
	case a.Missing:
		return Missing
	case a.AvailableVersion != "" && a.AvailableVersion != a.Version:
		return Outdated
	}
	return profileState(a.IOSApp, now)
}

// IOSAppStateWords says the state of an app of a device's list: "update available (v1.5.0)",
// "missing", "about to expire", "expired", or nothing.
func IOSAppStateWords(a IOSApp, now time.Time) string {
	switch s := IOSAppState(a, now); s {
	case Outdated:
		return "update available (" + safeValue(a.AvailableVersion) + ")"
	case "":
		return ""
	default:
		return StateWords(s)
	}
}

// IOSDeviceStateWords says the state of a device or Simulator: "ready", "not trusted yet: unlock
// it and tap Trust", "Developer Mode is off", "disconnected", "booted", "shut down".
func IOSDeviceStateWords(d ios.Device) string {
	switch d.State {
	case ios.StateAvailable:
		return "ready"
	case ios.StateUnpaired:
		return "not trusted yet: unlock it and tap Trust"
	case ios.StateDeveloperModeOff:
		return "Developer Mode is off: Settings, Privacy & Security, Developer Mode"
	case ios.StateBooted:
		return "booted"
	case ios.StateShutdown:
		return "shut down"
	}
	return "disconnected"
}

// IOSKindWords says what a device is: "device" or "simulator".
func IOSKindWords(d ios.Device) string {
	if d.Simulator {
		return "simulator"
	}
	return "device"
}

// IOSDeviceWords names a device in one line: "Alex’s iPhone (iPhone 12), iOS 18.7", "Simulator
// iPhone 17, iOS 27.2".
func IOSDeviceWords(d ios.Device) string {
	name := safeValue(d.Name)
	switch {
	case d.Simulator:
		name = "Simulator " + name
	case d.Model != "" && d.Model != d.Name:
		name += " (" + safeValue(d.Model) + ")"
	}
	if d.OSVersion != "" {
		name += ", iOS " + safeValue(d.OSVersion)
	}
	return name
}

// IOSQuestionWords is the question before a build for an iOS device or Simulator
// (docs/SPEC.md §23.4 step 4).
func IOSQuestionWords(q IOSQuestion) string {
	s := "Soft will build " + safeValue(q.App) + " " + safeValue(q.Version) + " for iOS with " + safeValue(q.Tool) + " " + safeValue(q.ToolVersion) +
		" (run with go run, from " + safeValue(q.ToolModule) + " at that version), "
	if q.Simulator {
		s += "and install it on the Simulator " + safeValue(q.Device)
		if q.OSVersion != "" {
			s += " (iOS " + safeValue(q.OSVersion) + ")"
		}
		s += "."
	} else {
		s += "sign it with your Apple development team " + safeValue(q.Team) + " through Xcode, and install it on " + safeValue(q.Device)
		inner := safeValue(q.UDID)
		if q.Model != "" && q.Model != q.Device {
			inner = safeValue(q.Model) + ", " + inner
		}
		s += " (" + inner + "). An app of a free team stops opening after 7 days; `soft ios update` renews it."
	}
	if q.Renewal {
		s += " This builds the version installed again, for a new profile."
	}
	return s
}

// IOSTeamWords says the team Soft signs with and where it comes from: "ABCDE12345 (the setting
// ios.team)", "ABCDE12345 (the Apple Development certificate in the keychain)".
func IOSTeamWords(t IOSTeamInfo) string {
	if t.FromSetting {
		return safeValue(t.Team) + " (the setting ios.team)"
	}
	return safeValue(t.Team) + " (the Apple Development certificate in the keychain)"
}

// NoIOSDevicesWords is what the programs say when no iOS device or Simulator is found.
const NoIOSDevicesWords = "No iPhone or iPad is connected and Xcode has no Simulator. Connect a device with its cable, or add a Simulator in Xcode, Settings, Components."

// NoIOSAppsWords is what the programs say of an empty list of a device or Simulator.
const NoIOSAppsWords = "Soft installed no app on this device."

// IOSDeviceAdviceWords says what to do with a device that apps cannot be installed on now, or
// nothing for a device that is ready and for a Simulator.
func IOSDeviceAdviceWords(d ios.Device) string {
	name := safeValue(d.Name)
	if name == "" {
		name = "The device"
	}
	switch {
	case d.Usable():
		return ""
	case d.State == ios.StateUnpaired:
		return name + " does not trust this Mac yet. Unlock it and tap Trust when it asks."
	case d.State == ios.StateDeveloperModeOff && d.Name == "":
		return "Developer Mode is off on the device. Turn it on in Settings, Privacy & Security, Developer Mode, and let the device restart."
	case d.State == ios.StateDeveloperModeOff:
		return "Developer Mode is off on " + name + ". Turn it on in Settings, Privacy & Security, Developer Mode, and let the device restart."
	}
	return name + " is not connected. Connect it with its cable and unlock it."
}
