package apptest

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The UDIDs of IOSDevices, all made up.
const (
	IPhoneUDID    = "00008101-000A1B2C3D4E001E"
	IPadUDID      = "00008103-000F0E0D0C0B001E"
	SimulatorUDID = "79F7118A-DDFC-4488-92A0-85E67937C472"
	ShutdownUDID  = "0B4C5E3A-1F2D-4C6B-9A8E-7D6C5B4A3F2E"
)

// FakeTeam is the made-up developer team of the fake.
const FakeTeam = "ABCDE12345"

// IOSDevices returns fixed devices: an iPhone ready, an iPad with Developer Mode off, a booted
// Simulator and a shut-down one.
func IOSDevices() []ios.Device {
	return []ios.Device{
		{UDID: IPhoneUDID, Name: "Alex’s iPhone", Model: "iPhone 12", OSVersion: "18.7.3", State: ios.StateAvailable},
		{UDID: IPadUDID, Name: "Alex’s iPad", Model: "iPad Air", OSVersion: "18.7", State: ios.StateDeveloperModeOff},
		{UDID: SimulatorUDID, Name: "iPhone 17", Model: "iPhone 17", OSVersion: "27.2", State: ios.StateBooted, Simulator: true},
		{UDID: ShutdownUDID, Name: "iPad Pro 13-inch", Model: "iPad Pro 13-inch", OSVersion: "27.2", State: ios.StateShutdown, Simulator: true},
	}
}

// IOSDeviceApps returns a fixed list of the apps Soft installed on the device udid, sorted by
// name: one whose profile has ended, one whose profile ends within a day, one up to date and one
// with an update available. The apps of a Simulator have no profile.
func IOSDeviceApps(udid, name string, simulator bool) []app.IOSApp {
	day := 24 * time.Hour
	mk := func(prog, label, version, available string, expires time.Duration) app.IOSApp {
		a := store.IOSApp{
			Device: udid, Simulator: simulator, AppID: "io.example." + label, Name: prog, Label: label, Model: name,
			Package: "example.com/" + prog + "/cmd/" + prog, Module: "example.com/" + prog, Version: version, Query: "latest",
			Toolchain: "go1.27.4", Tool: "glutter-ios v1.17.16", InstalledAt: Now.Add(-30 * day), UpdatedAt: Now.Add(-3 * day),
			AvailableVersion: available, CheckedAt: Now.Add(-day),
		}
		if !simulator {
			a.Team, a.ExpiresAt = FakeTeam, Now.Add(expires)
		}
		return app.IOSApp{IOSApp: a}
	}
	return []app.IOSApp{
		mk("clock", "Clock", "v0.9.0", "", -day),
		mk("editor", "Editor", "v2.3.0", "", 20*time.Hour),
		mk("notes", "Notes", "v1.3.0", "", 5*day+time.Hour),
		mk("viewer", "Viewer", "v1.0.0", "v1.1.0", 6*day+time.Hour),
	}
}

// SetIOSDevices changes the iOS devices and Simulators the fake sees.
func (f *Fake) SetIOSDevices(devices []ios.Device) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.iosDevices = slices.Clone(devices)
}

// SetIOSApps changes the list of the device udid.
func (f *Fake) SetIOSApps(udid string, apps []app.IOSApp) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.iosApps == nil {
		f.iosApps = map[string][]app.IOSApp{}
	}
	f.iosApps[udid] = slices.Clone(apps)
}

// SetIOSTeam changes what IOSTeam answers.
func (f *Fake) SetIOSTeam(team app.IOSTeamInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.iosTeam = team
}

// IOSDevices returns the devices SetIOSDevices gave.
func (f *Fake) IOSDevices(ctx context.Context) ([]ios.Device, error) {
	f.record("IOSDevices", nil)
	if f.OnIOSDevices != nil {
		return f.OnIOSDevices(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.iosDevices), nil
}

// IOSApps returns the list SetIOSApps gave the device.
func (f *Fake) IOSApps(ctx context.Context, device string) ([]app.IOSApp, error) {
	f.record("IOSApps", []string{device})
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.iosApps[device]), nil
}

// IOSTeam returns what SetIOSTeam gave; without a team it fails with FakeIOSNoTeam.
func (f *Fake) IOSTeam(ctx context.Context) (app.IOSTeamInfo, error) {
	f.record("IOSTeam", nil)
	if f.OnIOSTeam != nil {
		return f.OnIOSTeam(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.iosTeam.Team == "" {
		return f.iosTeam, errors.New("FakeIOSNoTeam", "no developer team is found")
	}
	return f.iosTeam, nil
}

// iosDevice returns the device udid, which must be found and usable. The caller holds f.mu.
func (f *Fake) iosDevice(udid string) (ios.Device, error) {
	i := slices.IndexFunc(f.iosDevices, func(d ios.Device) bool { return d.UDID == udid })
	switch {
	case i < 0:
		return ios.Device{}, errors.New("FakeIOSDeviceNotFound", "no device or Simulator has that UDID", "udid", udid)
	case f.iosDevices[i].State == ios.StateDeveloperModeOff:
		return ios.Device{}, errors.New("FakeIOSDeveloperModeOff", "Developer Mode is off on the device", "udid", udid)
	case f.iosDevices[i].State == ios.StateUnpaired:
		return ios.Device{}, errors.New("FakeIOSDeviceUnpaired", "the device does not trust this Mac", "udid", udid)
	case !f.iosDevices[i].Usable():
		return ios.Device{}, errors.New("FakeIOSDeviceDisconnected", "the device is not connected", "udid", udid)
	}
	return f.iosDevices[i], nil
}

// iosQuestion is the question the fake asks before it builds name at version for the device d.
func iosQuestion(name, version string, d ios.Device, renewal bool) app.IOSQuestion {
	q := app.IOSQuestion{App: name, Version: version, Tool: "glutter-ios", ToolModule: "github.com/rm4n0s/glutter", ToolVersion: "v1.17.16",
		Device: d.Name, Model: d.Model, UDID: d.UDID, OSVersion: d.OSVersion, Simulator: d.Simulator, Renewal: renewal}
	if !d.Simulator {
		q.Team = FakeTeam
	}
	return q
}

// iosExpiry is the end of the profile of a build made now for the device d.
func iosExpiry(d ios.Device) time.Time {
	if d.Simulator {
		return time.Time{}
	}
	return Now.Add(7 * 24 * time.Hour)
}

// IOSInstall installs every argument on the device as an app named after the last element of its
// package, at v1.0.0, asking Confirm before each build; a module that SetModule gave is picked
// from first. A no builds nothing and ends with FakeIOSDeclined.
func (f *Fake) IOSInstall(ctx context.Context, device string, args []string, opts app.IOSInstallOptions, progress app.Progress) ([]app.IOSResult, error) {
	hold := f.record("IOSInstall", append([]string{device}, args...))
	f.mu.Lock()
	d, err := f.iosDevice(device)
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	args, picked, err := f.expand(ctx, args, opts.Pick)
	if err != nil {
		return nil, err
	}
	if picked {
		f.record("Picked", args)
	}
	var results []app.IOSResult
	for _, arg := range args {
		pkg := strings.Split(arg, "@")[0]
		name := path.Base(pkg)
		emit(progress, app.Stage{Subject: arg, Stage: app.Resolving})
		if opts.Confirm == nil {
			return results, errors.New("FakeIOSNotConfirmed", "nothing can ask before the build")
		}
		yes, err := opts.Confirm(ctx, iosQuestion(name, "v1.0.0", d, false))
		if err != nil {
			return results, err
		}
		if !yes {
			return results, errors.New("FakeIOSDeclined", "the build was declined", "app", name)
		}
		f.record("Built", []string{name})
		if !d.Simulator {
			emit(progress, app.Stage{Subject: arg, Stage: app.Signing})
		}
		emit(progress, app.Stage{Subject: arg, Stage: app.Building})
		emit(progress, app.Output{Subject: arg, Line: "glutter-ios: building " + name})
		emit(progress, app.Stage{Subject: arg, Stage: app.Installing})
		if err := wait(ctx, hold); err != nil {
			return results, err
		}
		f.mu.Lock()
		list := slices.DeleteFunc(f.iosApps[device], func(a app.IOSApp) bool { return a.Name == name })
		a := store.IOSApp{Device: device, Simulator: d.Simulator, AppID: "io.example." + name, Name: name, Label: name, Model: d.Name,
			Package: pkg, Module: pkg, Version: "v1.0.0", Query: "latest", Tool: "glutter-ios v1.17.16", ExpiresAt: iosExpiry(d),
			InstalledAt: Now, UpdatedAt: Now}
		if !d.Simulator {
			a.Team = FakeTeam
		}
		list = append(list, app.IOSApp{IOSApp: a})
		slices.SortFunc(list, func(a, b app.IOSApp) int { return strings.Compare(a.Name, b.Name) })
		if f.iosApps == nil {
			f.iosApps = map[string][]app.IOSApp{}
		}
		f.iosApps[device] = list
		f.mu.Unlock()
		emit(progress, app.Stage{Subject: arg, Stage: app.Done})
		results = append(results, app.IOSResult{Name: name, AppID: "io.example." + name, Label: name, After: "v1.0.0",
			Tool: "glutter-ios v1.17.16", Device: d.Name, Simulator: d.Simulator, Updated: true, Expires: iosExpiry(d)})
	}
	return results, nil
}

// selectedIOSApps returns the indexes of the apps of the device named, or all of them for no
// names. The caller holds f.mu.
func (f *Fake) selectedIOSApps(device string, names []string) []int {
	var out []int
	for i, a := range f.iosApps[device] {
		if len(names) == 0 || slices.Contains(names, a.Name) || slices.Contains(names, a.AppID) {
			out = append(out, i)
		}
	}
	return out
}

// iosAppState is what a check of the fake finds for an app of a device.
func iosAppState(a app.IOSApp) app.State {
	if s := app.IOSAppState(a, Now); s != "" {
		return s
	}
	return app.UpToDate
}

// IOSCheck finds what the apps' AvailableVersion and the ends of their profiles say.
func (f *Fake) IOSCheck(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error) {
	hold := f.record("IOSCheck", append([]string{device}, names...))
	f.mu.Lock()
	for _, i := range f.selectedIOSApps(device, names) {
		emit(progress, app.Stage{Subject: f.iosApps[device][i].Name, Stage: app.Resolving})
	}
	f.mu.Unlock()
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var results []app.CheckResult
	for _, i := range f.selectedIOSApps(device, names) {
		a := &f.iosApps[device][i]
		available := a.AvailableVersion
		if available == "" {
			available = a.Version
		}
		a.CheckedAt = Now
		results = append(results, app.CheckResult{Name: a.Name, Installed: a.Version, Available: available, State: iosAppState(*a)})
	}
	return results, nil
}

// IOSUpdate installs the available version of every outdated or missing app named (every app for
// no names) and builds again the apps whose profile ends, asking confirm before each build; a no
// ends with FakeIOSUpdateDeclined.
func (f *Fake) IOSUpdate(ctx context.Context, device string, names []string, confirm app.IOSConfirm, progress app.Progress) ([]app.IOSResult, error) {
	hold := f.record("IOSUpdate", append([]string{device}, names...))
	f.mu.Lock()
	d, err := f.iosDevice(device)
	todo := []app.IOSApp{}
	for _, i := range f.selectedIOSApps(device, names) {
		todo = append(todo, f.iosApps[device][i])
	}
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var results []app.IOSResult
	for _, a := range todo {
		state := iosAppState(a)
		r := app.IOSResult{Name: a.Name, AppID: a.AppID, Label: a.Label, Before: a.Version, After: a.Version, Device: d.Name, Simulator: d.Simulator, State: state}
		if state == app.UpToDate {
			results = append(results, r)
			continue
		}
		version := a.Version
		if a.AvailableVersion != "" {
			version = a.AvailableVersion
		}
		if confirm == nil {
			return results, errors.New("FakeIOSUpdateNotConfirmed", "nothing can ask before the build")
		}
		yes, err := confirm(ctx, iosQuestion(a.Name, version, d, state == app.Expiring || state == app.Expired))
		if err != nil {
			return results, err
		}
		if !yes {
			return results, errors.New("FakeIOSUpdateDeclined", "the build was declined", "app", a.Name)
		}
		f.record("Built", []string{a.Name})
		emit(progress, app.Stage{Subject: a.Name, Stage: app.Building})
		emit(progress, app.Output{Subject: a.Name, Line: "glutter-ios: building " + a.Name})
		emit(progress, app.Stage{Subject: a.Name, Stage: app.Installing})
		if err := wait(ctx, hold); err != nil {
			return results, err
		}
		f.mu.Lock()
		for i := range f.iosApps[device] {
			if b := &f.iosApps[device][i]; b.AppID == a.AppID {
				b.Version, b.AvailableVersion, b.Missing, b.UpdatedAt, b.CheckedAt, b.ExpiresAt = version, "", false, Now, Now, iosExpiry(d)
			}
		}
		f.mu.Unlock()
		emit(progress, app.Stage{Subject: a.Name, Stage: app.Done})
		r.After, r.Updated, r.Tool, r.Expires = version, true, "glutter-ios v1.17.16", iosExpiry(d)
		results = append(results, r)
	}
	return results, nil
}

// IOSRemove takes the apps named off the device's list; the device must be usable.
func (f *Fake) IOSRemove(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error) {
	hold := f.record("IOSRemove", append([]string{device}, names...))
	f.mu.Lock()
	_, err := f.iosDevice(device)
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		emit(progress, app.Stage{Subject: name, Stage: app.Removing})
	}
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var removed []string
	f.iosApps[device] = slices.DeleteFunc(f.iosApps[device], func(a app.IOSApp) bool {
		if slices.Contains(names, a.Name) || slices.Contains(names, a.AppID) {
			removed = append(removed, a.Name)
			return true
		}
		return false
	})
	return removed, nil
}

// IOSOpen records that the app name was started on the device; the device must be usable, the
// app in its list and its profile not ended.
func (f *Fake) IOSOpen(ctx context.Context, device, name string) error {
	f.record("IOSOpen", []string{device, name})
	if f.OnIOSOpen != nil {
		return f.OnIOSOpen(ctx, device, name)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.iosDevice(device); err != nil {
		return err
	}
	found := f.selectedIOSApps(device, []string{name})
	if len(found) == 0 {
		return errors.New("FakeIOSOpenNotInList", "Soft installed no app of that name on the device", "name", name)
	}
	if a := f.iosApps[device][found[0]]; !a.ExpiresAt.IsZero() && !Now.Before(a.ExpiresAt) {
		return errors.New("FakeIOSAppExpired", "the app's profile has ended", "name", name)
	}
	return nil
}
