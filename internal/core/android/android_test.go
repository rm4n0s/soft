package android_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/android/androidtest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// tool returns a Tool of a fake SDK over the fake runner.
func tool(t *testing.T, f *androidtest.Fake) android.Tool {
	t.Helper()
	dir, javaDir := androidtest.SDK(t)
	sdk := android.Find(dir, storage.Env{"PATH": javaDir})
	if err := sdk.Check(android.PartADB, android.PartBuildTools, android.PartNDK, android.PartJava); err != nil {
		t.Fatal(err)
	}
	return android.Tool{SDK: sdk, Runner: f, WorkDir: t.TempDir()}
}

func TestSDKDir(t *testing.T) {
	tests := []struct {
		name     string
		explicit string
		env      storage.Env
		want     string
	}{
		{"the flag", "/opt/sdk/", storage.Env{storage.EnvAndroidSDK: "/soft", "ANDROID_HOME": "/home"}, "/opt/sdk"},
		{"SOFT_ANDROID_SDK", "", storage.Env{storage.EnvAndroidSDK: "/soft", "ANDROID_HOME": "/home"}, "/soft"},
		{"ANDROID_HOME", "", storage.Env{"ANDROID_HOME": "/android", "ANDROID_SDK_ROOT": "/root"}, "/android"},
		{"ANDROID_SDK_ROOT", "", storage.Env{"ANDROID_SDK_ROOT": "/root", "HOME": "/home/me"}, "/root"},
		{"a relative ANDROID_HOME", "", storage.Env{"ANDROID_HOME": "sdk", "HOME": "/home/me"}, "/home/me/Android/Sdk"},
		{"the home", "", storage.Env{"HOME": "/home/me"}, "/home/me/Android/Sdk"},
		{"nothing", "", storage.Env{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := android.SDKDir(tt.explicit, tt.env)
			if err != nil || got != tt.want {
				t.Errorf("SDKDir() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	for _, bad := range []struct{ explicit, soft string }{{"sdk", ""}, {"", "./sdk"}} {
		_, err := android.SDKDir(bad.explicit, storage.Env{storage.EnvAndroidSDK: bad.soft})
		errtest.Route(t, err, "SDKDir.AndroidSDKDirNotAbsolute")
	}
}

func TestFind(t *testing.T) {
	dir, javaDir := androidtest.SDK(t)
	// A newer build-tools without apksigner, an older one, and a newer NDK without its properties.
	for _, p := range []string{"build-tools/36.0.0/zipalign", "build-tools/34.0.0/zipalign", "build-tools/34.0.0/apksigner"} {
		writeProgram(t, filepath.Join(dir, p))
	}
	if err := os.MkdirAll(filepath.Join(dir, "ndk", "28.0.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	sdk := android.Find(dir, storage.Env{"PATH": "relative:" + javaDir})
	want := android.SDK{Dir: dir, ADB: filepath.Join(dir, "platform-tools/adb"), Zipalign: filepath.Join(dir, "build-tools/35.0.0/zipalign"),
		Apksigner: filepath.Join(dir, "build-tools/35.0.0/apksigner"), NDK: filepath.Join(dir, "ndk/27.0.12077973"), Java: filepath.Join(javaDir, "java")}
	if sdk != want {
		t.Errorf("Find() =\n%+v\nwant\n%+v", sdk, want)
	}
	ndkHome := filepath.Join(t.TempDir(), "ndk")
	if err := os.MkdirAll(ndkHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ndkHome, "source.properties"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if sdk := android.Find(dir, storage.Env{"ANDROID_NDK_HOME": ndkHome}); sdk.NDK != ndkHome || sdk.Java != "" {
		t.Errorf("ANDROID_NDK_HOME: %+v", sdk)
	}

	empty := android.Find(t.TempDir(), storage.Env{})
	if err := empty.Check(); err != nil {
		t.Errorf("Check() of nothing = %v", err)
	}
	meta := errtest.Route(t, empty.Check(android.PartADB), "SDK.Check.AndroidSDKMissing")
	if meta["missing"] != "adb" || meta["packages"] != "platform-tools" {
		t.Errorf("metadata %v", meta)
	}
	meta = errtest.Route(t, empty.Check(android.PartADB, android.PartBuildTools, android.PartNDK, android.PartJava), "SDK.Check.AndroidSDKMissing")
	if meta["missing"] != "adb, zipalign and apksigner, the NDK, java" ||
		meta["packages"] != "platform-tools, build-tools;<version>, ndk;<version>, a Java runtime in PATH (not an sdkmanager package)" {
		t.Errorf("metadata %v", meta)
	}
	if sdk := android.Find("", storage.Env{}); sdk.ADB != "" || sdk.NDK != "" {
		t.Errorf("Find without a folder = %+v", sdk)
	}
}

// writeProgram writes an executable file.
func writeProgram(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/false\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestPhones(t *testing.T) {
	f := androidtest.New(androidtest.Pixel("PIXEL1"), androidtest.Phone{Serial: "R58M123ABC", State: android.StateUnauthorized},
		androidtest.Phone{Serial: "emulator-5554", State: android.StateOffline})
	tl := tool(t, f)
	var lines []string
	phones, err := tl.Phones(context.Background(), func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	want := []android.Phone{
		{Serial: "PIXEL1", State: android.StateDevice, Model: "Pixel 9", Release: "15", API: 35, ABIs: []string{"arm64-v8a", "armeabi-v7a", "armeabi"}},
		{Serial: "R58M123ABC", State: android.StateUnauthorized},
		{Serial: "emulator-5554", State: android.StateOffline},
	}
	if len(phones) != len(want) {
		t.Fatalf("Phones() = %+v", phones)
	}
	for i := range want {
		if phones[i].Serial != want[i].Serial || phones[i].State != want[i].State || phones[i].Model != want[i].Model ||
			phones[i].Release != want[i].Release || phones[i].API != want[i].API || !slices.Equal(phones[i].ABIs, want[i].ABIs) {
			t.Errorf("phone %d = %+v, want %+v", i, phones[i], want[i])
		}
	}
	if calls := f.Calls(); !slices.Equal(calls, []string{"adb devices -l", "adb -s PIXEL1 shell getprop"}) {
		t.Errorf("calls %q", calls)
	}
	f.SetPhones()
	if phones, err := tl.Phones(context.Background(), nil); err != nil || len(phones) != 0 {
		t.Errorf("no phone: %+v, %v", phones, err)
	}
}

func TestApps(t *testing.T) {
	ctx := context.Background()
	f := androidtest.New(androidtest.Pixel("PIXEL1"), androidtest.Pixel("PIXEL2"))
	f.SetApps("PIXEL1", "com.example.other")
	tl := tool(t, f)
	key, keyFile, certFile := signingFiles(t)
	apk := filepath.Join(t.TempDir(), "app.apk")
	if err := os.WriteFile(apk, androidtest.APK("io.example.notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	aligned := filepath.Join(filepath.Dir(apk), "aligned.apk")
	if err := tl.Align(ctx, apk, aligned, nil); err != nil {
		t.Fatal(err)
	}
	if err := tl.Sign(ctx, aligned, keyFile, certFile, nil); err != nil {
		t.Fatal(err)
	}
	signer, err := tl.Signer(ctx, aligned, nil)
	if err != nil || signer != key.Digest() {
		t.Fatalf("Signer() = %q, %v; want %q", signer, err, key.Digest())
	}
	if err := tl.Install(ctx, "PIXEL1", aligned, nil); err != nil {
		t.Fatal(err)
	}
	ids, err := tl.Installed(ctx, "PIXEL1", nil)
	if err != nil || !ids["io.example.notes"] || !ids["com.example.other"] || !ids["android"] || ids["io.example.missing"] {
		t.Errorf("Installed() = %v, %v", ids, err)
	}
	if err := tl.Uninstall(ctx, "PIXEL1", "io.example.notes", nil); err != nil {
		t.Fatal(err)
	}
	if apps := f.Apps("PIXEL1"); !slices.Equal(apps, []string{"com.example.other"}) {
		t.Errorf("the phone's apps after Uninstall: %q", apps)
	}
	wantCalls := []string{
		"zipalign -p -f 4 " + apk + " " + aligned,
		"apksigner sign --key " + keyFile + " --cert " + certFile + " " + aligned,
		"apksigner verify --print-certs " + aligned,
		"adb -s PIXEL1 install -r " + aligned,
		"adb -s PIXEL1 shell pm list packages",
		"adb -s PIXEL1 uninstall io.example.notes",
	}
	if calls := f.Calls(); !slices.Equal(calls, wantCalls) {
		t.Errorf("calls\n%q\nwant\n%q", calls, wantCalls)
	}
	for _, c := range f.Calls() {
		for _, arg := range strings.Fields(c)[1:] {
			if strings.HasPrefix(arg, "-") && !slices.Contains([]string{"-s", "-r", "-p", "-f", "-l", "--key", "--cert", "--print-certs"}, arg) {
				t.Errorf("%q: the argument %q starts with -", c, arg)
			}
		}
	}
}

// signingFiles makes a signing key and writes its key (PKCS#8 DER) and certificate (PEM) files.
func signingFiles(t *testing.T) (key android.SigningKey, keyFile, certFile string) {
	t.Helper()
	key = testKey(t)
	dir := t.TempDir()
	keyFile, certFile = filepath.Join(dir, "key.pk8"), filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(keyFile, key.KeyDER(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(certFile, key.CertPEM(), 0o600); err != nil {
		t.Fatal(err)
	}
	return key, keyFile, certFile
}

func TestTheRefusalsOfAPhone(t *testing.T) {
	ctx := context.Background()
	_, keyFile, certFile := signingFiles(t)
	_, otherKey, otherCert := signingFiles(t)
	tests := []struct {
		name   string
		setup  func(f *androidtest.Fake, tl android.Tool, apk string)
		sign   bool
		reason string
	}{
		{"not signed", nil, false, "INSTALL_PARSE_FAILED_NO_CERTIFICATES"},
		{"an Android too old", func(f *androidtest.Fake, _ android.Tool, _ string) {
			f.Refuse("io.example.notes", "INSTALL_FAILED_OLDER_SDK")
		}, true, "INSTALL_FAILED_OLDER_SDK"},
		{"no room", func(f *androidtest.Fake, _ android.Tool, _ string) {
			f.Refuse("io.example.notes", "INSTALL_FAILED_INSUFFICIENT_STORAGE")
		}, true, "INSTALL_FAILED_INSUFFICIENT_STORAGE"},
		{"signed with another key before", func(_ *androidtest.Fake, tl android.Tool, apk string) {
			other := filepath.Join(filepath.Dir(apk), "other.apk")
			if err := os.WriteFile(other, androidtest.APK("io.example.notes"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := tl.Sign(ctx, other, otherKey, otherCert, nil); err != nil {
				t.Fatal(err)
			}
			if err := tl.Install(ctx, "PIXEL1", other, nil); err != nil {
				t.Fatal(err)
			}
		}, true, "INSTALL_FAILED_UPDATE_INCOMPATIBLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := androidtest.New(androidtest.Pixel("PIXEL1"))
			tl := tool(t, f)
			apk := filepath.Join(t.TempDir(), "app.apk")
			if err := os.WriteFile(apk, androidtest.APK("io.example.notes"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tt.setup != nil {
				tt.setup(f, tl, apk)
			}
			if tt.sign {
				if err := tl.Sign(ctx, apk, keyFile, certFile, nil); err != nil {
					t.Fatal(err)
				}
			}
			meta := errtest.Route(t, tl.Install(ctx, "PIXEL1", apk, nil), "Tool.Install.AndroidInstallRefused")
			if meta["reason"] != tt.reason || !strings.HasPrefix(meta["words"].(string), tt.reason) || meta["why"] == "" {
				t.Errorf("metadata %v, want the reason %s", meta, tt.reason)
			}
		})
	}
	t.Run("an app that is not there", func(t *testing.T) {
		tl := tool(t, androidtest.New(androidtest.Pixel("PIXEL1")))
		meta := errtest.Route(t, tl.Uninstall(ctx, "PIXEL1", "io.example.gone", nil), "Tool.Uninstall.AndroidUninstallRefused")
		if meta["reason"] != "DELETE_FAILED_INTERNAL_ERROR" {
			t.Errorf("metadata %v", meta)
		}
	})
	t.Run("an unauthorized phone", func(t *testing.T) {
		tl := tool(t, androidtest.New(androidtest.Phone{Serial: "PIXEL1", State: android.StateUnauthorized}))
		_, err := tl.Installed(ctx, "PIXEL1", nil)
		errtest.Route(t, err, "Tool.Installed.AndroidInstalledFailed")
	})
}

func TestHostilePhones(t *testing.T) {
	evil := "\x1b[2J\u202e\u0007"
	f := androidtest.New(androidtest.Phone{Serial: "PIXEL1", State: android.StateDevice,
		Getprop: "[ro.product.model]: [Pixel" + evil + strings.Repeat("9", 300) + "]\n[ro.build.version.release]: [" + evil + "]\n" +
			"[ro.build.version.sdk]: [-1]\n[ro.product.cpu.abilist]: [../x,x86_64]\n"})
	f.SetDevices("List of devices attached\n-s device\nPIXEL1 device usb:1\n--version device\n")
	tl := tool(t, f)
	phones, err := tl.Phones(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(phones) != 1 || strings.ContainsAny(phones[0].Model+phones[0].Release, "\x1b\u202e\u0007") || len([]rune(phones[0].Model)) > 100 ||
		phones[0].API != 0 || !slices.Equal(phones[0].ABIs, []string{"x86_64"}) {
		t.Errorf("Phones() = %+v", phones)
	}
	if calls := f.Calls(); !slices.Equal(calls, []string{"adb devices -l", "adb -s PIXEL1 shell getprop"}) {
		t.Errorf("a hostile serial reached adb: %q", calls)
	}
}

func TestFailures(t *testing.T) {
	ctx := context.Background()
	apk := filepath.Join(t.TempDir(), "app.apk")
	if err := os.WriteFile(apk, androidtest.APK("io.example.notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	// run runs one function of the Tool and returns its error.
	type run func(ctx context.Context, tl android.Tool) error
	phones := func(ctx context.Context, tl android.Tool) error { _, err := tl.Phones(ctx, nil); return err }
	installed := func(ctx context.Context, tl android.Tool) error {
		_, err := tl.Installed(ctx, "PIXEL1", nil)
		return err
	}
	install := func(ctx context.Context, tl android.Tool) error { return tl.Install(ctx, "PIXEL1", apk, nil) }
	uninstall := func(ctx context.Context, tl android.Tool) error {
		return tl.Uninstall(ctx, "PIXEL1", "io.example.notes", nil)
	}
	align := func(ctx context.Context, tl android.Tool) error { return tl.Align(ctx, apk, apk+".aligned", nil) }
	sign := func(ctx context.Context, tl android.Tool) error { return tl.Sign(ctx, apk, apk, apk, nil) }
	signer := func(ctx context.Context, tl android.Tool) error { _, err := tl.Signer(ctx, apk, nil); return err }
	tests := []struct {
		command string
		fn      run
		start   string
		exit    string
		cancel  string
	}{
		{"adb devices", phones, "Tool.Phones.AndroidPhonesStartFailed", "Tool.Phones.AndroidPhonesFailed", "Tool.Phones.AndroidPhonesCancelled"},
		{"adb getprop", phones, "Tool.Phones.AndroidPropsStartFailed", "Tool.Phones.AndroidPropsFailed", ""},
		{"adb pm", installed, "Tool.Installed.AndroidInstalledStartFailed", "Tool.Installed.AndroidInstalledFailed", "Tool.Installed.AndroidInstalledCancelled"},
		{"adb install", install, "Tool.Install.AndroidInstallStartFailed", "Tool.Install.AndroidInstallFailed", "Tool.Install.AndroidInstallCancelled"},
		{"adb uninstall", uninstall, "Tool.Uninstall.AndroidUninstallStartFailed", "Tool.Uninstall.AndroidUninstallFailed", "Tool.Uninstall.AndroidUninstallCancelled"},
		{"zipalign", align, "Tool.Align.AndroidAlignStartFailed", "Tool.Align.AndroidAlignFailed", "Tool.Align.AndroidAlignCancelled"},
		{"apksigner sign", sign, "Tool.Sign.AndroidSignStartFailed", "Tool.Sign.AndroidSignFailed", "Tool.Sign.AndroidSignCancelled"},
		{"apksigner verify", signer, "Tool.Signer.AndroidSignerStartFailed", "Tool.Signer.AndroidSignerFailed", "Tool.Signer.AndroidSignerCancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			for how, route := range map[string]string{androidtest.BreakStart: tt.start, androidtest.BreakExit: tt.exit} {
				f := androidtest.New(androidtest.Pixel("PIXEL1"))
				f.Break(tt.command, how)
				errtest.Route(t, tt.fn(ctx, tool(t, f)), route)
			}
			if tt.cancel != "" {
				errtest.Route(t, tt.fn(errtest.Cancelled(), tool(t, androidtest.New(androidtest.Pixel("PIXEL1")))), tt.cancel)
			}
		})
	}
	t.Run("getprop cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := androidtest.New(androidtest.Pixel("PIXEL1"))
		tl := tool(t, f)
		tl.Runner = cancelOn{Runner: f, args: "getprop", cancel: cancel}
		_, err := tl.Phones(ctx, nil)
		errtest.Route(t, err, "Tool.Phones.AndroidPropsCancelled")
	})
	t.Run("no signer", func(t *testing.T) {
		tl := tool(t, androidtest.New())
		tl.Runner = answer{stdout: "Verifies\nVerified using v2 scheme (APK Signature Scheme v2): true\n"}
		_, err := tl.Signer(ctx, apk, nil)
		errtest.Route(t, err, "Tool.Signer.AndroidSignerMissing")
	})
	t.Run("arguments Soft does not give", func(t *testing.T) {
		f := androidtest.New(androidtest.Pixel("PIXEL1"))
		tl := tool(t, f)
		_, err := tl.Installed(ctx, "-s", nil)
		errtest.Route(t, err, "Tool.Installed.AndroidInstalledArgInvalid")
		errtest.Route(t, tl.Install(ctx, "--version", apk, nil), "Tool.Install.AndroidInstallArgInvalid")
		errtest.Route(t, tl.Install(ctx, "PIXEL1", "-r", nil), "Tool.Install.AndroidInstallArgInvalid")
		errtest.Route(t, tl.Install(ctx, "PIXEL1", "app.apk", nil), "Tool.Install.AndroidInstallArgInvalid")
		errtest.Route(t, tl.Uninstall(ctx, "PIXEL1", "-k", nil), "Tool.Uninstall.AndroidUninstallArgInvalid")
		errtest.Route(t, tl.Uninstall(ctx, "PIXEL 1", "io.example.notes", nil), "Tool.Uninstall.AndroidUninstallArgInvalid")
		errtest.Route(t, tl.Align(ctx, "in.apk", apk, nil), "Tool.Align.AndroidAlignArgInvalid")
		errtest.Route(t, tl.Sign(ctx, apk, "-key", apk, nil), "Tool.Sign.AndroidSignArgInvalid")
		_, err = tl.Signer(ctx, "--print-certs", nil)
		errtest.Route(t, err, "Tool.Signer.AndroidSignerArgInvalid")
		if calls := f.Calls(); len(calls) != 0 {
			t.Errorf("an argument Soft does not give reached the SDK: %q", calls)
		}
	})
}

// cancelOn is a Runner that cancels a context before it runs a command whose arguments hold args.
type cancelOn struct {
	android.Runner
	args   string
	cancel context.CancelFunc
}

func (c cancelOn) Run(ctx context.Context, cmd android.Command, out android.Output) android.Result {
	if strings.Contains(strings.Join(cmd.Args, " "), c.args) {
		c.cancel()
	}
	return c.Runner.Run(ctx, cmd, out)
}

// answer is a Runner whose every command prints stdout and succeeds.
type answer struct{ stdout string }

func (a answer) Run(context.Context, android.Command, android.Output) android.Result {
	return android.Result{Stdout: []byte(a.stdout)}
}

func TestLaunch(t *testing.T) {
	ctx := context.Background()
	f := androidtest.New(androidtest.Pixel("PIXEL1"))
	f.SetApps("PIXEL1", "io.example.notes")
	tl := tool(t, f)
	if err := tl.Launch(ctx, "PIXEL1", "io.example.notes", nil); err != nil {
		t.Fatal(err)
	}
	if got := f.Launched(); !slices.Equal(got, []string{"PIXEL1 io.example.notes"}) {
		t.Errorf("launched %q", got)
	}
	if calls := f.Calls(); calls[0] != "adb -s PIXEL1 shell monkey -p io.example.notes -c android.intent.category.LAUNCHER 1" {
		t.Errorf("calls %q", calls)
	}
	errtest.Route(t, tl.Launch(ctx, "PIXEL1", "io.example.gone", nil), "Tool.Launch.AndroidLaunchFailed")
	errtest.Route(t, tl.Launch(ctx, "-s", "io.example.notes", nil), "Tool.Launch.AndroidLaunchArgInvalid")
	errtest.Route(t, tl.Launch(ctx, "PIXEL1", "-p", nil), "Tool.Launch.AndroidLaunchArgInvalid")
	// adb shell joins its arguments into a command line of the phone's shell: an ID is only a name.
	for _, id := range []string{"io.x;reboot", "io.x $(reboot)", "io.x`reboot`", "io.x|sh", "io.x\nreboot", "io.x&&reboot"} {
		errtest.Route(t, tl.Launch(ctx, "PIXEL1", id, nil), "Tool.Launch.AndroidLaunchArgInvalid")
	}
	if got := f.Launched(); len(got) != 1 {
		t.Errorf("launched %q", got)
	}
	errtest.Route(t, tl.Launch(errtest.Cancelled(), "PIXEL1", "io.example.notes", nil), "Tool.Launch.AndroidLaunchCancelled")
	f.Break("adb monkey", androidtest.BreakStart)
	errtest.Route(t, tl.Launch(ctx, "PIXEL1", "io.example.notes", nil), "Tool.Launch.AndroidLaunchStartFailed")
}
