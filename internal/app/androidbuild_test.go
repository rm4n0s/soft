package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/android/androidtest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// androidFixture is an application module downloaded by the real Go command, with the fake
// Android tools in its proxy, a fake SDK and fake phones.
type androidFixture struct {
	a      *App
	tool   GoTool
	dir    string
	app    manifest.App
	sdk    android.Tool
	phones *androidtest.Fake
	// log is the file the fake tools record their runs in.
	log string
	iso storagetest.Isolated
}

// newAndroidFixture puts the module of files into a proxy with the fake tools, opens an
// application whose Go command has the variables of env, downloads the module and reads its
// first application.
func newAndroidFixture(t *testing.T, module string, files map[string]string, env storage.Env) androidFixture {
	t.Helper()
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	proxy.AddAndroidTools(t)
	proxy.Add(t, module, "v1.0.0", files)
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
	dir, err := tool.Download(context.Background(), module, "v1.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	apps, _, _, err := manifest.Read(context.Background(), dir, module)
	if err != nil || len(apps) == 0 {
		t.Fatalf("the fixture's applications: %v, %v", apps, err)
	}
	sdkDir, javaDir := androidtest.SDK(t)
	phones := androidtest.New(androidtest.Pixel("PIXEL1"))
	sdk := android.Tool{SDK: android.Find(sdkDir, storage.Env{"PATH": javaDir}), Runner: phones, WorkDir: t.TempDir()}
	return androidFixture{a: a, tool: tool, dir: dir, app: apps[0], sdk: sdk, phones: phones, log: log, iso: iso}
}

// build prepares and builds the fixture's application for an arm64 phone with key, and gives the
// APK to use.
func (f androidFixture) build(ctx context.Context, t *testing.T, key android.SigningKey, use func(string) error) (androidPrep, []string, error) {
	t.Helper()
	prep, err := f.a.prepareAndroid(ctx, f.tool, f.dir, moduleOf(f.app), f.app, android.ABIArm64, nil)
	if err != nil {
		return prep, nil, err
	}
	warnings, err := f.a.buildAPK(ctx, f.tool, f.sdk, androidBuild{module: moduleOf(f.app), dir: f.dir, app: f.app, tool: prep.tool, abi: android.ABIArm64}, key, nil, use)
	return prep, append(prep.warnings, warnings...), err
}

// moduleOf is the fixture module of an application: every fixture has its programs under cmd/.
func moduleOf(app manifest.App) string {
	module, _, _ := strings.Cut(app.Package, "/cmd/")
	return module
}

// newKey makes a signing key.
func newKey(t *testing.T) android.SigningKey {
	t.Helper()
	key, err := android.NewSigningKey(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// noWorkLeft fails the test when a work folder of a build is left in the state folder.
func noWorkLeft(t *testing.T, f androidFixture) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(f.iso.Dirs.State, "android-build-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("a build left %q, %v", left, err)
	}
}

func TestABuildOfAGlutterApp(t *testing.T) {
	ctx := context.Background()
	f := newAndroidFixture(t, "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
	key := newKey(t)
	var apkText string
	prep, warnings, err := f.build(ctx, t, key, func(apk string) error {
		data, err := os.ReadFile(apk)
		apkText = string(data)
		if keys, _ := filepath.Glob(filepath.Join(filepath.Dir(apk), "key", "*")); len(keys) != 0 {
			t.Errorf("the key's files are still there when the APK is installed: %q", keys)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if prep.tool.String() != "glutter-android "+gotooltest.GlutterVersion || !slices.Equal(prep.permissions, []string{"android.permission.INTERNET"}) || len(warnings) != 0 {
		t.Errorf("the build: %+v, warnings %q", prep, warnings)
	}
	want := "fake-apk\npackage: io.example.notes\nlabel: Notes\nabi: arm64\npermissions: android.permission.INTERNET\nsigner: " + key.Digest() + "\n"
	if apkText != want {
		t.Errorf("the APK:\n%s\nwant\n%s", apkText, want)
	}
	logged, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(logged))
	work := strings.TrimSuffix(strings.Fields(line)[1][len("dir="):], "/module")
	wantLine := "glutter-android dir=" + work + "/module ANDROID_HOME=" + f.sdk.SDK.Dir + " ANDROID_NDK_HOME=" + f.sdk.SDK.NDK +
		" build -o=" + work + "/app.apk -abi=arm64 -app-id=io.example.notes -label=Notes -icon=" + work + "/icon.png -key=" + work +
		"/key/key.pk8 -cert=" + work + "/key/cert.pem -permission=android.permission.INTERNET ./cmd/notes"
	if line != wantLine || filepath.Dir(work) != f.iso.Dirs.State {
		t.Errorf("the tool ran as\n%s\nwant\n%s", line, wantLine)
	}
	noWorkLeft(t, f)
}

func TestABuildOfAGomobileApp(t *testing.T) {
	ctx := context.Background()
	files := gotooltest.MobileApp("example.com/mob", map[string]string{
		"soft.toml": "[[app]]\ncmd = \"./cmd/mob\"\nname = \"Mob\"\nid = \"io.example.mob\"\nplatforms = [\"android\"]\nandroid-permissions = [\"android.permission.INTERNET\"]\n",
	})
	f := newAndroidFixture(t, "example.com/mob", files, nil)
	key := newKey(t)
	var signer string
	prep, warnings, err := f.build(ctx, t, key, func(apk string) error {
		signer = androidtest.Signer(t, apk)
		return f.sdk.Install(ctx, "PIXEL1", apk, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if prep.tool.String() != "gomobile "+gotooltest.MobileVersion || !slices.Equal(prep.permissions, []string{"android.permission.INTERNET", "android.permission.CAMERA"}) {
		t.Errorf("the build: %+v", prep)
	}
	if !slices.Equal(warnings, []string{"soft.toml: android-permissions is left out: gomobile takes the permissions of the AndroidManifest.xml"}) {
		t.Errorf("warnings %q", warnings)
	}
	if signer != key.Digest() || !slices.Equal(f.phones.Apps("PIXEL1"), []string{"io.example.mob"}) {
		t.Errorf("signer %q, the phone's apps %q", signer, f.phones.Apps("PIXEL1"))
	}
	var programs []string
	for _, c := range f.phones.Calls() {
		programs = append(programs, strings.Fields(c)[0]+" "+strings.Fields(c)[1])
	}
	if !slices.Equal(programs, []string{"zipalign -p", "apksigner sign", "apksigner verify", "adb -s"}) {
		t.Errorf("the SDK's programs: %q", f.phones.Calls())
	}
	logged, err := os.ReadFile(f.log)
	if err != nil || !strings.Contains(string(logged), " build -target=android/arm64 -o=") || !strings.HasSuffix(strings.TrimSpace(string(logged)), "/unsigned.apk ./cmd/mob") {
		t.Errorf("the tool ran as %q, %v", logged, err)
	}
	noWorkLeft(t, f)
}

func TestNoKeyFileIsLeft(t *testing.T) {
	files := gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, nil)
	key := newKey(t)
	t.Run("after a failure", func(t *testing.T) {
		f := newAndroidFixture(t, "example.com/notes", files, storage.Env{gotooltest.EnvToolFail: "1"})
		_, _, err := f.build(context.Background(), t, key, func(string) error { t.Error("a failed build was installed"); return nil })
		errtest.Route(t, err, "App.buildAPK->Tool.RunTool.GoRunToolFailed")
		noWorkLeft(t, f)
	})
	t.Run("after a cancellation", func(t *testing.T) {
		f := newAndroidFixture(t, "example.com/notes", files, storage.Env{gotooltest.EnvToolSleep: "1"})
		prep, err := f.a.prepareAndroid(context.Background(), f.tool, f.dir, "example.com/notes", f.app, android.ABIArm64, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err = f.a.buildAPK(ctx, f.tool, f.sdk, androidBuild{module: "example.com/notes", dir: f.dir, app: f.app, tool: prep.tool, abi: android.ABIArm64}, key, nil,
			func(string) error { t.Error("a cancelled build was installed"); return nil })
		errtest.Route(t, err, "App.buildAPK->Tool.RunTool.GoRunToolCancelled")
		noWorkLeft(t, f)
	})
	t.Run("after a refusal of the phone", func(t *testing.T) {
		f := newAndroidFixture(t, "example.com/notes", files, nil)
		f.phones.Refuse("io.example.notes", "INSTALL_FAILED_OLDER_SDK")
		_, _, err := f.build(context.Background(), t, key, func(apk string) error { return f.sdk.Install(context.Background(), "PIXEL1", apk, nil) })
		errtest.Route(t, err, "Tool.Install.AndroidInstallRefused")
		noWorkLeft(t, f)
	})
}

func TestTheSignatureIsChecked(t *testing.T) {
	f := newAndroidFixture(t, "example.com/mob", gotooltest.MobileApp("example.com/mob", nil), nil)
	f.sdk.Runner = otherSigner{Runner: f.phones}
	_, _, err := f.build(context.Background(), t, newKey(t), func(string) error { t.Error("an APK of another signer was installed"); return nil })
	errtest.Route(t, err, "App.buildAPK.AndroidSignatureWrong")
	noWorkLeft(t, f)
}

// otherSigner is a Runner whose apksigner names another signer of every APK.
type otherSigner struct{ android.Runner }

func (o otherSigner) Run(ctx context.Context, c android.Command, out android.Output) android.Result {
	if len(c.Args) > 0 && c.Args[0] == "verify" {
		return android.Result{Stdout: []byte("Signer #1 certificate SHA-256 digest: " + strings.Repeat("ab", 32) + "\n")}
	}
	return o.Runner.Run(ctx, c, out)
}

func TestAnAppWithItsOwnCFiles(t *testing.T) {
	files := gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
		"cmd/notes/main.go": "package main\n\nimport (\n\t_ \"github.com/rm4n0s/glutter/foundation\"\n\t_ \"example.com/notes/native\"\n)\n\nfunc main() {}\n",
		"native/native.go":  "package native\n\n// #cgo LDFLAGS: -llog -lm\n// int answer(void);\nimport \"C\"\n\n// Answer is the C answer.\nfunc Answer() int { return int(C.answer()) }\n",
		"native/native.c":   "int answer(void) { return 42; }\n",
	})
	f := newAndroidFixture(t, "example.com/notes", files, nil)
	if _, _, err := f.build(context.Background(), t, newKey(t), func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareRefuses(t *testing.T) {
	native := func(directive string) map[string]string {
		return map[string]string{
			"cmd/notes/main.go": "package main\n\nimport (\n\t_ \"github.com/rm4n0s/glutter/foundation\"\n\t_ \"example.com/notes/native\"\n)\n\nfunc main() {}\n",
			"native/native.go":  "package native\n\n// " + directive + "\nimport \"C\"\n",
		}
	}
	mobileManifest := func(text string) map[string]string { return map[string]string{"cmd/mob/AndroidManifest.xml": text} }
	tests := []struct {
		name   string
		module string
		files  map[string]string
		route  string
	}{
		{"a replace directive", "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
			"go.mod": "module example.com/notes\n\ngo 1.21\n\nrequire github.com/rm4n0s/glutter v1.17.16\n\nreplace github.com/rm4n0s/glutter => ../glutter\n",
		}), "App.prepareAndroid->chooseTool.AndroidModuleReplaces"},
		{"neither tool", "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, map[string]string{
			"go.mod": "module example.com/notes\n\ngo 1.21\n", "go.sum": "", "cmd/notes/main.go": "package main\n\nfunc main() {}\n",
		}), "App.prepareAndroid->chooseTool.AndroidToolUnknown"},
		{"a Glutter too old", "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterOldVersion, nil), "App.prepareAndroid->chooseTool.AndroidToolTooOld"},
		{"a C library Android lacks", "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, native("#cgo LDFLAGS: -llog -lssl")),
			"App.prepareAndroid->cgoCheck.AndroidCLibraryMissing"},
		{"pkg-config", "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, native("#cgo pkg-config: gtk+-3.0")),
			"App.prepareAndroid->cgoCheck.AndroidPkgConfig"},
		{"an AndroidManifest.xml that is not XML", "example.com/mob", gotooltest.MobileApp("example.com/mob", mobileManifest("<manifest><uses-permission")),
			"App.prepareAndroid->gomobilePermissions.AndroidManifestInvalid"},
		{"an entity", "example.com/mob", gotooltest.MobileApp("example.com/mob", mobileManifest(`<!DOCTYPE manifest [<!ENTITY x SYSTEM "file:///etc/passwd">]><manifest>&x;</manifest>`)),
			"App.prepareAndroid->gomobilePermissions.AndroidManifestInvalid"},
		{"a hostile permission", "example.com/mob", gotooltest.MobileApp("example.com/mob", mobileManifest(
			`<manifest xmlns:android="http://schemas.android.com/apk/res/android"><uses-permission android:name="x; rm -rf ~"/></manifest>`)),
			"App.prepareAndroid->gomobilePermissions.AndroidManifestPermissionInvalid"},
		{"too many permissions", "example.com/mob", gotooltest.MobileApp("example.com/mob", mobileManifest(
			`<manifest xmlns:android="http://schemas.android.com/apk/res/android">`+strings.Repeat(`<uses-permission android:name="p"/>`, 33)+`</manifest>`)),
			"App.prepareAndroid->gomobilePermissions.AndroidManifestTooManyPermissions"},
		{"an AndroidManifest.xml too large", "example.com/mob", gotooltest.MobileApp("example.com/mob", mobileManifest("<manifest>"+strings.Repeat(" ", 65<<10)+"</manifest>")),
			"App.prepareAndroid->gomobilePermissions->ReadFile.FileTooLarge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAndroidFixture(t, tt.module, tt.files, nil)
			_, _, err := f.build(context.Background(), t, android.SigningKey{}, func(string) error { t.Error("a refused app was built"); return nil })
			errtest.Route(t, err, tt.route)
			if logged, _ := os.ReadFile(f.log); len(logged) != 0 {
				t.Errorf("a tool ran: %s", logged)
			}
			noWorkLeft(t, f)
		})
	}
}

func TestChooseTool(t *testing.T) {
	glutter := func(v string, indirect bool) gotool.ModFile {
		return gotool.ModFile{Module: gotool.ModPath{Path: "example.com/a"}, Require: []gotool.Require{{Path: "github.com/rm4n0s/glutter", Version: v, Indirect: indirect}}}
	}
	for _, tt := range []struct {
		mf    gotool.ModFile
		want  string
		route string
	}{
		{glutter("v1.17.16", false), "glutter-android v1.17.16", ""},
		{glutter("v1.18.0", false), "glutter-android v1.18.0", ""},
		{glutter("v2.0.0-pre", false), "glutter-android v2.0.0-pre", ""},
		{glutter("v1.17.16-rc1", false), "", "chooseTool.AndroidToolTooOld"},
		{glutter("v1.9.99", false), "", "chooseTool.AndroidToolTooOld"},
		{glutter("v1.17", false), "", "chooseTool.AndroidToolVersionInvalid"},
		{glutter("v1.18.0", true), "", "chooseTool.AndroidToolUnknown"},
		{gotool.ModFile{Require: []gotool.Require{{Path: "golang.org/x/mobile", Version: "-v0"}}}, "", "chooseTool.AndroidMobileVersionInvalid"},
		{gotool.ModFile{Require: []gotool.Require{{Path: "golang.org/x/mobile", Version: "v0.0.0-20261101000000-abcdef123456"}, {Path: "github.com/rm4n0s/glutter", Version: "v1.17.16"}}},
			"glutter-android v1.17.16", ""},
	} {
		got, err := chooseTool(tt.mf)
		if tt.route != "" {
			errtest.Route(t, err, tt.route)
			continue
		}
		if err != nil || got.String() != tt.want {
			t.Errorf("chooseTool(%+v) = %s, %v; want %s", tt.mf, got, err, tt.want)
		}
	}
}

func TestBuildPieces(t *testing.T) {
	_, err := goArch("armeabi-v7a")
	errtest.Route(t, err, "goArch.AndroidArchUnknown")
	if a, err := goArch(android.ABIx8664); a != "amd64" || err != nil {
		t.Errorf("goArch(x86_64) = %s, %v", a, err)
	}
	for pkg, want := range map[string]string{"example.com/a": ".", "example.com/a/cmd/x": "./cmd/x"} {
		if got, err := packageDir("example.com/a", pkg); got != want || err != nil {
			t.Errorf("packageDir(%s) = %s, %v", pkg, got, err)
		}
	}
	for _, pkg := range []string{"example.com/ab", "example.com/a/", "example.org/x"} {
		_, err := packageDir("example.com/a", pkg)
		errtest.Route(t, err, "packageDir.AndroidPackageOutsideModule")
	}
	dir := t.TempDir()
	write := func(name, data string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	small, big, wide := write("s.png", gotooltest.PNG(32)), write("b.png", gotooltest.PNG(128)), write("m.png", gotooltest.PNG(48))
	svg := write("a.svg", `<svg xmlns="http://www.w3.org/2000/svg"/>`)
	if data, ok, err := launcherIcon(context.Background(), manifest.App{Icons: []string{small, wide, big, svg}}, minIconSide); !ok || err != nil || string(data) != gotooltest.PNG(128) {
		t.Errorf("launcherIcon chose %d bytes, %v, %v", len(data), ok, err)
	}
	if _, ok, err := launcherIcon(context.Background(), manifest.App{Icons: []string{small, svg}}, minIconSide); ok || err != nil {
		t.Errorf("launcherIcon of a small PNG: %v, %v", ok, err)
	}
	if _, _, err := launcherIcon(context.Background(), manifest.App{Icons: []string{filepath.Join(dir, "missing.png")}}, minIconSide); err == nil {
		t.Error("a missing icon was no error")
	}
	keyDir := filepath.Join(t.TempDir(), "key")
	keyFile, certFile, err := writeKeyFiles(keyDir, newKey(t))
	if err != nil {
		t.Fatal(err)
	}
	for path, mode := range map[string]os.FileMode{keyDir: 0o700, keyFile: 0o600, certFile: 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v, %v; want %v", path, info.Mode().Perm(), err, mode)
		}
	}
	_, _, err = writeKeyFiles(keyDir, newKey(t))
	errtest.Route(t, err, "writeKeyFiles.AndroidKeyDirFailed")
}

func TestCopyModule(t *testing.T) {
	ctx := context.Background()
	src := t.TempDir()
	for name, data := range map[string]string{"go.mod": "module x\n", "cmd/x/main.go": "package main\n", "tool.sh": "#!/bin/sh\n"} {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(src, "tool.sh"), 0o555); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy")
	if err := copyModule(ctx, src, dst, 1<<20); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"go.mod": 0o644, "cmd/x/main.go": 0o644, "tool.sh": 0o755} {
		if info, err := os.Stat(filepath.Join(dst, name)); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v, %v", name, info, err)
		}
	}
	errtest.Route(t, copyModule(ctx, src, filepath.Join(t.TempDir(), "small"), 10), "copyModule.func1.AndroidModuleTooLarge")
	errtest.Route(t, copyModule(errtest.Cancelled(), src, filepath.Join(t.TempDir(), "c"), 1<<20), "copyModule.func1.AndroidModuleCopyCancelled")
	errtest.Route(t, copyModule(ctx, filepath.Join(src, "missing"), filepath.Join(t.TempDir(), "m"), 1<<20), "copyModule.func1.AndroidModuleWalkFailed")
	errtest.Route(t, copyModule(ctx, src, dst, 1<<20), "copyModule.func1->copyFile.AndroidCopyCreateFailed")
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, copyModule(ctx, src, filepath.Join(blocked, "x"), 1<<20), "copyModule.func1.AndroidModuleDirFailed")

	linked := t.TempDir()
	if err := os.Symlink("/etc/passwd", filepath.Join(linked, "passwd")); err != nil {
		t.Fatal(err)
	}
	meta := errtest.Route(t, copyModule(ctx, linked, filepath.Join(t.TempDir(), "l"), 1<<20), "copyModule.func1.AndroidModuleLink")
	if meta["path"] != "passwd" {
		t.Errorf("metadata %v", meta)
	}
	unreadable := t.TempDir()
	if err := os.WriteFile(filepath.Join(unreadable, "secret"), []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		errtest.Route(t, copyModule(ctx, unreadable, filepath.Join(t.TempDir(), "u"), 1<<20), "copyModule.func1->copyFile.AndroidCopyOpenFailed")
	}
}

func TestTheWorkFolderCannotBeMade(t *testing.T) {
	f := newAndroidFixture(t, "example.com/notes", gotooltest.GlutterApp("example.com/notes", gotooltest.GlutterVersion, nil), nil)
	f.a.dirs.State = filepath.Join(t.TempDir(), "missing")
	_, _, err := f.build(context.Background(), t, newKey(t), func(string) error { return nil })
	errtest.Route(t, err, "App.buildAPK.AndroidWorkFailed")
}

func TestAnAndroidManifestThatIsALink(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "AndroidManifest.xml")); err != nil {
		t.Fatal(err)
	}
	_, err := gomobilePermissions(context.Background(), dir)
	errtest.Route(t, err, "gomobilePermissions.AndroidManifestNotFile")
	if names, err := gomobilePermissions(context.Background(), t.TempDir()); names != nil || err != nil {
		t.Errorf("no AndroidManifest.xml: %q, %v", names, err)
	}
}
