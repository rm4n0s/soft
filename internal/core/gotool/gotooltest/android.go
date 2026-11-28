package gotooltest

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"sort"
	"testing"
)

// The fake Android tools (docs/SPEC.md §21.1): modules with the paths of Glutter and of
// golang.org/x/mobile whose commands write a fake APK (the format of android/androidtest) and
// record their arguments, built by the real Go command through go run.
const (
	// GlutterModule and MobileModule are the tools' module paths.
	GlutterModule = "github.com/rm4n0s/glutter"
	MobileModule  = "golang.org/x/mobile"
	// GlutterVersion is the oldest version of Glutter that Soft takes; GlutterOldVersion one
	// older; MobileVersion a version of golang.org/x/mobile.
	GlutterVersion    = "v1.17.16"
	GlutterOldVersion = "v1.17.0"
	MobileVersion     = "v0.0.0-20261101000000-abcdef123456"
	// EnvToolLog names the file the fake tools append a line to for each run: the tool's name,
	// its folder, the Android variables and its arguments.
	EnvToolLog = "SOFT_FAKE_TOOL_LOG"
	// EnvToolFail makes the fake tools fail when it is "1".
	EnvToolFail = "SOFT_FAKE_TOOL_FAIL"
	// EnvToolSleep makes the fake tools wait for an hour when it is "1", until they are killed.
	EnvToolSleep = "SOFT_FAKE_TOOL_SLEEP"
	// EnvToolNoApp makes the fake glutter-ios end well without writing the app when it is "1".
	EnvToolNoApp = "SOFT_FAKE_TOOL_NO_APP"
)

// fakeToolCommon is the part of both fake tools that records and fails.
const fakeToolCommon = `
func record(name string) {
	if os.Getenv("SOFT_FAKE_TOOL_SLEEP") == "1" {
		time.Sleep(time.Hour)
	}
	if path := os.Getenv("SOFT_FAKE_TOOL_LOG"); path != "" {
		dir, _ := os.Getwd()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil && name == "glutter-ios" {
			fmt.Fprintf(f, "%s dir=%s %s\n", name, dir, strings.Join(os.Args[1:], " "))
			f.Close()
		} else if err == nil {
			fmt.Fprintf(f, "%s dir=%s ANDROID_HOME=%s ANDROID_NDK_HOME=%s %s\n", name, dir, os.Getenv("ANDROID_HOME"),
				os.Getenv("ANDROID_NDK_HOME"), strings.Join(os.Args[1:], " "))
			f.Close()
		}
	}
	if os.Getenv("SOFT_FAKE_TOOL_FAIL") == "1" {
		fail(name + ": the build failed")
	}
}

func fail(text string) {
	fmt.Fprintln(os.Stderr, text)
	os.Exit(1)
}
`

// fakeGlutterAndroid is the main package of the fake glutter-android: build writes an APK of the
// -app-id, signed with the certificate of -cert, after checking that the key, the icon and the
// package are there.
const fakeGlutterAndroid = `package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

func main() {
	record("glutter-android")
	if len(os.Args) < 2 || os.Args[1] != "build" {
		fail("usage: glutter-android build ...")
	}
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	out, abi, id := fs.String("o", "", ""), fs.String("abi", "", ""), fs.String("app-id", "", "")
	label, icon, key, cert := fs.String("label", "", ""), fs.String("icon", "", ""), fs.String("key", "", ""), fs.String("cert", "", "")
	var permissions list
	fs.Var(&permissions, "permission", "")
	_ = fs.Parse(os.Args[2:])
	if fs.NArg() != 1 {
		fail("one package is needed")
	}
	if _, err := os.Stat(fs.Arg(0)); err != nil {
		fail("no package " + fs.Arg(0))
	}
	if _, err := os.ReadFile(*key); err != nil {
		fail("the key: " + err.Error())
	}
	data, err := os.ReadFile(*cert)
	if err != nil {
		fail("the certificate: " + err.Error())
	}
	block, _ := pem.Decode(data)
	if block == nil {
		fail("the certificate is not PEM")
	}
	if *icon != "" {
		if _, err := os.Stat(*icon); err != nil {
			fail("the icon: " + err.Error())
		}
	}
	sum := sha256.Sum256(block.Bytes)
	apk := "fake-apk\npackage: " + *id + "\nlabel: " + *label + "\nabi: " + *abi + "\npermissions: " + permissions.String() +
		"\nsigner: " + hex.EncodeToString(sum[:]) + "\n"
	if err := os.WriteFile(*out, []byte(apk), 0o644); err != nil {
		fail(err.Error())
	}
	fmt.Println("built", fs.Arg(0), "into", *out)
}
` + fakeToolCommon

// fakeGomobile is the main package of the fake gomobile: build writes an APK of the package of
// the AndroidManifest.xml in the package's folder (else org.golang.todo.<name>), signed with
// gomobile's own debug key.
const fakeGomobile = `package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	record("gomobile")
	if len(os.Args) < 2 || os.Args[1] != "build" {
		fail("usage: gomobile build ...")
	}
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	target, out := fs.String("target", "", ""), fs.String("o", "", "")
	_ = fs.Parse(os.Args[2:])
	if fs.NArg() != 1 || !strings.HasPrefix(*target, "android/") {
		fail("a package and an android target are needed")
	}
	id := "org.golang.todo." + filepath.Base(fs.Arg(0))
	if data, err := os.ReadFile(filepath.Join(fs.Arg(0), "AndroidManifest.xml")); err == nil {
		if _, after, ok := strings.Cut(string(data), "package=\""); ok {
			id, _, _ = strings.Cut(after, "\"")
		}
	}
	apk := "fake-apk\npackage: " + id + "\nabi: " + strings.TrimPrefix(*target, "android/") + "\nsigner: gomobile-debug\n"
	if err := os.WriteFile(*out, []byte(apk), 0o644); err != nil {
		fail(err.Error())
	}
}
` + fakeToolCommon

// glutterFiles are the files of the fake Glutter module.
func glutterFiles() map[string]string {
	return map[string]string{
		// A replace directive, as the real Glutter has (docs/SPEC.md D55): go run <tool>@<version>
		// refuses such a module, so the tools must run inside the application's module.
		"go.mod":                          "module " + GlutterModule + "\n\ngo 1.21\n\nreplace example.com/typesetting => ./third_party/typesetting\n",
		"foundation/foundation.go":        "package foundation\n\n// Version says that this is a fake.\nconst Version = \"fake\"\n",
		"cmd/glutter-android/main.go":     fakeGlutterAndroid,
		"cmd/glutter-android/README.fake": "The fake glutter-android of Soft's tests.\n",
		"cmd/glutter-ios/main.go":         fakeGlutterIOS,
	}
}

// mobileFiles are the files of the fake golang.org/x/mobile module.
func mobileFiles() map[string]string {
	return map[string]string{
		"go.mod":               "module " + MobileModule + "\n\ngo 1.21\n",
		"app/app.go":           "package app\n\n// Main runs f.\nfunc Main(f func()) { f() }\n",
		"cmd/gomobile/main.go": fakeGomobile,
	}
}

// AddAndroidTools puts the fake tools into the proxy: Glutter at GlutterVersion and
// GlutterOldVersion, and golang.org/x/mobile at MobileVersion.
func (p *Proxy) AddAndroidTools(t testing.TB) {
	t.Helper()
	p.Add(t, GlutterModule, GlutterOldVersion, glutterFiles())
	p.Add(t, GlutterModule, GlutterVersion, glutterFiles())
	p.Add(t, MobileModule, MobileVersion, mobileFiles())
}

// GoSum returns the go.sum lines of a module version whose files are files: the hash of its
// files and the hash of its go.mod, as the Go command computes them (h1).
func GoSum(module, version string, files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	hash := func(names []string, content func(string) string) string {
		h := sha256.New()
		for _, name := range names {
			sum := sha256.Sum256([]byte(content(name)))
			_, _ = fmt.Fprintf(h, "%x  %s\n", sum, name)
		}
		return "h1:" + base64.StdEncoding.EncodeToString(h.Sum(nil))
	}
	prefixed := make([]string, len(names))
	for i, name := range names {
		prefixed[i] = module + "@" + version + "/" + name
	}
	tree := hash(prefixed, func(name string) string { return files[name[len(module+"@"+version+"/"):]] })
	mod := hash([]string{"go.mod"}, func(string) string { return files["go.mod"] })
	return module + " " + version + " " + tree + "\n" + module + " " + version + "/go.mod " + mod + "\n"
}

// GlutterApp returns the files of a Glutter application module at "cmd/notes", for the computer
// and for android, with a 64-pixel PNG icon and the INTERNET permission, requiring Glutter at
// glutterVersion; and any extra files given, which replace those of the same name.
func GlutterApp(module, glutterVersion string, extra map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":            "module " + module + "\n\ngo 1.21\n\nrequire " + GlutterModule + " " + glutterVersion + "\n",
		"go.sum":            GoSum(GlutterModule, glutterVersion, glutterFiles()),
		"cmd/notes/main.go": "package main\n\nimport _ \"" + GlutterModule + "/foundation\"\n\nfunc main() {}\n",
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\nicon = \"packaging/notes-64.png\"\n" +
			"platforms = [\"linux\", \"android\"]\nandroid-permissions = [\"android.permission.INTERNET\"]\n",
		"packaging/notes-64.png": PNG(64),
	}
	maps.Copy(files, extra)
	return files
}

// MobileApp returns the files of a golang.org/x/mobile application module at "cmd/mob", for
// android only, with an AndroidManifest.xml that asks for INTERNET and CAMERA; and any extra
// files given, which replace those of the same name.
func MobileApp(module string, extra map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":          "module " + module + "\n\ngo 1.21\n\nrequire " + MobileModule + " " + MobileVersion + "\n",
		"go.sum":          GoSum(MobileModule, MobileVersion, mobileFiles()),
		"cmd/mob/main.go": "package main\n\nimport \"" + MobileModule + "/app\"\n\nfunc main() { app.Main(func() {}) }\n",
		"cmd/mob/AndroidManifest.xml": `<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="io.example.mob">
  <uses-permission android:name="android.permission.INTERNET"/>
  <uses-permission android:name="android.permission.CAMERA"/>
  <application android:label="Mob"/>
</manifest>
`,
		"soft.toml": "[[app]]\ncmd = \"./cmd/mob\"\nname = \"Mob\"\nid = \"io.example.mob\"\nplatforms = [\"android\"]\n",
	}
	maps.Copy(files, extra)
	return files
}

// PNG returns a square PNG of size pixels.
func PNG(size int) string {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := range size {
		img.Set(i, i, color.NRGBA{R: 200, A: 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img) // encoding an image in memory does not fail
	return buf.String()
}
