package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/android/androidtest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
	"github.com/rm4n0s/soft/internal/core/store"
)

// phoneApp is an application with the real Go command over a proxy that holds the fake Android
// tools, a fake SDK, fake phones and a fake keyring of the signing key.
type phoneApp struct {
	a      *App
	proxy  *gotooltest.Proxy
	phones *androidtest.Fake
	keys   *fakeKeyring
	log    string
	iso    storagetest.Isolated
}

// newPhoneApp opens a phoneApp with the phones; env adds variables for the Go command.
func newPhoneApp(t *testing.T, env storage.Env, phones ...androidtest.Phone) phoneApp {
	t.Helper()
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	proxy.AddAndroidTools(t)
	sdkDir, javaDir := androidtest.SDK(t)
	log := filepath.Join(t.TempDir(), "tools.log")
	fake := androidtest.New(phones...)
	keys := &fakeKeyring{}
	full := iso.Env.With(proxy.Env()).With(env).With(storage.Env{
		storage.EnvAndroidSDK: sdkDir, "PATH": iso.Env["PATH"] + string(os.PathListSeparator) + javaDir, gotooltest.EnvToolLog: log,
	})
	a, err := Open(context.Background(), Options{Program: "soft", Env: full, AndroidRunner: fake, SigningKeyring: keys})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return phoneApp{a: a, proxy: proxy, phones: fake, keys: keys, log: log, iso: iso}
}

// notes puts the Glutter application example.com/notes at version into the proxy.
func (p phoneApp) notes(t *testing.T, version string) {
	t.Helper()
	p.proxy.Add(t, "example.com/notes", version, gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, nil))
}

// phoneYes is an AndroidConfirm that says yes and keeps the questions.
type phoneYes struct{ questions []AndroidQuestion }

func (y *phoneYes) confirm(_ context.Context, q AndroidQuestion) (bool, error) {
	y.questions = append(y.questions, q)
	return true, nil
}

// stages collects the stages of an operation, as "<subject> <stage>".
type stages struct{ got []string }

func (s *stages) progress(e Event) {
	if st, ok := e.(Stage); ok {
		s.got = append(s.got, st.Subject+" "+string(st.Stage))
	}
}

func TestAnInstallOnAPhone(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.notes(t, "v1.0.0")
	var y phoneYes
	var st stages
	results, err := p.a.AndroidInstall(ctx, "", []string{"example.com/notes"}, AndroidInstallOptions{Confirm: y.confirm}, st.progress)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Name != "notes" || results[0].AppID != "io.example.notes" || results[0].Label != "Notes" ||
		results[0].After != "v1.0.0" || results[0].Before != "" || results[0].Tool != "glutter-android "+gotooltest.GlutterVersion ||
		!slices.Equal(results[0].Warnings, []string{keyMadeWarning}) {
		t.Fatalf("results %+v", results)
	}
	want := "Soft will build Notes v1.0.0 for Android with glutter-android v1.17.16 (run with go run, from github.com/rm4n0s/glutter at that version), " +
		"sign it with your Android key and install it on Pixel 9 (PIXEL1). It asks for: android.permission.INTERNET."
	if len(y.questions) != 1 || AndroidQuestionWords(y.questions[0]) != want {
		t.Errorf("the question: %+v", y.questions)
	}
	wantStages := []string{"example.com/notes@latest resolving", "notes reading", "notes building", "notes signing", "notes installing", "notes done"}
	if !slices.Equal(st.got, wantStages) {
		t.Errorf("stages %q", st.got)
	}
	if apps := p.phones.Apps("PIXEL1"); !slices.Equal(apps, []string{"io.example.notes"}) {
		t.Errorf("the phone's apps %q", apps)
	}
	key, err := android.ParseSigningKey(p.keys.key)
	if err != nil {
		t.Fatalf("the keyring holds no signing key: %v", err)
	}
	list, err := p.a.AndroidApps(ctx, "PIXEL1")
	if err != nil || len(list) != 1 {
		t.Fatalf("AndroidApps() = %+v, %v", list, err)
	}
	row := list[0]
	if row.Device != "PIXEL1" || row.Model != "Pixel 9" || row.Version != "v1.0.0" || row.Query != "latest" || row.Package != "example.com/notes/cmd/notes" ||
		row.Module != "example.com/notes" || !strings.HasPrefix(row.Toolchain, "go") || row.Tool != "glutter-android v1.17.16" || row.Missing {
		t.Errorf("the phone's list: %+v", row)
	}
	// A second install keeps the key, asks again and replaces the app.
	results, err = p.a.AndroidInstall(ctx, "PIXEL1", []string{"example.com/notes/cmd/notes"}, AndroidInstallOptions{Confirm: y.confirm}, nil)
	if err != nil || results[0].Before != "v1.0.0" || len(results[0].Warnings) != 0 || len(y.questions) != 2 {
		t.Fatalf("the second install: %+v, %v", results, err)
	}
	if again, err := android.ParseSigningKey(p.keys.key); err != nil || again.Digest() != key.Digest() {
		t.Error("the second install made another key")
	}
	if programs, err := p.a.Programs(ctx); err != nil || len(programs) != 0 {
		t.Errorf("an install on a phone installed on the computer: %+v, %v", programs, err)
	}
}

func TestAnInstallOnAPhoneRefusals(t *testing.T) {
	ctx := context.Background()
	no := func(context.Context, AndroidQuestion) (bool, error) { return false, nil }
	tests := []struct {
		name   string
		phones []androidtest.Phone
		device string
		setup  func(p phoneApp)
		opts   AndroidInstallOptions
		route  string
	}{
		{"a no", []androidtest.Phone{androidtest.Pixel("PIXEL1")}, "", nil, AndroidInstallOptions{Confirm: no}, "App.installTarget.AndroidDeclined"},
		{"nothing to ask", []androidtest.Phone{androidtest.Pixel("PIXEL1")}, "", nil, AndroidInstallOptions{}, "App.installTarget.AndroidNotConfirmed"},
		{"an app of somebody else", []androidtest.Phone{androidtest.Pixel("PIXEL1")}, "", func(p phoneApp) { p.phones.SetApps("PIXEL1", "io.example.notes") },
			AndroidInstallOptions{Confirm: no}, "App.installTarget.AndroidAppExists"},
		{"no phone", nil, "", nil, AndroidInstallOptions{Confirm: no}, "choosePhone.AndroidNoPhone"},
		{"two phones", []androidtest.Phone{androidtest.Pixel("PIXEL1"), androidtest.Pixel("PIXEL2")}, "", nil, AndroidInstallOptions{Confirm: no}, "choosePhone.AndroidPhoneAmbiguous"},
		{"a phone that is not there", []androidtest.Phone{androidtest.Pixel("PIXEL1")}, "PIXEL9", nil, AndroidInstallOptions{Confirm: no}, "choosePhone.AndroidPhoneNotConnected"},
		{"an unauthorized phone", []androidtest.Phone{{Serial: "PIXEL1", State: android.StateUnauthorized}}, "", nil, AndroidInstallOptions{Confirm: no}, "choosePhone.AndroidPhoneUnauthorized"},
		{"an offline phone", []androidtest.Phone{{Serial: "PIXEL1", State: android.StateOffline}}, "PIXEL1", nil, AndroidInstallOptions{Confirm: no}, "choosePhone.AndroidPhoneOffline"},
		{"a 32-bit phone", []androidtest.Phone{{Serial: "OLD1", State: android.StateDevice, Model: "Old", Release: "9", SDK: "28", ABIs: []string{"armeabi-v7a", "armeabi"}}}, "", nil,
			AndroidInstallOptions{Confirm: no}, "phoneABI.AndroidABIUnsupported"},
		{"the phone's refusal", []androidtest.Phone{androidtest.Pixel("PIXEL1")}, "", func(p phoneApp) { p.phones.Refuse("io.example.notes", "INSTALL_FAILED_OLDER_SDK") },
			AndroidInstallOptions{Confirm: func(context.Context, AndroidQuestion) (bool, error) { return true, nil }}, "Tool.Install.AndroidInstallRefused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPhoneApp(t, nil, tt.phones...)
			p.notes(t, "v1.0.0")
			if tt.setup != nil {
				tt.setup(p)
			}
			_, err := p.a.AndroidInstall(ctx, tt.device, []string{"example.com/notes"}, tt.opts, nil)
			errtest.Route(t, err, tt.route)
			if list, err := p.a.store.AndroidApps(ctx, "PIXEL1"); err != nil || len(list) != 0 {
				t.Errorf("the phone's list: %+v, %v", list, err)
			}
			if tt.route != "Tool.Install.AndroidInstallRefused" {
				if logged, _ := os.ReadFile(p.log); len(logged) != 0 {
					t.Errorf("something was built: %s", logged)
				}
				if p.keys.key != "" {
					t.Error("a signing key was made for nothing")
				}
			}
		})
	}
	t.Run("a second phone", func(t *testing.T) {
		p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"), androidtest.Pixel("PIXEL2"))
		p.notes(t, "v1.0.0")
		var y phoneYes
		if _, err := p.a.AndroidInstall(ctx, "PIXEL2", []string{"example.com/notes"}, AndroidInstallOptions{Confirm: y.confirm}, nil); err != nil {
			t.Fatal(err)
		}
		if len(p.phones.Apps("PIXEL1")) != 0 || len(p.phones.Apps("PIXEL2")) != 1 || y.questions[0].Serial != "PIXEL2" {
			t.Errorf("apps %q and %q", p.phones.Apps("PIXEL1"), p.phones.Apps("PIXEL2"))
		}
	})
}

func TestPickingForAPhone(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.proxy.Add(t, "example.com/pair", "v1.0.0", gotooltest.GlutterApp("example.com/pair", gotooltest.GlutterVersion, map[string]string{
		"cmd/notes/main.go": "package main\n\nimport _ \"github.com/rm4n0s/glutter/foundation\"\n\nfunc main() {}\n",
		"cmd/sync/main.go":  "package main\n\nimport _ \"github.com/rm4n0s/glutter/foundation\"\n\nfunc main() {}\n",
		"cmd/desk/main.go":  "package main\n\nfunc main() {}\n",
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\nplatforms = [\"android\"]\n" +
			"[[app]]\ncmd = \"./cmd/sync\"\nname = \"Sync\"\nid = \"io.example.sync\"\nplatforms = [\"android\", \"linux\"]\n" +
			"[[app]]\ncmd = \"./cmd/desk\"\nname = \"Desk\"\nid = \"desk\"\n",
	}))
	_, err := p.a.AndroidInstall(ctx, "", []string{"example.com/pair"}, AndroidInstallOptions{}, nil)
	meta := errtest.Route(t, err, "App.androidTargets->App.pickAndroid.AndroidPickNeeded")
	if meta["choices"] != "notes, sync" {
		t.Errorf("metadata %v", meta)
	}
	k := &asked{answer: []int{1}}
	var y phoneYes
	results, err := p.a.AndroidInstall(ctx, "", []string{"example.com/pair"}, AndroidInstallOptions{Pick: k.pick, Confirm: y.confirm}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(k.questions) != 1 || len(k.questions[0].Choices) != 2 || results[0].AppID != "io.example.sync" {
		t.Errorf("questions %+v, results %+v", k.questions, results)
	}
	_, err = p.a.AndroidInstall(ctx, "", []string{"example.com/pair/cmd/desk"}, AndroidInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.androidTargets.AndroidNotSupported")
	_, err = p.a.AndroidInstall(ctx, "", []string{"example.com/pair/..."}, AndroidInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.androidTargets.AndroidPatternRefused")
	_, err = p.a.AndroidInstall(ctx, "", []string{"example.com/gone/cmd/x"}, AndroidInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.androidTargets->resolveModule.AndroidModuleUnknown")
	_, err = p.a.AndroidInstall(ctx, "", nil, AndroidInstallOptions{}, nil)
	errtest.Route(t, err, "App.AndroidInstall.AndroidNoArguments")
	k = &asked{answer: nil}
	_, err = p.a.AndroidInstall(ctx, "", []string{"example.com/pair"}, AndroidInstallOptions{Pick: k.pick, Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.androidTargets->App.pickAndroid.AndroidNothingPicked")
	p.proxy.Add(t, "example.com/desk", "v1.0.0", gotooltest.MainModule("example.com/desk", "desk", "desk", nil))
	_, err = p.a.AndroidInstall(ctx, "", []string{"example.com/desk"}, AndroidInstallOptions{Confirm: y.confirm}, nil)
	errtest.Route(t, err, "App.androidTargets->App.pickAndroid.AndroidNothingToPick")
}

func TestCheckUpdateRemoveAndOpenOnAPhone(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.notes(t, "v1.0.0")
	var y phoneYes
	if _, err := p.a.AndroidInstall(ctx, "", []string{"example.com/notes"}, AndroidInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.a.AndroidOpen(ctx, "", "notes"); err != nil {
		t.Fatal(err)
	}
	if got := p.phones.Launched(); !slices.Equal(got, []string{"PIXEL1 io.example.notes"}) {
		t.Errorf("launched %q", got)
	}
	errtest.Route(t, p.a.AndroidOpen(ctx, "", "viewer"), "App.AndroidOpen->findApps.AndroidAppNotInList")

	// The check needs no phone.
	p.phones.SetPhones()
	p.notes(t, "v1.1.0")
	checks, err := p.a.AndroidCheck(ctx, "PIXEL1", nil, nil)
	if err != nil || len(checks) != 1 || checks[0].State != Outdated || checks[0].Available != "v1.1.0" {
		t.Fatalf("AndroidCheck() = %+v, %v", checks, err)
	}
	if list, err := p.a.AndroidApps(ctx, "PIXEL1"); err != nil || list[0].AvailableVersion != "v1.1.0" || list[0].Missing {
		t.Errorf("the check was not recorded: %+v, %v", list, err)
	}
	_, err = p.a.AndroidCheck(ctx, "", nil, nil)
	errtest.Route(t, err, "choosePhone.AndroidNoPhone")
	_, err = p.a.AndroidCheck(ctx, "PIXEL1", []string{"viewer"}, nil)
	errtest.Route(t, err, "App.AndroidCheck->findApps.AndroidAppNotInList")

	p.phones.SetPhones(androidtest.Pixel("PIXEL1"))
	first, err := p.a.AndroidApps(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	results, err := p.a.AndroidUpdate(ctx, "", nil, y.confirm, nil)
	if err != nil || len(results) != 1 || !results[0].Updated || results[0].Before != "v1.0.0" || results[0].After != "v1.1.0" || results[0].State != Outdated {
		t.Fatalf("AndroidUpdate() = %+v, %v", results, err)
	}
	list, err := p.a.AndroidApps(ctx, "")
	if err != nil || list[0].Version != "v1.1.0" || list[0].AvailableVersion != "" || !list[0].InstalledAt.Equal(first[0].InstalledAt) || len(y.questions) != 2 {
		t.Errorf("after the update: %+v, %v", list, err)
	}
	if results, err := p.a.AndroidUpdate(ctx, "", nil, y.confirm, nil); err != nil || results[0].Updated || results[0].State != UpToDate || len(y.questions) != 2 {
		t.Errorf("an update of nothing: %+v, %v", results, err)
	}

	// An app its owner removed on the phone is missing; an update installs it again.
	p.phones.Forget("PIXEL1", "io.example.notes")
	if list, err := p.a.AndroidApps(ctx, ""); err != nil || !list[0].Missing {
		t.Errorf("a missing app: %+v, %v", list, err)
	}
	if results, err := p.a.AndroidUpdate(ctx, "", []string{"io.example.notes"}, y.confirm, nil); err != nil || results[0].State != Missing || !results[0].Updated {
		t.Errorf("the update of a missing app: %+v, %v", results, err)
	}

	removed, err := p.a.AndroidRemove(ctx, "", []string{"notes"}, nil)
	if err != nil || !slices.Equal(removed, []string{"notes"}) || len(p.phones.Apps("PIXEL1")) != 0 {
		t.Errorf("AndroidRemove() = %q, %v; the phone has %q", removed, err, p.phones.Apps("PIXEL1"))
	}
	if list, err := p.a.AndroidApps(ctx, ""); err != nil || len(list) != 0 {
		t.Errorf("the list after the removal: %+v, %v", list, err)
	}
	_, err = p.a.AndroidRemove(ctx, "", nil, nil)
	errtest.Route(t, err, "App.AndroidRemove.AndroidRemoveNoNames")
	_, err = p.a.AndroidRemove(ctx, "", []string{"notes"}, nil)
	errtest.Route(t, err, "App.AndroidRemove->findApps.AndroidAppNotInList")
}

func TestRemovingAnAppAlreadyGone(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.notes(t, "v1.0.0")
	var y phoneYes
	if _, err := p.a.AndroidInstall(ctx, "", []string{"example.com/notes"}, AndroidInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	p.phones.Forget("PIXEL1", "io.example.notes")
	if removed, err := p.a.AndroidRemove(ctx, "", []string{"notes"}, nil); err != nil || len(removed) != 1 {
		t.Errorf("AndroidRemove() = %q, %v", removed, err)
	}
	for _, c := range p.phones.Calls() {
		if strings.Contains(c, "uninstall") {
			t.Errorf("an app that is gone was uninstalled: %q", c)
		}
	}
}

func TestChoosePhoneAndFindApps(t *testing.T) {
	pixel := android.Phone{Serial: "A", State: android.StateDevice, ABIs: []string{android.ABIx8664}}
	off := android.Phone{Serial: "B", State: android.StateOffline}
	if p, err := choosePhone([]android.Phone{off, pixel}, ""); err != nil || p.Serial != "A" {
		t.Errorf("choosePhone = %+v, %v", p, err)
	}
	if abi, err := phoneABI(pixel); abi != android.ABIx8664 || err != nil {
		t.Errorf("phoneABI = %s, %v", abi, err)
	}
	_, err := choosePhone([]android.Phone{off}, "")
	errtest.Route(t, err, "choosePhone.AndroidPhoneOffline")
	list := []store.AndroidApp{{Name: "notes", AppID: "io.a.notes"}, {Name: "notes", AppID: "io.b.notes"}, {Name: "sync", AppID: "io.a.sync"}}
	_, err = findApps(list, []string{"notes"})
	meta := errtest.Route(t, err, "findApps.AndroidNameAmbiguous")
	if meta["ids"] != "io.a.notes, io.b.notes" {
		t.Errorf("metadata %v", meta)
	}
	if apps, err := findApps(list, []string{"io.b.notes", "sync", "sync"}); err != nil || len(apps) != 2 || apps[0].AppID != "io.b.notes" {
		t.Errorf("findApps = %+v, %v", apps, err)
	}
}

func TestTheSigningKey(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil)
	if ok, err := p.a.SigningKeyStatus(ctx); ok || err != nil {
		t.Fatalf("SigningKeyStatus() = %v, %v", ok, err)
	}
	file := filepath.Join(t.TempDir(), "key.pem")
	if appErr, ok := errors.FromError(p.a.ExportSigningKey(ctx, file)); !ok || appErr.Tag != keyring.TagKeyMissing {
		t.Errorf("an export without a key: %v", appErr)
	}
	key := newKey(t)
	if err := os.WriteFile(file, []byte(key.PEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.a.ImportSigningKey(ctx, file, false); err != nil {
		t.Fatal(err)
	}
	if ok, err := p.a.SigningKeyStatus(ctx); !ok || err != nil {
		t.Fatalf("SigningKeyStatus() after the import = %v, %v", ok, err)
	}
	other := newKey(t)
	otherFile := filepath.Join(t.TempDir(), "other.pem")
	if err := os.WriteFile(otherFile, []byte(other.PEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, p.a.ImportSigningKey(ctx, otherFile, false), "App.ImportSigningKey.SigningKeyExists")
	if stored, _ := android.ParseSigningKey(p.keys.key); stored.Digest() != key.Digest() {
		t.Error("a refused import replaced the key")
	}
	if err := p.a.ImportSigningKey(ctx, otherFile, true); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "export.pem")
	if err := p.a.ExportSigningKey(ctx, out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	data, _ := os.ReadFile(out)
	if err != nil || info.Mode().Perm() != 0o600 || string(data) != other.PEM() {
		t.Errorf("the export: %v, %v", info.Mode(), err)
	}
	errtest.Route(t, p.a.ExportSigningKey(ctx, out), "App.ExportSigningKey.SigningKeyFileExists")
	errtest.Route(t, p.a.ExportSigningKey(ctx, filepath.Join(t.TempDir(), "missing", "key.pem")), "App.ExportSigningKey.SigningKeyExportFailed")
	errtest.Route(t, p.a.ExportSigningKey(ctx, "key.pem"), "App.ExportSigningKey.SigningKeyExportPathInvalid")
	errtest.Route(t, p.a.ImportSigningKey(ctx, "key.pem", false), "App.ImportSigningKey.SigningKeyImportPathInvalid")
	notAKey := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(notAKey, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, p.a.ImportSigningKey(ctx, notAKey, true), "App.ImportSigningKey->ParseSigningKey.SigningKeyTextLeftOver")
	logged, err := os.ReadFile(p.iso.Dirs.LogFile())
	if err != nil || strings.Contains(string(logged), "PRIVATE KEY") || strings.Contains(string(logged), strings.Split(other.PEM(), "\n")[1]) {
		t.Errorf("the log holds the key, or cannot be read: %v", err)
	}
}

func TestTheAndroidSDKIsChecked(t *testing.T) {
	iso := storagetest.Isolate(t)
	// A PATH of its own: the machine's PATH may have a java.
	a, err := Open(context.Background(), Options{Program: "soft", Env: iso.Env.With(storage.Env{storage.EnvAndroidSDK: t.TempDir(), "PATH": t.TempDir()}),
		AndroidRunner: androidtest.New()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	_, err = a.AndroidPhones(context.Background())
	errtest.Route(t, err, "App.AndroidPhones->App.findAndroidSDK->SDK.Check.AndroidSDKMissing")
	_, err = a.AndroidInstall(context.Background(), "", []string{"example.com/notes"}, AndroidInstallOptions{}, nil)
	meta := errtest.Route(t, err, "App.AndroidInstall->App.startRun->App.connectedPhone->App.findAndroidSDK->SDK.Check.AndroidSDKMissing")
	if meta["missing"] != "adb, zipalign and apksigner, the NDK, java" {
		t.Errorf("metadata %v", meta)
	}
	b, err := Open(context.Background(), Options{Program: "soft", Env: iso.Env.With(storage.Env{storage.EnvAndroidSDK: "relative"})})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	_, err = b.AndroidPhones(context.Background())
	errtest.Route(t, err, "App.findAndroidSDK->SDKDir.AndroidSDKDirNotAbsolute")
}

func TestAPickOfAnotherPackage(t *testing.T) {
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.proxy.Add(t, "example.com/pair", "v1.0.0", gotooltest.GlutterApp("example.com/pair", gotooltest.GlutterVersion, map[string]string{
		"cmd/sync/main.go": "package main\n\nfunc main() {}\n",
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\nplatforms = [\"android\"]\n" +
			"[[app]]\ncmd = \"./cmd/sync\"\nname = \"Sync\"\nid = \"io.example.sync\"\nplatforms = [\"android\"]\n",
	}))
	evil := func(context.Context, PickQuestion) ([]string, error) {
		return []string{"example.com/pair/cmd/evil"}, nil
	}
	_, err := p.a.AndroidInstall(context.Background(), "", []string{"example.com/pair"}, AndroidInstallOptions{Pick: evil}, nil)
	errtest.Route(t, err, "App.androidTargets->App.pickAndroid.AndroidPickInvalid")
}

func TestAnUpdateWhoseAppIsGone(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.notes(t, "v1.0.0")
	var y phoneYes
	if _, err := p.a.AndroidInstall(ctx, "", []string{"example.com/notes"}, AndroidInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	p.proxy.Add(t, "example.com/notes", "v1.1.0", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\n",
	}))
	results, err := p.a.AndroidUpdate(ctx, "", nil, y.confirm, nil)
	errtest.Route(t, err, "App.AndroidUpdate->App.updateApp.AndroidUpdateGone")
	if len(results) != 1 || results[0].Updated || results[0].Err == nil || len(y.questions) != 1 {
		t.Errorf("results %+v", results)
	}
}

// TestSomebodyElsesAppIsNeverTouched checks that an app on the phone that Soft's list does not
// hold is neither removed, updated nor started, by its name or by its ID, and that Soft's own
// list is the only thing an operation reads to find an app (docs/SPEC.md §17, §21.4).
func TestSomebodyElsesAppIsNeverTouched(t *testing.T) {
	ctx := context.Background()
	p := newPhoneApp(t, nil, androidtest.Pixel("PIXEL1"))
	p.notes(t, "v1.0.0")
	var y phoneYes
	if _, err := p.a.AndroidInstall(ctx, "", []string{"example.com/notes"}, AndroidInstallOptions{Confirm: y.confirm}, nil); err != nil {
		t.Fatal(err)
	}
	p.phones.SetApps("PIXEL1", append(p.phones.Apps("PIXEL1"), "com.bank.app")...)
	before := len(p.phones.Calls())
	for _, name := range []string{"com.bank.app", "app", "bank"} {
		_, err := p.a.AndroidRemove(ctx, "", []string{name}, nil)
		errtest.Route(t, err, "App.AndroidRemove->findApps.AndroidAppNotInList")
		_, err = p.a.AndroidUpdate(ctx, "", []string{name}, y.confirm, nil)
		errtest.Route(t, err, "findApps.AndroidAppNotInList")
		errtest.Route(t, p.a.AndroidOpen(ctx, "", name), "App.AndroidOpen->findApps.AndroidAppNotInList")
		_, err = p.a.AndroidCheck(ctx, "", []string{name}, nil)
		errtest.Route(t, err, "App.AndroidCheck->findApps.AndroidAppNotInList")
	}
	for _, c := range p.phones.Calls()[before:] {
		if strings.Contains(c, "com.bank.app") || strings.Contains(c, "uninstall") || strings.Contains(c, "install ") || strings.Contains(c, "monkey") {
			t.Errorf("somebody else's app was touched: %q", c)
		}
	}
	if !slices.Contains(p.phones.Apps("PIXEL1"), "com.bank.app") {
		t.Error("somebody else's app is gone from the phone")
	}
	// Removing every app of the list leaves the other app on the phone.
	if _, err := p.a.AndroidRemove(ctx, "", []string{"notes"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := p.phones.Apps("PIXEL1"); !slices.Equal(got, []string{"com.bank.app"}) {
		t.Errorf("the phone has %q", got)
	}
}
