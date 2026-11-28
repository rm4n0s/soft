package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the operations on an iOS device or Simulator (docs/SPEC.md §23).
const (
	TagIOSNoDevice           = "IOSNoDevice"
	TagIOSDeviceAmbiguous    = "IOSDeviceAmbiguous"
	TagIOSDeviceNamed        = "IOSDeviceNameAmbiguous"
	TagIOSDeviceNotFound     = "IOSDeviceNotFound"
	TagIOSDeviceUnpaired     = "IOSDeviceUnpaired"
	TagIOSDeveloperModeOff   = "IOSDeveloperModeOff"
	TagIOSDeviceDisconnected = "IOSDeviceDisconnected"
	TagIOSNoTeam             = "IOSNoTeam"
	TagIOSTeamAmbiguous      = "IOSTeamAmbiguous"
	TagIOSNotSupported       = "IOSNotSupported"
	TagIOSAppExists          = "IOSAppExists"
	TagIOSSimAppExists       = "IOSSimulatorAppExists"
	TagIOSDeclined           = "IOSDeclined"
	TagIOSNotConfirmed       = "IOSNotConfirmed"
	TagIOSNoArguments        = "IOSNoArguments"
	TagIOSPatternRefused     = "IOSPatternRefused"
	TagIOSNothingToPick      = "IOSNothingToPick"
	TagIOSPickNeeded         = "IOSPickNeeded"
	TagIOSNothingPicked      = "IOSNothingPicked"
	TagIOSPickInvalid        = "IOSPickInvalid"
	TagIOSAppNotInList       = "IOSAppNotInList"
	TagIOSNameAmbiguous      = "IOSNameAmbiguous"
	TagIOSRemoveNoNames      = "IOSRemoveNoNames"
	TagIOSUpdateGone         = "IOSUpdateGone"
	TagIOSAppExpired         = "IOSAppExpired"
)

// expiringWithin is how long before its profile ends an app of a device is expiring
// (docs/SPEC.md §23.3).
const expiringWithin = 48 * time.Hour

// IOSApp is an app that Soft installed on an iOS device or Simulator, with what is known of it
// now.
type IOSApp struct {
	store.IOSApp
	// Missing says that the device was asked and the app is no longer on it.
	Missing bool
}

// IOSResult is what an install or an update did for one app of a device or Simulator.
type IOSResult struct {
	// Name is the program's name; AppID its bundle identifier; Label the name under its icon.
	Name, AppID, Label string
	// Before is the version installed before (empty when it was not); After the one installed
	// now (the same when nothing was built, and for a renewal).
	Before, After string
	// Tool is the iOS tool and version that built it.
	Tool string
	// Device names the device ("Alex’s iPhone") or the Simulator; Simulator says which.
	Device    string
	Simulator bool
	// State is what the check of an update found; empty for an install.
	State State
	// Updated says that a new build is installed.
	Updated bool
	// Expires is the end of the new build's profile; zero for a Simulator.
	Expires time.Time
	// Warnings say what was left out or what to do on the device; they are safe to show.
	Warnings []string
	// Err is why the app of an update was not updated.
	Err error
}

// IOSQuestion is what Soft says before it builds an app for an iOS device or Simulator and
// installs it there (docs/SPEC.md §23.4 step 4).
type IOSQuestion struct {
	// App and Version are the application's name and the version built.
	App, Version string
	// Tool, ToolModule and ToolVersion are the tool, the module it runs from and its version.
	Tool, ToolModule, ToolVersion string
	// Team is the developer team that signs it; empty for a Simulator.
	Team string
	// Device, Model, UDID and OSVersion are the device's or the Simulator's.
	Device, Model, UDID, OSVersion string
	// Simulator says that it goes to a Simulator.
	Simulator bool
	// Renewal says that an update builds the version installed again, for a new profile.
	Renewal bool
}

// IOSConfirm asks the question and says whether the user said yes.
type IOSConfirm func(ctx context.Context, q IOSQuestion) (bool, error)

// IOSInstallOptions are the choices of an install on an iOS device or Simulator.
type IOSInstallOptions struct {
	// Pick asks which applications of a module to install; nil cannot ask.
	Pick Pick
	// Confirm asks before each build; nil cannot ask, and the install fails with
	// IOSNotConfirmed.
	Confirm IOSConfirm
}

// IOSTeamInfo is the developer team that a build for a device is signed with, and where it
// comes from (docs/SPEC.md §23.3).
type IOSTeamInfo struct {
	// Team is the team; FromSetting says that the setting ios.team gave it.
	Team        string
	FromSetting bool
	// Found are the teams of the keychain's Apple Development certificates.
	Found []string
}

// iosTool returns how Xcode's programs are run, once iOS is supported here and Xcode is found
// (docs/SPEC.md §23.1).
func (a *App) iosTool(ctx context.Context) (ios.Tool, error) {
	if err := ios.Supported(); err != nil {
		return ios.Tool{}, err
	}
	xc := ios.Tool{Runner: a.iosRunner, WorkDir: a.dirs.WorkDir()}
	if _, err := xc.Find(ctx); err != nil {
		return ios.Tool{}, err
	}
	return xc, nil
}

// iosDevices lists the devices and the Simulators, with every Simulator that holds an app of
// Soft's list (docs/SPEC.md §23.2).
func (a *App) iosDevices(ctx context.Context, xc ios.Tool) ([]ios.Device, error) {
	known, err := a.store.IOSDevices(ctx)
	if err != nil {
		return nil, err
	}
	var keep []string
	for _, d := range known {
		if d.Simulator {
			keep = append(keep, d.UDID)
		}
	}
	return xc.Devices(ctx, keep, nil)
}

// IOSDevices lists the iPhones, iPads and Simulators (docs/SPEC.md §23.5).
func (a *App) IOSDevices(ctx context.Context) ([]ios.Device, error) {
	xc, err := a.iosTool(ctx)
	if err != nil {
		return nil, err
	}
	return a.iosDevices(ctx, xc)
}

// findIOSDevice returns the device or Simulator an operation works on (docs/SPEC.md §23.2): the
// one of the UDID or name given, or, without one, the only available device, else the only
// booted Simulator, else the only device there is. Its state is not checked.
func findIOSDevice(devices []ios.Device, device string) (ios.Device, error) {
	if device != "" {
		if i := slices.IndexFunc(devices, func(d ios.Device) bool { return d.UDID == device }); i >= 0 {
			return devices[i], nil
		}
		var named []ios.Device
		for _, d := range devices {
			if d.Name == device {
				named = append(named, d)
			}
		}
		switch len(named) {
		case 0:
			return ios.Device{}, errors.New(TagIOSDeviceNotFound, "no device or Simulator has that UDID or name", "device", device)
		case 1:
			return named[0], nil
		}
		return ios.Device{}, errors.New(TagIOSDeviceNamed, "several devices have that name; name one by its UDID", "device", device, "udids", udids(named))
	}
	var available, booted, physical []ios.Device
	for _, d := range devices {
		switch {
		case !d.Simulator && d.State == ios.StateAvailable:
			available = append(available, d)
		case d.Simulator && d.State == ios.StateBooted:
			booted = append(booted, d)
		}
		if !d.Simulator {
			physical = append(physical, d)
		}
	}
	for _, group := range [][]ios.Device{available, booted} {
		switch {
		case len(group) == 1:
			return group[0], nil
		case len(group) > 1:
			return ios.Device{}, errors.New(TagIOSDeviceAmbiguous, "several devices or Simulators can be used; name one with --device", "udids", udids(group))
		}
	}
	if len(physical) == 1 {
		return physical[0], nil
	}
	return ios.Device{}, errors.New(TagIOSNoDevice, "no device is connected and no Simulator runs", "devices", len(physical))
}

// udids lists the UDIDs of devices, separated by commas.
func udids(devices []ios.Device) string {
	out := make([]string, len(devices))
	for i, d := range devices {
		out[i] = d.UDID
	}
	return strings.Join(out, ", ")
}

// usableDevice refuses a device that is not available with its state's Tag (docs/SPEC.md §23.2);
// a Simulator is always usable.
func usableDevice(d ios.Device) error {
	switch {
	case d.Simulator || d.State == ios.StateAvailable:
		return nil
	case d.State == ios.StateUnpaired:
		return errors.New(TagIOSDeviceUnpaired, "the device does not trust this Mac yet", "device", d.Name, "udid", d.UDID)
	case d.State == ios.StateDeveloperModeOff:
		return errors.New(TagIOSDeveloperModeOff, "Developer Mode is off on the device", "device", d.Name, "udid", d.UDID)
	}
	return errors.New(TagIOSDeviceDisconnected, "the device is not connected", "device", d.Name, "udid", d.UDID)
}

// chosenDevice finds Xcode and the device or Simulator an operation works on, which must be
// usable.
func (a *App) chosenDevice(ctx context.Context, device string) (ios.Tool, ios.Device, error) {
	xc, err := a.iosTool(ctx)
	if err != nil {
		return ios.Tool{}, ios.Device{}, err
	}
	devices, err := a.iosDevices(ctx, xc)
	if err != nil {
		return ios.Tool{}, ios.Device{}, err
	}
	d, err := findIOSDevice(devices, device)
	if err != nil {
		return ios.Tool{}, ios.Device{}, err
	}
	if err := usableDevice(d); err != nil {
		return ios.Tool{}, ios.Device{}, err
	}
	return xc, d, nil
}

// IOSTeam returns the developer team a build for a device is signed with (docs/SPEC.md §23.3):
// the setting ios.team, else the only team of the keychain's Apple Development certificates.
// Found lists those teams in both cases, when they can be read.
func (a *App) IOSTeam(ctx context.Context) (IOSTeamInfo, error) {
	if err := ios.Supported(); err != nil {
		return IOSTeamInfo{}, err
	}
	snap, err := a.Settings(ctx)
	if err != nil {
		return IOSTeamInfo{}, err
	}
	xc := ios.Tool{Runner: a.iosRunner, WorkDir: a.dirs.WorkDir()}
	found, teamsErr := xc.Teams(ctx, a.now(), nil)
	if team := snap.String(settings.IOSTeam); team != "" {
		if teamsErr != nil {
			a.log.Warn("the teams of the keychain cannot be read; the setting gives the team", "err", teamsErr)
		}
		return IOSTeamInfo{Team: team, FromSetting: true, Found: found}, nil
	}
	if teamsErr != nil {
		return IOSTeamInfo{}, teamsErr
	}
	switch len(found) {
	case 0:
		return IOSTeamInfo{}, errors.New(TagIOSNoTeam, "the keychain has no Apple Development certificate that has not expired")
	case 1:
		return IOSTeamInfo{Team: found[0], Found: found}, nil
	}
	return IOSTeamInfo{Found: found}, errors.New(TagIOSTeamAmbiguous, "the keychain has certificates of several teams; choose one with the setting ios.team",
		"teams", strings.Join(found, ", "))
}

// iosTarget is an application of a module version to build for an iOS device or Simulator.
type iosTarget struct {
	// module, version and query are the module, its version and the query to remember.
	module, version, query string
	// dir is the module's source; app the application.
	dir string
	app manifest.App
}

// iosChoices are the applications of a module for ios, as the picker lists them.
func (a *App) iosChoices(ctx context.Context, apps []manifest.App) []Choice {
	var choices []Choice
	for _, app := range apps {
		if app.RunsOn(manifest.PlatformIOS) {
			choices = append(choices, Choice{Package: app.Package, Program: pkgarg.ProgramName(app.Package), App: app.Name,
				ID: app.ID, Comment: app.Comment, Icon: a.choiceIcon(ctx, app)})
		}
	}
	return choices
}

// iosTargets turns the arguments into the applications to build: a module's applications for
// ios are picked from, a package must be one of them (docs/SPEC.md §23.4 steps 1 and 2).
func (a *App) iosTargets(ctx context.Context, tool GoTool, args []pkgarg.Arg, pick Pick, progress Progress) ([]iosTarget, error) {
	var out []iosTarget
	for _, arg := range args {
		if arg.IsPattern() {
			return nil, errors.New(TagIOSPatternRefused, "a pattern names no application; name a module or an application's package", "arg", arg.String())
		}
		progress.emit(Stage{Subject: arg.String(), Stage: Resolving})
		module, version, err := resolveModule(ctx, tool, arg.Package, arg.Query)
		if err != nil {
			return nil, err
		}
		dir, err := tool.Download(ctx, module, version, progress.output(arg.String()))
		if err != nil {
			return nil, err
		}
		apps, _, _, err := manifest.Read(ctx, dir, module)
		if err != nil {
			return nil, err
		}
		packages := []string{arg.Package}
		if arg.Package == module {
			if packages, err = a.pickIOS(ctx, module, version, a.iosChoices(ctx, apps), pick); err != nil {
				return nil, err
			}
		}
		for _, pkg := range packages {
			i := slices.IndexFunc(apps, func(app manifest.App) bool { return app.Package == pkg && app.RunsOn(manifest.PlatformIOS) })
			if i < 0 {
				return nil, errors.New(TagIOSNotSupported, "the module's soft.toml has no application for ios of that package", "package", pkg)
			}
			out = append(out, iosTarget{module: module, version: version, query: arg.Query, dir: dir, app: apps[i]})
		}
	}
	return out, nil
}

// pickIOS returns the packages of a module's applications for ios to install: the only one, or
// those pick chose.
func (a *App) pickIOS(ctx context.Context, module, version string, choices []Choice, pick Pick) ([]string, error) {
	switch {
	case len(choices) == 0:
		return nil, errors.New(TagIOSNothingToPick, "the module has no application for ios", "module", module, "version", version)
	case len(choices) == 1:
		return []string{choices[0].Package}, nil
	case pick == nil:
		names := make([]string, len(choices))
		for i, c := range choices {
			names[i] = c.Program
		}
		return nil, errors.New(TagIOSPickNeeded, "the module has several applications for ios and nothing can ask which", "module", module, "choices", strings.Join(names, ", "))
	}
	packages, err := pick(ctx, PickQuestion{Module: module, Version: version, Choices: choices})
	if err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, errors.New(TagIOSNothingPicked, "no application was picked", "module", module)
	}
	for _, p := range packages {
		if !slices.ContainsFunc(choices, func(c Choice) bool { return c.Package == p }) {
			return nil, errors.New(TagIOSPickInvalid, "an application was picked that the module does not have for ios", "module", module, "package", p)
		}
	}
	return packages, nil
}

// findIOSApps returns the apps of a device's list with the given names (a program's name, or a
// bundle identifier when two apps share a name), or every app when no name is given.
func findIOSApps(apps []store.IOSApp, names []string) ([]store.IOSApp, error) {
	if len(names) == 0 {
		return apps, nil
	}
	var out []store.IOSApp
	for _, name := range names {
		var byName []store.IOSApp
		for _, app := range apps {
			if app.Name == name {
				byName = append(byName, app)
			}
		}
		switch {
		case len(byName) > 1:
			ids := make([]string, len(byName))
			for i, app := range byName {
				ids[i] = app.AppID
			}
			return nil, errors.New(TagIOSNameAmbiguous, "two apps of the device have that name; name one by its bundle identifier", "name", name, "ids", strings.Join(ids, ", "))
		case len(byName) == 0:
			i := slices.IndexFunc(apps, func(app store.IOSApp) bool { return app.AppID == name })
			if i < 0 {
				return nil, errors.New(TagIOSAppNotInList, "Soft installed no app of that name on the device", "name", name)
			}
			byName = apps[i : i+1]
		}
		if !slices.ContainsFunc(out, func(app store.IOSApp) bool { return app.AppID == byName[0].AppID }) {
			out = append(out, byName[0])
		}
	}
	return out, nil
}

// iosDeviceName names a device as the device's list keeps it: "Alex’s iPhone (iPhone 12)", or a
// Simulator's name.
func iosDeviceName(d ios.Device) string {
	if d.Simulator || d.Model == "" || d.Model == d.Name {
		return d.Name
	}
	return d.Name + " (" + d.Model + ")"
}

// iosPresent says which of the apps are on the device, when the device can be asked: an
// available device or a booted Simulator; nil otherwise.
func (a *App) iosPresent(ctx context.Context, xc ios.Tool, d ios.Device, apps []store.IOSApp) (map[string]bool, error) {
	if (d.Simulator && d.State != ios.StateBooted) || (!d.Simulator && d.State != ios.StateAvailable) {
		return nil, nil
	}
	present := map[string]bool{}
	for _, app := range apps {
		on, err := xc.AppInstalled(ctx, d, app.AppID, nil)
		if err != nil {
			return nil, err
		}
		present[app.AppID] = on
	}
	return present, nil
}

// listDevice returns the UDID of the device whose list an operation reads, and, when the device
// can be asked, which apps of its list are on it (nil when it cannot). With a device given, one
// that Xcode cannot find or ask is read by the UDID given.
func (a *App) listDevice(ctx context.Context, device string) (string, []store.IOSApp, map[string]bool, error) {
	udid, xc, d, err := a.listedDevice(ctx, device)
	if err != nil {
		return "", nil, nil, err
	}
	apps, err := a.store.IOSApps(ctx, udid)
	if err != nil {
		return "", nil, nil, err
	}
	if d == nil {
		return udid, apps, nil, nil
	}
	present, err := a.iosPresent(ctx, xc, *d, apps)
	if err != nil {
		a.log.Warn("the apps of the device cannot be listed", "udid", udid, "err", err)
		return udid, apps, nil, nil
	}
	return udid, apps, present, nil
}

// listedDevice finds the device of a list: its UDID and, when Xcode found it, the device.
func (a *App) listedDevice(ctx context.Context, device string) (string, ios.Tool, *ios.Device, error) {
	xc, err := a.iosTool(ctx)
	var devices []ios.Device
	if err == nil {
		devices, err = a.iosDevices(ctx, xc)
	}
	if err == nil {
		var d ios.Device
		if d, err = findIOSDevice(devices, device); err == nil {
			return d.UDID, xc, &d, nil
		}
	}
	if device == "" {
		return "", ios.Tool{}, nil, err
	}
	a.log.Debug("the device cannot be asked; its list is read without it", "device", device, "err", err)
	return device, ios.Tool{}, nil, nil
}

// IOSApps returns the list of a device or Simulator: the apps Soft installed there, by name
// (docs/SPEC.md §23.5). With the device available, or the Simulator booted, an app that is no
// longer there is Missing.
func (a *App) IOSApps(ctx context.Context, device string) ([]IOSApp, error) {
	_, apps, present, err := a.listDevice(ctx, device)
	if err != nil {
		return nil, err
	}
	out := make([]IOSApp, len(apps))
	for i, app := range apps {
		out[i] = IOSApp{IOSApp: app, Missing: present != nil && !present[app.AppID]}
	}
	return out, nil
}

// profileState is the state of an app's profile at now: Expired, Expiring, or nothing (a
// Simulator's app has none).
func profileState(app store.IOSApp, now time.Time) State {
	switch {
	case app.ExpiresAt.IsZero():
		return ""
	case !now.Before(app.ExpiresAt):
		return Expired
	case app.ExpiresAt.Sub(now) <= expiringWithin:
		return Expiring
	}
	return ""
}

// IOSCheck looks for updates of the apps of a device's list with the given names, or of every
// app, and at the ends of their profiles (docs/SPEC.md §23.5); no device is needed. It records
// what it found for that device.
func (a *App) IOSCheck(ctx context.Context, device string, names []string, progress Progress) ([]CheckResult, error) {
	udid, list, present, err := a.listDevice(ctx, device)
	if err != nil {
		return nil, err
	}
	apps, err := findIOSApps(list, names)
	if err != nil {
		return nil, err
	}
	return a.iosCheck(ctx, udid, apps, present, progress)
}

// iosCheck is IOSCheck over apps already chosen; present says which are on the device, nil when
// it cannot be asked. An app that is up to date or pinned and whose profile ends soon or ended is
// Expiring or Expired.
func (a *App) iosCheck(ctx context.Context, udid string, apps []store.IOSApp, present map[string]bool, progress Progress) ([]CheckResult, error) {
	listed := make([]listedApp, len(apps))
	for i, app := range apps {
		listed[i] = listedApp{name: app.Name, module: app.Module, query: app.Query, version: app.Version, missing: present != nil && !present[app.AppID]}
	}
	results, err := a.checkListed(ctx, listed, progress)
	if err != nil {
		return nil, err
	}
	now := a.now().UTC()
	var errs []error
	for i, app := range apps {
		r := &results[i]
		if r.State == CheckFailed {
			errs = append(errs, r.Err)
			continue
		}
		if s := profileState(app, now); s != "" && (r.State == UpToDate || r.State == Pinned) {
			r.State = s
		}
		if pkgarg.IsPinned(app.Query) {
			continue
		}
		found := ""
		if r.Available != app.Version {
			found = r.Available
		}
		if err := a.store.SetIOSChecked(ctx, udid, app.AppID, found, now); err != nil {
			r.State, r.Err = CheckFailed, err
			errs = append(errs, err)
		}
	}
	return results, joinErrors(errs)
}

// iosRun is what the installs of one operation on a device or Simulator share.
type iosRun struct {
	tool    GoTool
	xc      ios.Tool
	device  ios.Device
	team    string
	confirm IOSConfirm
	// trusted says that an app of the team is in the device's list already: its developer was
	// trusted on the device before, or the user was told how.
	trusted bool
}

// startIOSRun finds Xcode, the device, the team of a device and the Go command, for an install
// or an update.
func (a *App) startIOSRun(ctx context.Context, device string, confirm IOSConfirm) (*iosRun, error) {
	xc, d, err := a.chosenDevice(ctx, device)
	if err != nil {
		return nil, err
	}
	r := &iosRun{xc: xc, device: d, confirm: confirm}
	if d.Simulator {
		if err := ios.SimulatorSupported(); err != nil {
			return nil, err
		}
	} else {
		team, err := a.IOSTeam(ctx)
		if err != nil {
			return nil, err
		}
		r.team = team.Team
		apps, err := a.store.IOSApps(ctx, d.UDID)
		if err != nil {
			return nil, err
		}
		r.trusted = slices.ContainsFunc(apps, func(app store.IOSApp) bool { return app.Team == r.team })
	}
	if r.tool, err = a.goTool(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// IOSTrustWords is what Soft says after the first install of a team's app on a device
// (docs/SPEC.md §23.5).
const IOSTrustWords = "Before the app opens, trust its developer once: on the device, open Settings, General, VPN & Device Management, tap the Apple Development entry and choose Trust."

// installIOSTarget builds an application for the device and installs it there, in the order of
// docs/SPEC.md §23.4 steps 2 to 7. old is its row of the device's list when it has one; renewal
// says that an update builds the version installed again.
func (a *App) installIOSTarget(ctx context.Context, r *iosRun, t iosTarget, old *store.IOSApp, renewal bool, progress Progress) (IOSResult, error) {
	subject := pkgarg.ProgramName(t.app.Package)
	out := progress.output(subject)
	d := r.device
	res := IOSResult{Name: subject, AppID: t.app.ID, Label: t.app.Name, After: t.version, Device: d.Name, Simulator: d.Simulator}
	if old != nil {
		res.Before = old.Version
	}
	progress.emit(Stage{Subject: subject, Stage: Reading})
	mf, err := r.tool.ModFile(ctx, t.dir, out)
	if err != nil {
		return res, err
	}
	it, err := chooseIOSTool(mf)
	if err != nil {
		return res, err
	}
	res.Tool = it.String()
	if !d.Simulator || d.State == ios.StateBooted {
		on, err := r.xc.AppInstalled(ctx, d, t.app.ID, ios.Output(out))
		if err != nil {
			return res, err
		}
		if on && old == nil {
			return res, errors.New(TagIOSAppExists, "an app of that bundle identifier that Soft did not install is on the device", "id", t.app.ID, "device", d.Name)
		}
	}
	if r.confirm == nil {
		return res, errors.New(TagIOSNotConfirmed, "nothing can ask before the build; answer with --yes", "app", t.app.Name)
	}
	ok, err := r.confirm(ctx, IOSQuestion{App: t.app.Name, Version: t.version, Tool: "glutter-ios", ToolModule: glutterModule, ToolVersion: it.version,
		Team: r.team, Device: d.Name, Model: d.Model, UDID: d.UDID, OSVersion: d.OSVersion, Simulator: d.Simulator, Renewal: renewal})
	if err != nil {
		return res, err
	}
	if !ok {
		return res, errors.New(TagIOSDeclined, "the user said no; nothing was built", "app", t.app.Name)
	}
	l, err := a.lock(ctx)
	if err != nil {
		return res, err
	}
	defer a.unlock(l)
	if d.Simulator && d.State != ios.StateBooted {
		if err := r.xc.Boot(ctx, d.UDID, ios.Output(out)); err != nil {
			return res, err
		}
		r.device.State, d.State = ios.StateBooted, ios.StateBooted
		on, err := r.xc.AppInstalled(ctx, d, t.app.ID, ios.Output(out))
		if err != nil {
			return res, err
		}
		if on && old == nil {
			return res, errors.New(TagIOSSimAppExists, "an app of that bundle identifier that Soft did not install is on the Simulator", "id", t.app.ID, "device", d.Name)
		}
	}
	progress.emit(Stage{Subject: subject, Stage: Building})
	b := iosBuild{module: t.module, dir: t.dir, version: t.version, app: t.app, tool: it, device: d, team: r.team,
		stage: func(s StageName) { progress.emit(Stage{Subject: subject, Stage: s}) }}
	var profile ios.Profile
	warnings, err := a.buildIOS(ctx, r.tool, r.xc, b, a.now(), out, func(bundle string, p ios.Profile) error {
		profile = p
		progress.emit(Stage{Subject: subject, Stage: Installing})
		return r.xc.Install(ctx, d, bundle, ios.Output(out))
	})
	res.Warnings = append(res.Warnings, warnings...)
	if err != nil {
		return res, err
	}
	now := a.now().UTC()
	row := store.IOSApp{Device: d.UDID, Simulator: d.Simulator, AppID: t.app.ID, Name: subject, Label: t.app.Name, Model: iosDeviceName(d),
		Package: t.app.Package, Module: t.module, Version: t.version, Query: t.query, Tool: it.String(), Team: r.team,
		ExpiresAt: profile.Expires, InstalledAt: now, UpdatedAt: now, CheckedAt: now}
	if d.Simulator {
		row.ExpiresAt = time.Time{}
	}
	if old != nil {
		row.InstalledAt = old.InstalledAt
	}
	if env, err := r.tool.Env(ctx); err == nil {
		row.Toolchain = env.GOVERSION
	}
	if err := a.store.PutIOSApp(ctx, row); err != nil {
		return res, err
	}
	res.Updated, res.Expires = true, row.ExpiresAt
	if !d.Simulator && !r.trusted {
		res.Warnings = append(res.Warnings, IOSTrustWords)
		r.trusted = true
	}
	a.log.Info("installed on an iOS device", "app", t.app.ID, "version", t.version, "udid", d.UDID, "simulator", d.Simulator, "tool", it.String())
	return res, nil
}

// IOSInstall builds applications for an iOS device or Simulator and installs them there
// (docs/SPEC.md §23.4). Every argument is checked first; a failing application does not stop
// the others.
func (a *App) IOSInstall(ctx context.Context, device string, args []string, opts IOSInstallOptions, progress Progress) ([]IOSResult, error) {
	if len(args) == 0 {
		return nil, errors.New(TagIOSNoArguments, "name at least one application to install on the device")
	}
	parsed := make([]pkgarg.Arg, 0, len(args))
	for _, s := range args {
		arg, err := pkgarg.Parse(s)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, arg)
	}
	r, err := a.startIOSRun(ctx, device, opts.Confirm)
	if err != nil {
		return nil, err
	}
	targets, err := a.iosTargets(ctx, r.tool, parsed, opts.Pick, progress)
	if err != nil {
		return nil, err
	}
	list, err := a.store.IOSApps(ctx, r.device.UDID)
	if err != nil {
		return nil, err
	}
	var results []IOSResult
	var errs []error
	for _, t := range targets {
		var old *store.IOSApp
		if i := slices.IndexFunc(list, func(app store.IOSApp) bool { return app.AppID == t.app.ID }); i >= 0 {
			old = &list[i]
		}
		res, err := a.installIOSTarget(ctx, r, t, old, false, progress)
		results = append(results, res)
		if err != nil {
			a.failed(progress, res.Name, "an install on an iOS device failed", err)
			errs = append(errs, err)
			continue
		}
		progress.emit(Stage{Subject: res.Name, Stage: Done})
	}
	return results, joinErrors(errs)
}

// IOSUpdate checks the apps of a device's list with the given names, or every app, and installs
// on the device what the check found outdated or missing, and the apps whose profile is expiring
// or expired again at their version (a renewal), as IOSInstall does with the query kept; the
// question is asked again (docs/SPEC.md §23.5). An app that fails does not stop the others.
func (a *App) IOSUpdate(ctx context.Context, device string, names []string, confirm IOSConfirm, progress Progress) ([]IOSResult, error) {
	r, err := a.startIOSRun(ctx, device, confirm)
	if err != nil {
		return nil, err
	}
	list, err := a.store.IOSApps(ctx, r.device.UDID)
	if err != nil {
		return nil, err
	}
	apps, err := findIOSApps(list, names)
	if err != nil {
		return nil, err
	}
	present, err := a.iosPresent(ctx, r.xc, r.device, apps)
	if err != nil {
		return nil, err
	}
	checks, err := a.iosCheck(ctx, r.device.UDID, apps, present, progress)
	if err != nil && checks == nil {
		return nil, err
	}
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	results := make([]IOSResult, 0, len(apps))
	for i, app := range apps {
		c := checks[i]
		res := IOSResult{Name: app.Name, AppID: app.AppID, Label: app.Label, Before: app.Version, After: app.Version, Tool: app.Tool,
			Device: r.device.Name, Simulator: r.device.Simulator, State: c.State, Expires: app.ExpiresAt, Err: c.Err}
		if c.State != Outdated && c.State != Missing && c.State != Expiring && c.State != Expired {
			results = append(results, res)
			continue
		}
		res, updateErr := a.updateIOSApp(ctx, r, app, c, progress)
		if updateErr != nil {
			a.failed(progress, app.Name, "an update on an iOS device failed", updateErr)
			res.Err = updateErr
			errs = append(errs, updateErr)
		} else {
			progress.emit(Stage{Subject: app.Name, Stage: Done})
		}
		results = append(results, res)
	}
	return results, joinErrors(errs)
}

// updateIOSApp installs the version a check found of an app of the device's list, or, for a
// renewal, the version installed.
func (a *App) updateIOSApp(ctx context.Context, r *iosRun, app store.IOSApp, c CheckResult, progress Progress) (IOSResult, error) {
	res := IOSResult{Name: app.Name, AppID: app.AppID, Label: app.Label, Before: app.Version, After: app.Version, Tool: app.Tool,
		Device: r.device.Name, Simulator: r.device.Simulator, State: c.State, Expires: app.ExpiresAt}
	version, renewal := c.Available, c.State == Expiring || c.State == Expired
	if renewal {
		version = app.Version
	}
	dir, err := r.tool.Download(ctx, app.Module, version, progress.output(app.Name))
	if err != nil {
		return res, err
	}
	apps, _, _, err := manifest.Read(ctx, dir, app.Module)
	if err != nil {
		return res, err
	}
	i := slices.IndexFunc(apps, func(m manifest.App) bool { return m.Package == app.Package && m.RunsOn(manifest.PlatformIOS) })
	if i < 0 || apps[i].ID != app.AppID {
		return res, errors.New(TagIOSUpdateGone, "that version has no application for ios of that package and bundle identifier", "package", app.Package, "id", app.AppID, "version", version)
	}
	done, err := a.installIOSTarget(ctx, r, iosTarget{module: app.Module, version: version, query: app.Query, dir: dir, app: apps[i]}, &app, renewal, progress)
	done.State, done.Before = c.State, app.Version
	return done, err
}

// IOSRemove uninstalls apps of the device's list from the device or Simulator and takes them off
// the list (docs/SPEC.md §23.5). Every name must be in the list before anything is removed; an
// app that is already gone from the device is only taken off the list. A Simulator that is shut
// down is booted.
func (a *App) IOSRemove(ctx context.Context, device string, names []string, progress Progress) ([]string, error) {
	if len(names) == 0 {
		return nil, errors.New(TagIOSRemoveNoNames, "name at least one app to remove from the device")
	}
	xc, d, err := a.chosenDevice(ctx, device)
	if err != nil {
		return nil, err
	}
	list, err := a.store.IOSApps(ctx, d.UDID)
	if err != nil {
		return nil, err
	}
	apps, err := findIOSApps(list, names)
	if err != nil {
		return nil, err
	}
	l, err := a.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer a.unlock(l)
	if d.Simulator && d.State != ios.StateBooted {
		if err := xc.Boot(ctx, d.UDID, nil); err != nil {
			return nil, err
		}
		d.State = ios.StateBooted
	}
	var removed []string
	var errs []error
	for _, app := range apps {
		progress.emit(Stage{Subject: app.Name, Stage: Removing})
		out := ios.Output(progress.output(app.Name))
		on, err := xc.AppInstalled(ctx, d, app.AppID, out)
		if err == nil && on {
			err = xc.Uninstall(ctx, d, app.AppID, out)
		}
		if err == nil {
			err = a.store.RemoveIOSApp(ctx, d.UDID, app.AppID)
		}
		if err != nil {
			a.failed(progress, app.Name, "a remove from an iOS device failed", err)
			errs = append(errs, err)
			continue
		}
		progress.emit(Stage{Subject: app.Name, Stage: Done})
		a.log.Info("removed from an iOS device", "app", app.AppID, "udid", d.UDID)
		removed = append(removed, app.Name)
	}
	return removed, joinErrors(errs)
}

// IOSOpen starts an app of the device's list on the device, or on the Simulator, which is booted
// and shown when it is not (docs/SPEC.md §23.5). An app whose profile ended is not opened on a
// device.
func (a *App) IOSOpen(ctx context.Context, device, name string) error {
	xc, d, err := a.chosenDevice(ctx, device)
	if err != nil {
		return err
	}
	list, err := a.store.IOSApps(ctx, d.UDID)
	if err != nil {
		return err
	}
	apps, err := findIOSApps(list, []string{name})
	if err != nil {
		return err
	}
	app := apps[0]
	if profileState(app, a.now()) == Expired {
		return errors.New(TagIOSAppExpired, "the app's profile ended, so the device does not open it", "name", app.Name, "expired", app.ExpiresAt.UTC().Format(time.DateOnly))
	}
	if d.Simulator && d.State != ios.StateBooted {
		if err := xc.Boot(ctx, d.UDID, nil); err != nil {
			return err
		}
		d.State = ios.StateBooted
	}
	if err := xc.Launch(ctx, d, app.AppID, nil); err != nil {
		return err
	}
	a.log.Info("opened on an iOS device", "app", app.AppID, "udid", d.UDID)
	return nil
}
