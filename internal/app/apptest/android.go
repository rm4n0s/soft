package apptest

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The serials of Phones.
const (
	PixelSerial  = "PIXEL9A1"
	GalaxySerial = "R5CX12AB"
	LockedSerial = "ZX1G22"
)

// Phones returns fixed phones: a Pixel 9 and a Galaxy S24 ready, and one that has not allowed
// this computer yet.
func Phones() []android.Phone {
	return []android.Phone{
		{Serial: PixelSerial, State: android.StateDevice, Model: "Pixel 9", Release: "15", API: 35, ABIs: []string{android.ABIArm64}},
		{Serial: GalaxySerial, State: android.StateDevice, Model: "Galaxy S24", Release: "14", API: 34, ABIs: []string{android.ABIArm64}},
		{Serial: LockedSerial, State: android.StateUnauthorized},
	}
}

// PhoneApps returns a fixed list of the apps Soft installed on the phone serial, sorted by name:
// one with an update available, one up to date and one no longer on the phone.
func PhoneApps(serial, model string) []app.AndroidApp {
	day := 24 * time.Hour
	mk := func(name, label, id, version, available string, missing bool) app.AndroidApp {
		return app.AndroidApp{AndroidApp: store.AndroidApp{
			Device: serial, AppID: id, Name: name, Label: label, Model: model,
			Package: "example.com/" + name + "/cmd/" + name, Module: "example.com/" + name, Version: version, Query: "latest",
			Toolchain: "go1.27.4", Tool: "glutter-android v1.17.16", InstalledAt: Now.Add(-30 * day), UpdatedAt: Now.Add(-3 * day),
			AvailableVersion: available, CheckedAt: Now.Add(-day),
		}, Missing: missing}
	}
	return []app.AndroidApp{
		mk("editor", "Editor", "io.example.Editor", "v2.3.0", "", true),
		mk("notes", "Notes", "io.example.Notes", "v1.3.0", "", false),
		mk("viewer", "Viewer", "io.example.Viewer", "v1.0.0", "v1.1.0", false),
	}
}

// SetPhones changes the phones the fake sees.
func (f *Fake) SetPhones(phones []android.Phone) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.phones = slices.Clone(phones)
}

// SetPhoneApps changes the list of the phone serial.
func (f *Fake) SetPhoneApps(serial string, apps []app.AndroidApp) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.phoneApps == nil {
		f.phoneApps = map[string][]app.AndroidApp{}
	}
	f.phoneApps[serial] = slices.Clone(apps)
}

// AndroidPhones returns the phones SetPhones gave.
func (f *Fake) AndroidPhones(ctx context.Context) ([]android.Phone, error) {
	f.record("AndroidPhones", nil)
	if f.OnAndroidPhones != nil {
		return f.OnAndroidPhones(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.phones), nil
}

// AndroidApps returns the list SetPhoneApps gave the phone device.
func (f *Fake) AndroidApps(ctx context.Context, device string) ([]app.AndroidApp, error) {
	f.record("AndroidApps", []string{device})
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.phoneApps[device]), nil
}

// phone returns the phone device, which must be connected and ready. The caller holds f.mu.
func (f *Fake) phone(device string) (android.Phone, error) {
	i := slices.IndexFunc(f.phones, func(p android.Phone) bool { return p.Serial == device })
	switch {
	case i < 0:
		return android.Phone{}, errors.New("FakeAndroidPhoneNotConnected", "the phone is not connected", "serial", device)
	case f.phones[i].State == android.StateUnauthorized:
		return android.Phone{}, errors.New("FakeAndroidPhoneUnauthorized", "the phone has not allowed this computer to debug it", "serial", device)
	case f.phones[i].State != android.StateDevice:
		return android.Phone{}, errors.New("FakeAndroidPhoneOffline", "the phone is offline", "serial", device)
	}
	return f.phones[i], nil
}

// question is the question the fake asks before it builds name at version for the phone p.
func question(name, version string, p android.Phone) app.AndroidQuestion {
	return app.AndroidQuestion{App: name, Version: version, Tool: "glutter-android", ToolModule: "github.com/rm4n0s/glutter",
		ToolVersion: "v1.17.16", Phone: p.Model, Serial: p.Serial, Permissions: []string{"android.permission.INTERNET"}}
}

// AndroidInstall installs every argument on the phone device as an app named after the last
// element of its package, at v1.0.0, asking Confirm before each build; a module that SetModule
// gave is picked from first. A no builds nothing and ends with FakeAndroidDeclined.
func (f *Fake) AndroidInstall(ctx context.Context, device string, args []string, opts app.AndroidInstallOptions, progress app.Progress) ([]app.AndroidResult, error) {
	hold := f.record("AndroidInstall", append([]string{device}, args...))
	if f.OnAndroidInstall != nil {
		return f.OnAndroidInstall(ctx, device, args, opts, progress)
	}
	f.mu.Lock()
	p, err := f.phone(device)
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
	var results []app.AndroidResult
	for _, arg := range args {
		pkg := strings.Split(arg, "@")[0]
		name := path.Base(pkg)
		emit(progress, app.Stage{Subject: arg, Stage: app.Resolving})
		if opts.Confirm == nil {
			return results, errors.New("FakeAndroidNotConfirmed", "nothing can ask before the build")
		}
		yes, err := opts.Confirm(ctx, question(name, "v1.0.0", p))
		if err != nil {
			return results, err
		}
		if !yes {
			return results, errors.New("FakeAndroidDeclined", "the build was declined", "app", name)
		}
		f.record("Built", []string{name})
		emit(progress, app.Stage{Subject: arg, Stage: app.Building})
		emit(progress, app.Output{Subject: arg, Line: "glutter-android: building " + name})
		emit(progress, app.Stage{Subject: arg, Stage: app.Signing})
		emit(progress, app.Stage{Subject: arg, Stage: app.Installing})
		if err := wait(ctx, hold); err != nil {
			return results, err
		}
		f.mu.Lock()
		list := slices.DeleteFunc(f.phoneApps[device], func(a app.AndroidApp) bool { return a.Name == name })
		list = append(list, app.AndroidApp{AndroidApp: store.AndroidApp{
			Device: device, AppID: "io.example." + name, Name: name, Label: name, Model: p.Model, Package: pkg, Module: pkg,
			Version: "v1.0.0", Query: "latest", Tool: "glutter-android v1.17.16", InstalledAt: Now, UpdatedAt: Now,
		}})
		slices.SortFunc(list, func(a, b app.AndroidApp) int { return strings.Compare(a.Name, b.Name) })
		if f.phoneApps == nil {
			f.phoneApps = map[string][]app.AndroidApp{}
		}
		f.phoneApps[device] = list
		f.mu.Unlock()
		emit(progress, app.Stage{Subject: arg, Stage: app.Done})
		results = append(results, app.AndroidResult{Name: name, AppID: "io.example." + name, Label: name, After: "v1.0.0",
			Tool: "glutter-android v1.17.16", Phone: p.Model, Updated: true})
	}
	return results, nil
}

// selectedApps returns the indexes of the apps of the phone device named, or all of them for no
// names. The caller holds f.mu.
func (f *Fake) selectedApps(device string, names []string) []int {
	var out []int
	for i, a := range f.phoneApps[device] {
		if len(names) == 0 || slices.Contains(names, a.Name) || slices.Contains(names, a.AppID) {
			out = append(out, i)
		}
	}
	return out
}

// appState is what a check of the fake finds for an app of a phone.
func appState(a app.AndroidApp) app.State {
	if s := app.AndroidAppState(a); s != "" {
		return s
	}
	return app.UpToDate
}

// AndroidCheck finds what the apps' AvailableVersion says, as Check does.
func (f *Fake) AndroidCheck(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error) {
	hold := f.record("AndroidCheck", append([]string{device}, names...))
	if f.OnAndroidCheck != nil {
		return f.OnAndroidCheck(ctx, device, names, progress)
	}
	f.mu.Lock()
	for _, i := range f.selectedApps(device, names) {
		emit(progress, app.Stage{Subject: f.phoneApps[device][i].Name, Stage: app.Resolving})
	}
	f.mu.Unlock()
	if err := wait(ctx, hold); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var results []app.CheckResult
	for _, i := range f.selectedApps(device, names) {
		a := &f.phoneApps[device][i]
		available := a.AvailableVersion
		if available == "" {
			available = a.Version
		}
		a.CheckedAt = Now
		results = append(results, app.CheckResult{Name: a.Name, Installed: a.Version, Available: available, State: appState(*a)})
	}
	return results, nil
}

// AndroidUpdate installs the available version of every outdated or missing app named (every app
// for no names), asking confirm before each build; a no leaves that app as it is.
func (f *Fake) AndroidUpdate(ctx context.Context, device string, names []string, confirm app.AndroidConfirm, progress app.Progress) ([]app.AndroidResult, error) {
	hold := f.record("AndroidUpdate", append([]string{device}, names...))
	if f.OnAndroidUpdate != nil {
		return f.OnAndroidUpdate(ctx, device, names, confirm, progress)
	}
	f.mu.Lock()
	p, err := f.phone(device)
	todo := []app.AndroidApp{}
	for _, i := range f.selectedApps(device, names) {
		todo = append(todo, f.phoneApps[device][i])
	}
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var results []app.AndroidResult
	for _, a := range todo {
		state := appState(a)
		r := app.AndroidResult{Name: a.Name, AppID: a.AppID, Label: a.Label, Before: a.Version, After: a.Version, Phone: p.Model, State: state}
		if state != app.Outdated && state != app.Missing {
			results = append(results, r)
			continue
		}
		version := a.Version
		if a.AvailableVersion != "" {
			version = a.AvailableVersion
		}
		if confirm == nil {
			return results, errors.New("FakeAndroidUpdateNotConfirmed", "nothing can ask before the build")
		}
		yes, err := confirm(ctx, question(a.Name, version, p))
		if err != nil {
			return results, err
		}
		if !yes {
			return results, errors.New("FakeAndroidUpdateDeclined", "the build was declined", "app", a.Name)
		}
		f.record("Built", []string{a.Name})
		emit(progress, app.Stage{Subject: a.Name, Stage: app.Building})
		emit(progress, app.Output{Subject: a.Name, Line: "glutter-android: building " + a.Name})
		emit(progress, app.Stage{Subject: a.Name, Stage: app.Installing})
		if err := wait(ctx, hold); err != nil {
			return results, err
		}
		f.mu.Lock()
		for i := range f.phoneApps[device] {
			if b := &f.phoneApps[device][i]; b.AppID == a.AppID {
				b.Version, b.AvailableVersion, b.Missing, b.UpdatedAt, b.CheckedAt = version, "", false, Now, Now
			}
		}
		f.mu.Unlock()
		emit(progress, app.Stage{Subject: a.Name, Stage: app.Done})
		r.After, r.Updated, r.Tool = version, true, "glutter-android v1.17.16"
		results = append(results, r)
	}
	return results, nil
}

// AndroidRemove takes the apps named off the phone's list; the phone must be ready.
func (f *Fake) AndroidRemove(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error) {
	hold := f.record("AndroidRemove", append([]string{device}, names...))
	if f.OnAndroidRemove != nil {
		return f.OnAndroidRemove(ctx, device, names, progress)
	}
	f.mu.Lock()
	_, err := f.phone(device)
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
	f.phoneApps[device] = slices.DeleteFunc(f.phoneApps[device], func(a app.AndroidApp) bool {
		if slices.Contains(names, a.Name) || slices.Contains(names, a.AppID) {
			removed = append(removed, a.Name)
			return true
		}
		return false
	})
	return removed, nil
}

// AndroidOpen records that the app name was started on the phone device; the phone must be ready
// and the app in its list.
func (f *Fake) AndroidOpen(ctx context.Context, device, name string) error {
	f.record("AndroidOpen", []string{device, name})
	if f.OnAndroidOpen != nil {
		return f.OnAndroidOpen(ctx, device, name)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.phone(device); err != nil {
		return err
	}
	if len(f.selectedApps(device, []string{name})) == 0 {
		return errors.New("FakeAndroidOpenNotInList", "Soft installed no app of that name on the phone", "name", name)
	}
	return nil
}

// SetSigningKey says whether the fake has a signing key stored.
func (f *Fake) SetSigningKey(stored bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signingKey = stored
}

// SigningKeyStatus says whether a signing key is stored.
func (f *Fake) SigningKeyStatus(context.Context) (bool, error) {
	f.record("SigningKeyStatus", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.signingKey, nil
}

// ExportSigningKey records the export of the key to path; it writes nothing. Without a stored key
// it fails with FakeSigningKeyMissing.
func (f *Fake) ExportSigningKey(_ context.Context, path string) error {
	f.record("ExportSigningKey", []string{path})
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.signingKey {
		return errors.New("FakeSigningKeyMissing", "no Android signing key is stored")
	}
	return nil
}

// ImportSigningKey records the import of the key of path, which reads nothing, and stores a key;
// a stored key is replaced only with replace (else FakeSigningKeyExists).
func (f *Fake) ImportSigningKey(_ context.Context, path string, replace bool) error {
	call := "ImportSigningKey"
	if replace {
		call += " --replace"
	}
	f.record(call, []string{path})
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.signingKey && !replace {
		return errors.New("FakeSigningKeyExists", "an Android signing key is stored already", "path", path)
	}
	f.signingKey = true
	return nil
}
