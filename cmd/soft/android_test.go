package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	appErrors "github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/store"
)

// fakePhones are the phones the fake application sees: one ready, one that did not allow the
// computer yet, and an old one.
var fakePhones = []android.Phone{
	{Serial: "PIXEL1", State: android.StateDevice, Model: "Pixel 9", Release: "15", API: 35, ABIs: []string{"arm64-v8a"}},
	{Serial: "R58M123", State: android.StateUnauthorized},
	{Serial: "OLD1", State: android.StateDevice, Model: "Old \x1b[2Jphone", Release: "9", API: 28, ABIs: []string{"armeabi-v7a"}},
}

// fakeAndroidApps is the list of the phone PIXEL1: one app with an update, one missing.
func fakeAndroidApps() []app.AndroidApp {
	row := func(id, name, version, available string) store.AndroidApp {
		return store.AndroidApp{Device: "PIXEL1", AppID: id, Name: name, Label: strings.ToUpper(name[:1]) + name[1:], Model: "Pixel 9",
			Package: "example.com/" + name + "/cmd/" + name, Module: "example.com/" + name, Version: version, Query: "latest", Toolchain: "go1.27.4",
			Tool: "glutter-android v1.17.16", InstalledAt: when, UpdatedAt: when, AvailableVersion: available, CheckedAt: when}
	}
	return []app.AndroidApp{{AndroidApp: row("io.example.notes", "notes", "v1.0.0", "v1.1.0")}, {AndroidApp: row("io.example.viewer", "viewer", "v2.0.0", ""), Missing: true}}
}

func (f *fakeApp) AndroidPhones(context.Context) ([]android.Phone, error) {
	f.record("androidphones")
	if f.noProgram {
		return nil, f.failWith
	}
	return fakePhones, f.failWith
}

func (f *fakeApp) AndroidApps(_ context.Context, device string) ([]app.AndroidApp, error) {
	f.record("androidapps", device)
	if f.noProgram {
		return nil, f.failWith
	}
	return fakeAndroidApps(), f.failWith
}

// pair is the question of picking from the module example.com/pair, for a phone.
var pair = app.PickQuestion{Module: "example.com/pair", Version: "v1.0.0", Choices: []app.Choice{
	{Package: "example.com/pair/cmd/notes", Program: "notes", App: "Notes", ID: "io.example.notes"},
	{Package: "example.com/pair/cmd/sync", Program: "sync", App: "Sync", ID: "io.example.sync"},
}}

func (f *fakeApp) AndroidInstall(ctx context.Context, device string, args []string, opts app.AndroidInstallOptions, _ app.Progress) ([]app.AndroidResult, error) {
	f.record("androidinstall", device, args)
	if f.failWith != nil {
		return nil, f.failWith
	}
	packages := args
	if args[0] == pair.Module {
		if opts.Pick == nil {
			return nil, appErrors.New(app.TagAndroidPickNeeded, "x", "module", pair.Module, "choices", "notes, sync")
		}
		var err error
		if packages, err = opts.Pick(ctx, pair); err != nil {
			return nil, err
		}
	}
	var results []app.AndroidResult
	for i, p := range packages {
		name := p[strings.LastIndex(p, "/")+1:]
		res := app.AndroidResult{Name: name, AppID: "io.example." + name, Label: name, After: "v1.0.0", Tool: "glutter-android v1.17.16", Phone: "Pixel 9"}
		if opts.Confirm == nil {
			return results, appErrors.New(app.TagAndroidNotConfirmed, "x", "app", name)
		}
		ok, err := opts.Confirm(ctx, app.AndroidQuestion{App: name, Version: "v1.0.0", Tool: "glutter-android", ToolModule: "github.com/rm4n0s/glutter",
			ToolVersion: "v1.17.16", Phone: "Pixel 9", Serial: "PIXEL1", Permissions: []string{"android.permission.INTERNET"}})
		if err != nil {
			return results, err
		}
		if !ok {
			results = append(results, res)
			return results, appErrors.New(app.TagAndroidDeclined, "x", "app", name)
		}
		res.Updated = true
		if i == 0 {
			res.Warnings = []string{"Soft made your Android signing key and stored it in the keyring. Back it up with: soft android key export <file>. Without it, the apps cannot be updated."}
		}
		results = append(results, res)
	}
	return results, nil
}

func (f *fakeApp) AndroidCheck(_ context.Context, device string, names []string, _ app.Progress) ([]app.CheckResult, error) {
	f.record("androidcheck", device, names)
	return []app.CheckResult{{Name: "notes", Installed: "v1.0.0", Available: "v1.1.0", State: app.Outdated},
		{Name: "viewer", Installed: "v2.0.0", Available: "v2.0.0", State: app.Missing}}, f.failWith
}

func (f *fakeApp) AndroidUpdate(ctx context.Context, device string, names []string, confirm app.AndroidConfirm, _ app.Progress) ([]app.AndroidResult, error) {
	f.record("androidupdate", device, names)
	if confirm == nil {
		return nil, appErrors.New(app.TagAndroidNotConfirmed, "x", "app", "notes")
	}
	if _, err := confirm(ctx, app.AndroidQuestion{App: "Notes", Version: "v1.1.0", Tool: "glutter-android", ToolModule: "github.com/rm4n0s/glutter", ToolVersion: "v1.17.16", Phone: "Pixel 9", Serial: "PIXEL1"}); err != nil {
		return nil, err
	}
	return []app.AndroidResult{
		{Name: "notes", Before: "v1.0.0", After: "v1.1.0", State: app.Outdated, Updated: true, Phone: "Pixel 9"},
		{Name: "viewer", Before: "v2.0.0", After: "v2.0.0", State: app.Missing, Updated: true, Phone: "Pixel 9"},
		{Name: "pinned", Before: "v0.1.0", After: "v0.1.0", State: app.Pinned, Phone: "Pixel 9"},
	}, f.failWith
}

func (f *fakeApp) AndroidRemove(_ context.Context, device string, names []string, _ app.Progress) ([]string, error) {
	f.record("androidremove", device, names)
	return names, f.failWith
}

func (f *fakeApp) AndroidOpen(_ context.Context, device, name string) error {
	f.record("androidopen", device, name)
	return f.failWith
}

func (f *fakeApp) SigningKeyStatus(context.Context) (bool, error) {
	f.record("signingstatus")
	return f.keyStored, f.failWith
}

func (f *fakeApp) ExportSigningKey(_ context.Context, path string) error {
	f.record("signingexport", path)
	return f.failWith
}

func (f *fakeApp) ImportSigningKey(_ context.Context, path string, replace bool) error {
	f.record("signingimport", path, replace)
	return f.failWith
}

func TestAndroidGolden(t *testing.T) {
	tests := []struct {
		name string
		app  *fakeApp
		args []string
	}{
		{"android-devices", &fakeApp{}, []string{"android", "devices"}},
		{"android-devices-none", &fakeApp{noProgram: true}, []string{"android", "devices"}},
		{"android-devices-no-sdk", &fakeApp{failWith: appErrors.New("AndroidSDKMissing", "x", "dir", "/home/someone/Android/Sdk", "missing", "adb", "packages", "platform-tools")}, []string{"android", "devices"}},
		{"android-install", &fakeApp{terminal: true, answers: []string{"y"}}, []string{"android", "install", "example.com/notes/cmd/notes"}},
		{"android-install-yes", &fakeApp{}, []string{"android", "install", "--yes", "--device", "PIXEL1", "example.com/notes/cmd/notes"}},
		{"android-install-declined", &fakeApp{terminal: true, answers: []string{"n"}}, []string{"android", "install", "example.com/notes/cmd/notes"}},
		{"android-install-no-terminal", &fakeApp{}, []string{"android", "install", "example.com/notes/cmd/notes"}},
		{"android-install-pick", &fakeApp{}, []string{"android", "install", "--yes", "--app", "sync", "example.com/pair"}},
		{"android-install-pick-needed", &fakeApp{}, []string{"android", "install", "--yes", "example.com/pair"}},
		{"android-install-no-phone", &fakeApp{failWith: appErrors.New(app.TagAndroidNoPhone, "x")}, []string{"android", "install", "--yes", "example.com/notes"}},
		{"android-list", &fakeApp{}, []string{"android", "list"}},
		{"android-list-json", &fakeApp{}, []string{"android", "list", "--json", "--device", "PIXEL1"}},
		{"android-list-empty", &fakeApp{noProgram: true}, []string{"android", "list"}},
		{"android-update-check", &fakeApp{}, []string{"android", "update", "--check", "--device", "PIXEL1"}},
		{"android-update", &fakeApp{}, []string{"android", "update", "--yes"}},
		{"android-remove", &fakeApp{}, []string{"android", "remove", "notes", "viewer"}},
		{"android-open", &fakeApp{}, []string{"android", "open", "notes"}},
		{"android-key", &fakeApp{keyStored: true}, []string{"android", "key"}},
		{"android-key-none", &fakeApp{}, []string{"android", "key"}},
		{"android-key-export", &fakeApp{}, []string{"android", "key", "export", "/backup/soft-key.pem"}},
		{"android-key-export-exists", &fakeApp{failWith: appErrors.New(app.TagSigningKeyFileExists, "x", "path", "/backup/soft-key.pem")}, []string{"android", "key", "export", "/backup/soft-key.pem"}},
		{"android-key-import", &fakeApp{}, []string{"android", "key", "import", "/backup/soft-key.pem"}},
		{"android-key-import-exists", &fakeApp{failWith: appErrors.New(app.TagSigningKeyExists, "x")}, []string{"android", "key", "import", "/backup/soft-key.pem"}},
		{"android-key-replace", &fakeApp{keyStored: true, terminal: true, answers: []string{"y"}}, []string{"android", "key", "import", "--replace", "/backup/soft-key.pem"}},
		{"android-key-replace-kept", &fakeApp{keyStored: true, terminal: true, answers: []string{"n"}}, []string{"android", "key", "import", "--replace", "/backup/soft-key.pem"}},
		{"android-key-replace-no-terminal", &fakeApp{keyStored: true}, []string{"android", "key", "import", "--replace", "/backup/soft-key.pem"}},
		{"android-key-unknown", &fakeApp{}, []string{"android", "key", "show", "x"}},
		{"android-no-action", &fakeApp{}, []string{"android"}},
		{"android-unknown-action", &fakeApp{}, []string{"android", "flash"}},
		{"android-wrong-flag", &fakeApp{}, []string{"android", "devices", "--yes"}},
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
	golden(t, "android-proof.txt", proof.String())
}

func TestAndroidCallsTheApplication(t *testing.T) {
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"android", "install", "--yes", "--device", "PIXEL1", "example.com/a", "example.com/b"}, []string{"androidinstall PIXEL1[example.com/a example.com/b]", "close"}},
		{[]string{"android", "update", "--device=PIXEL2", "--yes", "notes"}, []string{"androidupdate PIXEL2[notes]", "close"}},
		{[]string{"android", "update", "--check", "notes"}, []string{"androidcheck [notes]", "close"}},
		{[]string{"android", "list", "--device", "PIXEL1"}, []string{"androidapps PIXEL1", "close"}},
		{[]string{"android", "remove", "--device", "PIXEL1", "notes"}, []string{"androidremove PIXEL1[notes]", "close"}},
		{[]string{"android", "open", "notes", "--device", "PIXEL1"}, []string{"androidopen PIXEL1notes", "close"}},
		{[]string{"android", "key", "import", "--replace", "--yes", "/k.pem"}, []string{"signingimport /k.pemtrue", "close"}},
	}
	for _, tt := range tests {
		f := &fakeApp{keyStored: true}
		if _, stderr, status := runOver(t, f, tt.args...); status != 0 {
			t.Errorf("soft %q: status %d\n%s", tt.args, status, stderr)
		}
		if strings.Join(f.calls, "|") != strings.Join(tt.want, "|") {
			t.Errorf("soft %q: calls %q, want %q", tt.args, f.calls, tt.want)
		}
	}
}

func TestAndroidUsageErrors(t *testing.T) {
	for args, route := range map[string]string{
		"android":                             "run.SoftAndroidActionMissing",
		"android flash":                       "run->androidFlags.SoftAndroidActionUnknown",
		"android key show x":                  "cli.androidKey.SoftAndroidKeyActionUnknown",
		"android key import --replace /k.pem": "cli.androidKey.SoftAndroidReplaceNotConfirmed",
	} {
		f := &fakeApp{keyStored: true}
		err := run(context.Background(), strings.Fields(args), nil, &fakeInput{}, &strings.Builder{}, &strings.Builder{},
			func(context.Context, app.Options) (application, error) { return f, nil })
		errtest.Route(t, err, route)
	}
}
