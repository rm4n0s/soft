package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	appErrors "github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The made-up devices of the soft ios tests.
const (
	fakePhoneUDID = "00008101-000A1B2C3D4E001E"
	fakeSimUDID   = "79F7118A-DDFC-4488-92A0-85E67937C472"
)

// fakeIOSDevices are the devices the fake application sees: an iPhone that is ready, an iPad
// in Developer Mode off, a booted Simulator and one shut down.
var fakeIOSDevices = []ios.Device{
	{UDID: fakePhoneUDID, Name: "Alex’s iPhone", Model: "iPhone 12", OSVersion: "18.7.3", State: ios.StateAvailable},
	{UDID: "00008103-000F0E0D0C0B001E", Name: "Alex’s \x1b[2JiPad", Model: "iPad Air", OSVersion: "18.7", State: ios.StateDeveloperModeOff},
	{UDID: fakeSimUDID, Name: "iPhone 17", Model: "iPhone 17", OSVersion: "27.2", State: ios.StateBooted, Simulator: true},
	{UDID: "0B4C5E3A-1F2D-4C6B-9A8E-7D6C5B4A3F2E", Name: "iPad Pro 13-inch", Model: "iPad Pro 13-inch", OSVersion: "27.2", State: ios.StateShutdown, Simulator: true},
}

// fakeIOSApps is the list of the iPhone: one app with an update, one whose profile ended, one
// missing; the first profile ends at expires.
func fakeIOSApps(expires time.Time) []app.IOSApp {
	row := func(id, name, version, available string, ends time.Time) store.IOSApp {
		return store.IOSApp{Device: fakePhoneUDID, AppID: id, Name: name, Label: strings.ToUpper(name[:1]) + name[1:], Model: "Alex’s iPhone (iPhone 12)",
			Package: "example.com/" + name + "/cmd/" + name, Module: "example.com/" + name, Version: version, Query: "latest", Toolchain: "go1.27.4",
			Tool: "glutter-ios v1.17.16", Team: "ABCDE12345", ExpiresAt: ends, InstalledAt: when, UpdatedAt: when, AvailableVersion: available, CheckedAt: when}
	}
	return []app.IOSApp{
		{IOSApp: row("io.example.notes", "notes", "v1.0.0", "v1.1.0", expires)},
		{IOSApp: row("io.example.sync", "sync", "v1.2.0", "", when.AddDate(0, 0, -1))},
		{IOSApp: row("io.example.viewer", "viewer", "v2.0.0", "", expires), Missing: true},
	}
}

func (f *fakeApp) IOSDevices(context.Context) ([]ios.Device, error) {
	f.record("iosdevices")
	if f.noProgram {
		return nil, f.failWith
	}
	return fakeIOSDevices, f.failWith
}

func (f *fakeApp) IOSApps(_ context.Context, device string) ([]app.IOSApp, error) {
	f.record("iosapps", device)
	if f.noProgram {
		return nil, f.failWith
	}
	expires := time.Now().Add(5*24*time.Hour + time.Hour)
	if f.fixedExpiry {
		expires = when.AddDate(0, 0, 7)
	}
	return fakeIOSApps(expires), f.failWith
}

func (f *fakeApp) IOSInstall(ctx context.Context, device string, args []string, opts app.IOSInstallOptions, _ app.Progress) ([]app.IOSResult, error) {
	f.record("iosinstall", device, args)
	if f.failWith != nil {
		return nil, f.failWith
	}
	packages := args
	if args[0] == pair.Module {
		if opts.Pick == nil {
			return nil, appErrors.New(app.TagIOSPickNeeded, "x", "module", pair.Module, "choices", "notes, sync")
		}
		var err error
		if packages, err = opts.Pick(ctx, pair); err != nil {
			return nil, err
		}
	}
	simulator := device == fakeSimUDID
	var results []app.IOSResult
	for i, p := range packages {
		name := p[strings.LastIndex(p, "/")+1:]
		res := app.IOSResult{Name: name, AppID: "io.example." + name, Label: name, After: "v1.0.0", Tool: "glutter-ios v1.17.16", Device: "Alex’s iPhone"}
		q := app.IOSQuestion{App: name, Version: "v1.0.0", Tool: "glutter-ios", ToolModule: "github.com/rm4n0s/glutter", ToolVersion: "v1.17.16",
			Team: "ABCDE12345", Device: "Alex’s iPhone", Model: "iPhone 12", UDID: fakePhoneUDID, OSVersion: "18.7.3"}
		if simulator {
			res.Device, res.Simulator = "iPhone 17", true
			q = app.IOSQuestion{App: name, Version: "v1.0.0", Tool: "glutter-ios", ToolModule: "github.com/rm4n0s/glutter", ToolVersion: "v1.17.16",
				Device: "iPhone 17", Model: "iPhone 17", UDID: fakeSimUDID, OSVersion: "27.2", Simulator: true}
		}
		if opts.Confirm == nil {
			return results, appErrors.New(app.TagIOSNotConfirmed, "x", "app", name)
		}
		ok, err := opts.Confirm(ctx, q)
		if err != nil {
			return results, err
		}
		if !ok {
			results = append(results, res)
			return results, appErrors.New(app.TagIOSDeclined, "x", "app", name)
		}
		res.Updated = true
		if i == 0 && !simulator {
			res.Warnings = []string{app.IOSTrustWords}
		}
		results = append(results, res)
	}
	return results, nil
}

func (f *fakeApp) IOSCheck(_ context.Context, device string, names []string, _ app.Progress) ([]app.CheckResult, error) {
	f.record("ioscheck", device, names)
	return []app.CheckResult{{Name: "notes", Installed: "v1.0.0", Available: "v1.1.0", State: app.Outdated},
		{Name: "sync", Installed: "v1.2.0", Available: "v1.2.0", State: app.Expired},
		{Name: "viewer", Installed: "v2.0.0", Available: "v2.0.0", State: app.Expiring}}, f.failWith
}

func (f *fakeApp) IOSUpdate(ctx context.Context, device string, names []string, confirm app.IOSConfirm, _ app.Progress) ([]app.IOSResult, error) {
	f.record("iosupdate", device, names)
	if confirm == nil {
		return nil, appErrors.New(app.TagIOSNotConfirmed, "x", "app", "notes")
	}
	if _, err := confirm(ctx, app.IOSQuestion{App: "Sync", Version: "v1.2.0", Tool: "glutter-ios", ToolModule: "github.com/rm4n0s/glutter", ToolVersion: "v1.17.16",
		Team: "ABCDE12345", Device: "Alex’s iPhone", Model: "iPhone 12", UDID: fakePhoneUDID, Renewal: true}); err != nil {
		return nil, err
	}
	return []app.IOSResult{
		{Name: "notes", Before: "v1.0.0", After: "v1.1.0", Device: "Alex’s iPhone", State: app.Outdated, Updated: true},
		{Name: "sync", Before: "v1.2.0", After: "v1.2.0", Device: "Alex’s iPhone", State: app.Expired, Updated: true},
		{Name: "viewer", Before: "v2.0.0", After: "v2.0.0", Device: "Alex’s iPhone", State: app.UpToDate},
	}, f.failWith
}

func (f *fakeApp) IOSRemove(_ context.Context, device string, names []string, _ app.Progress) ([]string, error) {
	f.record("iosremove", device, names)
	return names, f.failWith
}

func (f *fakeApp) IOSOpen(_ context.Context, device, name string) error {
	f.record("iosopen", device, name)
	return f.failWith
}

func (f *fakeApp) IOSTeam(context.Context) (app.IOSTeamInfo, error) {
	f.record("iosteam")
	if f.failWith != nil {
		return app.IOSTeamInfo{}, f.failWith
	}
	return app.IOSTeamInfo{Team: "ABCDE12345", Found: []string{"ABCDE12345"}}, nil
}

func TestIOSGolden(t *testing.T) {
	tests := []struct {
		name string
		app  *fakeApp
		args []string
	}{
		{"ios-devices", &fakeApp{}, []string{"ios", "devices"}},
		{"ios-devices-none", &fakeApp{noProgram: true}, []string{"ios", "devices"}},
		{"ios-devices-no-xcode", &fakeApp{failWith: appErrors.New("IOSXcodeMissing", "x")}, []string{"ios", "devices"}},
		{"ios-devices-linux", &fakeApp{failWith: appErrors.New("IOSNotOnThisSystem", "x")}, []string{"ios", "devices"}},
		{"ios-install", &fakeApp{terminal: true, answers: []string{"y"}}, []string{"ios", "install", "example.com/notes/cmd/notes"}},
		{"ios-install-simulator", &fakeApp{}, []string{"ios", "install", "--yes", "--device", fakeSimUDID, "example.com/notes/cmd/notes"}},
		{"ios-install-declined", &fakeApp{terminal: true, answers: []string{"n"}}, []string{"ios", "install", "example.com/notes/cmd/notes"}},
		{"ios-install-no-terminal", &fakeApp{}, []string{"ios", "install", "example.com/notes/cmd/notes"}},
		{"ios-install-pick", &fakeApp{}, []string{"ios", "install", "--yes", "--app", "sync", "example.com/pair"}},
		{"ios-install-pick-needed", &fakeApp{}, []string{"ios", "install", "--yes", "example.com/pair"}},
		{"ios-install-no-device", &fakeApp{failWith: appErrors.New(app.TagIOSNoDevice, "x")}, []string{"ios", "install", "--yes", "example.com/notes"}},
		{"ios-install-developer-mode", &fakeApp{failWith: appErrors.New(app.TagIOSDeveloperModeOff, "x", "device", "Alex’s iPad", "udid", "00008103-000F0E0D0C0B001E")},
			[]string{"ios", "install", "--yes", "example.com/notes"}},
		{"ios-install-no-team", &fakeApp{failWith: appErrors.New(app.TagIOSNoTeam, "x")}, []string{"ios", "install", "--yes", "example.com/notes"}},
		{"ios-list", &fakeApp{}, []string{"ios", "list"}},
		{"ios-list-json", &fakeApp{fixedExpiry: true}, []string{"ios", "list", "--json", "--device", fakePhoneUDID}},
		{"ios-list-empty", &fakeApp{noProgram: true}, []string{"ios", "list"}},
		{"ios-update-check", &fakeApp{}, []string{"ios", "update", "--check", "--device", fakePhoneUDID}},
		{"ios-update", &fakeApp{terminal: true, answers: []string{"y"}}, []string{"ios", "update"}},
		{"ios-remove", &fakeApp{}, []string{"ios", "remove", "notes", "viewer"}},
		{"ios-open", &fakeApp{}, []string{"ios", "open", "notes"}},
		{"ios-open-untrusted", &fakeApp{failWith: appErrors.New("IOSLaunchUntrusted", "x", "id", "io.example.notes", "udid", fakePhoneUDID)}, []string{"ios", "open", "notes"}},
		{"ios-open-expired", &fakeApp{failWith: appErrors.New(app.TagIOSAppExpired, "x", "name", "sync", "expired", "2026-11-26")}, []string{"ios", "open", "sync"}},
		{"ios-team", &fakeApp{}, []string{"ios", "team"}},
		{"ios-team-ambiguous", &fakeApp{failWith: appErrors.New(app.TagIOSTeamAmbiguous, "x", "teams", "ABCDE12345, Q7W3E9R2T5")}, []string{"ios", "team"}},
		{"ios-no-action", &fakeApp{}, []string{"ios"}},
		{"ios-unknown-action", &fakeApp{}, []string{"ios", "flash"}},
		{"ios-wrong-flag", &fakeApp{}, []string{"ios", "team", "--yes"}},
	}
	var proof strings.Builder
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runOver(t, tt.app, tt.args...)
			out := fmt.Sprintf("$ soft %s\n--- exit status %d\n--- standard output\n%s--- standard error\n%s", strings.Join(tt.args, " "), status, stdout, stderr)
			golden(t, "Golden-"+tt.name+".txt", out)
			proof.WriteString(out + "\n")
		})
	}
	golden(t, "ios-proof.txt", proof.String())
}

func TestIOSCallsTheApplication(t *testing.T) {
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"ios", "install", "--yes", "--device", "Alex’s iPhone", "example.com/a", "example.com/b"}, []string{"iosinstall Alex’s iPhone[example.com/a example.com/b]", "close"}},
		{[]string{"ios", "update", "--device=" + fakeSimUDID, "--yes", "notes"}, []string{"iosupdate " + fakeSimUDID + "[notes]", "close"}},
		{[]string{"ios", "update", "--check", "notes"}, []string{"ioscheck [notes]", "close"}},
		{[]string{"ios", "list", "--device", fakePhoneUDID}, []string{"iosapps " + fakePhoneUDID, "close"}},
		{[]string{"ios", "remove", "--device", fakePhoneUDID, "notes"}, []string{"iosremove " + fakePhoneUDID + "[notes]", "close"}},
		{[]string{"ios", "open", "notes", "--device", fakePhoneUDID}, []string{"iosopen " + fakePhoneUDID + "notes", "close"}},
		{[]string{"ios", "team"}, []string{"iosteam", "close"}},
	}
	for _, tt := range tests {
		f := &fakeApp{}
		if _, stderr, status := runOver(t, f, tt.args...); status != 0 {
			t.Errorf("soft %q: status %d\n%s", tt.args, status, stderr)
		}
		if strings.Join(f.calls, "|") != strings.Join(tt.want, "|") {
			t.Errorf("soft %q: calls %q, want %q", tt.args, f.calls, tt.want)
		}
	}
}

func TestIOSUsageErrors(t *testing.T) {
	for args, route := range map[string]string{
		"ios":       "run.SoftIOSActionMissing",
		"ios flash": "run->iosFlags.SoftIOSActionUnknown",
	} {
		f := &fakeApp{}
		err := run(context.Background(), strings.Fields(args), nil, &fakeInput{}, &strings.Builder{}, &strings.Builder{},
			func(context.Context, app.Options) (application, error) { return f, nil })
		errtest.Route(t, err, route)
	}
}
