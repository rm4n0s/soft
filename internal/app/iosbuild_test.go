package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/ios/iostest"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// The made-up devices and team of the iOS tests.
const (
	testPhoneUDID = "00008101-000A1B2C3D4E001E"
	testSimUDID   = "79F7118A-DDFC-4488-92A0-85E67937C472"
	testTeam      = "ABCDE12345"
)

// iosNow is the time of the iOS tests: the fake's profiles end seven days later.
var iosNow = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// testPhone and testSim are the device and the Simulator of the tests.
var (
	testPhone = ios.Device{UDID: testPhoneUDID, Name: "Alex’s iPhone", Model: "iPhone 12", OSVersion: "18.7.3", State: ios.StateAvailable}
	testSim   = ios.Device{UDID: testSimUDID, Name: "iPhone 17", Model: "iPhone 17", OSVersion: "27.2", State: ios.StateBooted, Simulator: true}
)

// iosFixture is an application module downloaded by the real Go command, with the fake
// glutter-ios in its proxy and a fake Xcode.
type iosFixture struct {
	a     *App
	tool  GoTool
	dir   string
	app   manifest.App
	xcode *iostest.Fake
	// log is the file the fake tools record their runs in.
	log string
	iso storagetest.Isolated
}

// newIOSFixture puts the module of files into a proxy with the fake tools, opens an application
// whose Go command has the variables of env, downloads the module and reads its first
// application.
func newIOSFixture(t *testing.T, files map[string]string, env storage.Env) iosFixture {
	t.Helper()
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	proxy.AddAndroidTools(t)
	proxy.Add(t, "example.com/notes", "v1.4.2", files)
	log := filepath.Join(t.TempDir(), "tools.log")
	a, err := Open(context.Background(), Options{Program: "soft", Env: iso.Env.With(proxy.Env()).With(env).With(storage.Env{gotooltest.EnvToolLog: log})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	tool, err := a.goTool(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	dir, err := tool.Download(context.Background(), "example.com/notes", "v1.4.2", nil)
	if err != nil {
		t.Fatal(err)
	}
	apps, _, _, err := manifest.Read(context.Background(), dir, "example.com/notes")
	if err != nil || len(apps) == 0 {
		t.Fatalf("the fixture's applications: %v, %v", apps, err)
	}
	xcode := iostest.New([]iostest.Device{iostest.IPhone(testPhoneUDID, "Alex’s iPhone")}, iostest.Sim(testSimUDID, "iPhone 17"))
	return iosFixture{a: a, tool: tool, dir: dir, app: apps[0], xcode: xcode, log: log, iso: iso}
}

// build chooses the fixture's tool and builds its application for the device, giving the
// bundle to use; it returns the stages and the warnings.
func (f iosFixture) build(ctx context.Context, t *testing.T, d ios.Device, use func(string, ios.Profile) error) ([]StageName, []string, error) {
	t.Helper()
	mf, err := f.tool.ModFile(ctx, f.dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	it, err := chooseIOSTool(mf)
	if err != nil {
		return nil, nil, err
	}
	var stages []StageName
	b := iosBuild{module: "example.com/notes", dir: f.dir, version: "v1.4.2", app: f.app, tool: it, device: d, team: testTeam,
		stage: func(s StageName) { stages = append(stages, s) }}
	warnings, err := f.a.buildIOS(ctx, f.tool, ios.Tool{Runner: f.xcode, WorkDir: t.TempDir()}, b, iosNow, nil, use)
	return stages, warnings, err
}

// loggedLine returns the one line the fake tools logged, and the work folder it names.
func (f iosFixture) loggedLine(t *testing.T) (line, work string) {
	t.Helper()
	logged, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatal(err)
	}
	line = strings.TrimSpace(string(logged))
	return line, strings.TrimSuffix(strings.Fields(line)[1][len("dir="):], "/module")
}

// noIOSWorkLeft fails the test when a work folder of an iOS build is left in the state folder.
func noIOSWorkLeft(t *testing.T, f iosFixture) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(f.iso.Dirs.State, "ios-build-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("a build left %q, %v", left, err)
	}
}

// bundleText returns the Info.plist and the signature of a bundle the fake glutter-ios wrote.
func bundleText(t *testing.T, bundle string) (plist, signed string) {
	t.Helper()
	p, err := os.ReadFile(filepath.Join(bundle, "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := os.ReadFile(filepath.Join(bundle, "signed"))
	if err != nil {
		t.Fatal(err)
	}
	return string(p), strings.TrimSpace(string(s))
}

func TestAnIOSBuildForTheSimulator(t *testing.T) {
	f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
	var plist, signed, bundle string
	var profile ios.Profile
	stages, warnings, err := f.build(context.Background(), t, testSim, func(b string, p ios.Profile) error {
		bundle, profile = b, p
		plist, signed = bundleText(t, b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	line, work := f.loggedLine(t)
	want := "glutter-ios dir=" + work + "/module build -o=" + work + "/app/Notes.app -id=io.example.notes -name=Notes -version=1.4.2 -icon=" +
		work + "/icon.png -sim ./cmd/notes"
	if line != want || filepath.Dir(work) != f.iso.Dirs.State {
		t.Errorf("the tool ran as\n%s\nwant\n%s", line, want)
	}
	if bundle != work+"/app/Notes.app" || signed != "ad hoc" || !strings.Contains(plist, "<string>io.example.notes</string>") ||
		!strings.Contains(plist, "<string>1.4.2</string>") || !profile.Expires.IsZero() {
		t.Errorf("the bundle %s: %s, %s, %+v", bundle, plist, signed, profile)
	}
	if !slices.Equal(stages, []StageName{Building}) || len(warnings) != 0 || len(f.xcode.Calls()) != 0 {
		t.Errorf("stages %q, warnings %q, calls %q", stages, warnings, f.xcode.Calls())
	}
	noIOSWorkLeft(t, f)
}

func TestAnIOSBuildForADevice(t *testing.T) {
	f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
	var signed string
	var profile ios.Profile
	stages, _, err := f.build(context.Background(), t, testPhone, func(b string, p ios.Profile) error {
		profile = p
		_, signed = bundleText(t, b)
		if files := mustGlob(t, filepath.Join(filepath.Dir(filepath.Dir(b)), "stub", "*")); len(files) != 2 {
			t.Errorf("the stub project holds %q", files)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	line, work := f.loggedLine(t)
	want := "glutter-ios dir=" + work + "/module build -o=" + work + "/app/Notes.app -id=io.example.notes -name=Notes -version=1.4.2 -icon=" +
		work + "/icon.png -team=" + testTeam + " -profile=" + work + "/profile.mobileprovision ./cmd/notes"
	if line != want {
		t.Errorf("the tool ran as\n%s\nwant\n%s", line, want)
	}
	if !strings.HasPrefix(signed, "team "+testTeam+", a profile of ") || !profile.Expires.Equal(iostest.ProfileEnd) ||
		profile.AppID != testTeam+".io.example.notes" {
		t.Errorf("signed %q, profile %+v", signed, profile)
	}
	calls := f.xcode.Calls()
	if len(calls) != 2 || !strings.HasPrefix(calls[0], "xcrun xcodebuild -project Stub.xcodeproj -scheme Stub -configuration Release -destination id="+testPhoneUDID+
		" -derivedDataPath "+work+"/xcode ") || calls[1] != "security cms -D -i "+work+"/profile.mobileprovision" {
		t.Errorf("calls %q", calls)
	}
	if !slices.Equal(stages, []StageName{Signing, Building}) {
		t.Errorf("stages %q", stages)
	}
	noIOSWorkLeft(t, f)
}

// mustGlob returns the paths that match pattern.
func mustGlob(t *testing.T, pattern string) []string {
	t.Helper()
	paths, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestAnIOSAppWithoutABigIcon(t *testing.T) {
	f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\nicon = \"packaging/notes-64.png\"\nplatforms = [\"ios\"]\n",
	}), nil)
	_, warnings, err := f.build(context.Background(), t, testSim, func(string, ios.Profile) error { return nil })
	if err != nil || !slices.Equal(warnings, []string{"Notes has no square PNG icon of 167 pixels or more; the app gets Glutter's own icon."}) {
		t.Errorf("warnings %q, %v", warnings, err)
	}
	if line, _ := f.loggedLine(t); strings.Contains(line, "-icon") {
		t.Errorf("the tool ran as %s", line)
	}
}

// A name of the module's soft.toml that looks like a flag reaches glutter-ios as the value of
// -name, never as a flag of its own (docs/SPEC.md §17).
func TestAnIOSAppWhoseNameIsAFlag(t *testing.T) {
	f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"-sim\"\nid = \"io.example.notes\"\nicon = \"packaging/notes-180.png\"\nplatforms = [\"ios\"]\n",
	}), nil)
	var plist, signed string
	_, _, err := f.build(context.Background(), t, testPhone, func(b string, _ ios.Profile) error {
		plist, signed = bundleText(t, b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	line, work := f.loggedLine(t)
	if !strings.Contains(line, " -o="+work+"/app/-sim.app -id=io.example.notes -name=-sim -version=1.4.2 ") || strings.Contains(line, " -sim ") {
		t.Errorf("the tool ran as %s", line)
	}
	if !strings.Contains(plist, "<key>CFBundleName</key><string>-sim</string>") || !strings.HasPrefix(signed, "team "+testTeam) {
		t.Errorf("the app holds %q, signed %q", plist, signed)
	}
}

func TestTheIOSWorkFolderIsRemoved(t *testing.T) {
	use := func(string, ios.Profile) error { return nil }
	t.Run("the tool fails", func(t *testing.T) {
		f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), storage.Env{gotooltest.EnvToolFail: "1"})
		_, _, err := f.build(context.Background(), t, testSim, use)
		errtest.Route(t, err, "App.buildIOS->Tool.RunTool.GoRunToolFailed")
		noIOSWorkLeft(t, f)
	})
	t.Run("the tool writes no app", func(t *testing.T) {
		f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), storage.Env{gotooltest.EnvToolNoApp: "1"})
		_, _, err := f.build(context.Background(), t, testSim, use)
		errtest.Route(t, err, "App.buildIOS.IOSBuildNoApp")
		noIOSWorkLeft(t, f)
	})
	t.Run("cancelled", func(t *testing.T) {
		f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), storage.Env{gotooltest.EnvToolSleep: "1"})
		mf, err := f.tool.ModFile(context.Background(), f.dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		it, err := chooseIOSTool(mf)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		b := iosBuild{module: "example.com/notes", dir: f.dir, version: "v1.4.2", app: f.app, tool: it, device: testSim}
		_, err = f.a.buildIOS(ctx, f.tool, ios.Tool{Runner: f.xcode, WorkDir: t.TempDir()}, b, iosNow, nil, use)
		errtest.Route(t, err, "App.buildIOS->Tool.RunTool.GoRunToolCancelled")
		noIOSWorkLeft(t, f)
	})
	t.Run("provisioning fails", func(t *testing.T) {
		f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
		f.xcode.Fail("xcodebuild", "error: No Accounts: Add a new account in Accounts settings.", 65, "")
		_, _, err := f.build(context.Background(), t, testPhone, use)
		errtest.Route(t, err, "App.buildIOS->Tool.Provision->provisioningError.IOSProvisioningNoAccount")
		noIOSWorkLeft(t, f)
	})
	t.Run("the install fails", func(t *testing.T) {
		f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
		refused := errors.New(ios.TagInstallRefused, "the device refused the app")
		_, _, err := f.build(context.Background(), t, testSim, func(string, ios.Profile) error { return refused })
		if err != refused {
			t.Errorf("err = %v, want the install's", err)
		}
		noIOSWorkLeft(t, f)
	})
	t.Run("the work folder cannot be made", func(t *testing.T) {
		f := newIOSFixture(t, gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
		f.a.dirs.State = filepath.Join(t.TempDir(), "missing")
		_, _, err := f.build(context.Background(), t, testSim, use)
		errtest.Route(t, err, "App.buildIOS.IOSWorkFailed")
	})
	t.Run("no team", func(t *testing.T) {
		b := iosBuild{module: "example.com/notes", app: manifest.App{Package: "example.com/notes/cmd/notes"}, device: testPhone}
		_, err := (&App{}).buildIOS(context.Background(), nil, ios.Tool{}, b, iosNow, nil, use)
		errtest.Route(t, err, "App.buildIOS.IOSBuildNoTeam")
	})
}

func TestTheIOSToolOfAModule(t *testing.T) {
	for _, tt := range []struct {
		files map[string]string
		route string
	}{
		{gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterOldVersion, nil), "chooseIOSTool.IOSToolTooOld"},
		{gotooltest.MobileApp("example.com/notes", nil), "chooseIOSTool.IOSToolUnknown"},
		{gotooltest.GlutterIOSApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
			"go.mod": "module example.com/notes\n\ngo 1.21\n\nrequire " + gotooltest.GlutterModule + " " + gotooltest.GlutterVersion +
				"\n\nreplace example.com/other => ./other\n",
		}), "chooseIOSTool.IOSModuleReplaces"},
	} {
		f := newIOSFixture(t, tt.files, nil)
		_, _, err := f.build(context.Background(), t, testSim, func(string, ios.Profile) error { return nil })
		errtest.Route(t, err, tt.route)
	}
}

func TestChooseIOSTool(t *testing.T) {
	glutter := func(v string, indirect bool) gotool.ModFile {
		return gotool.ModFile{Module: gotool.ModPath{Path: "example.com/a"}, Require: []gotool.Require{{Path: "github.com/rm4n0s/glutter", Version: v, Indirect: indirect}}}
	}
	for _, tt := range []struct {
		mf    gotool.ModFile
		want  string
		route string
	}{
		{glutter("v1.17.16", false), "glutter-ios v1.17.16", ""},
		{glutter("v1.18.0", false), "glutter-ios v1.18.0", ""},
		{glutter("v1.17.16-rc1", false), "", "chooseIOSTool.IOSToolTooOld"},
		{glutter("v1.17", false), "", "chooseIOSTool.IOSToolVersionInvalid"},
		{glutter("v1.18.0", true), "", "chooseIOSTool.IOSToolUnknown"},
		{gotool.ModFile{Require: []gotool.Require{{Path: "golang.org/x/mobile", Version: "v0.0.0-20261101000000-abcdef123456"}}}, "", "chooseIOSTool.IOSToolUnknown"},
	} {
		got, err := chooseIOSTool(tt.mf)
		if tt.route != "" {
			errtest.Route(t, err, tt.route)
			continue
		}
		if err != nil || got.String() != tt.want {
			t.Errorf("chooseIOSTool(%+v) = %s, %v; want %s", tt.mf, got, err, tt.want)
		}
	}
}

func TestIOSBuildPieces(t *testing.T) {
	for v, want := range map[string]string{
		"v1.4.2": "1.4.2", "v1.4.2-0.20261128120000-abcdef123456": "1.4.2", "v2.0.0+incompatible": "2.0.0", "(devel)": "0.0.0", "": "0.0.0",
	} {
		if got := iosVersion(v); got != want {
			t.Errorf("iosVersion(%q) = %q, want %q", v, got, want)
		}
	}
	for name, want := range map[string]string{
		"Notes": "Notes.app", "My Notes 2": "My Notes 2.app", "a/b:c": "a-b-c.app", "..hidden": "hidden.app", "...": "App.app", "Café": "Caf-.app",
	} {
		if got := bundleName(name); got != want {
			t.Errorf("bundleName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestIOSCopyModule(t *testing.T) {
	ctx := context.Background()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module example.com/a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := iosCopyModule(ctx, src, filepath.Join(t.TempDir(), "copy"), 1<<20); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, iosCopyModule(ctx, src, filepath.Join(t.TempDir(), "small"), 5), "iosCopyModule.IOSModuleTooLarge")
	if err := os.Symlink("go.mod", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	meta := errtest.Route(t, iosCopyModule(ctx, src, filepath.Join(t.TempDir(), "l"), 1<<20), "iosCopyModule.IOSModuleLink")
	if meta["path"] != "link" {
		t.Errorf("path %v", meta["path"])
	}
	errtest.Route(t, iosCopyModule(errtest.Cancelled(), src, filepath.Join(t.TempDir(), "c"), 1<<20), "copyModule.func1.AndroidModuleCopyCancelled")
}
