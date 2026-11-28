// Package androidtest fakes the programs of the Android SDK for tests: adb with its phones, their
// apps, states and refusals, zipalign and apksigner. Nothing reaches a phone, an emulator or the
// user's SDK. A fake APK is a text file (APK) that names its application ID, and that Sign marks
// with the digest of the certificate it was signed with.
package androidtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rm4n0s/soft/internal/core/android"
)

// Phone is a phone of the fake adb.
type Phone struct {
	// Serial and State are what adb devices -l says; Model, Release, SDK and ABIs what getprop says.
	Serial, State, Model, Release, SDK string
	ABIs                               []string
	// Getprop, when set, is the whole of what getprop prints, in place of the fields.
	Getprop string
}

// Pixel is a phone in state device, of Android 15, with the arm64 ABIs.
func Pixel(serial string) Phone {
	return Phone{Serial: serial, State: android.StateDevice, Model: "Pixel 9", Release: "15", SDK: "35",
		ABIs: []string{"arm64-v8a", "armeabi-v7a", "armeabi"}}
}

// installed is an app on a phone: the digest of the certificate it was signed with.
type installed struct {
	signer string
}

// Fake is a Runner that answers like adb, zipalign and apksigner.
type Fake struct {
	mu     sync.Mutex
	phones []Phone
	apps   map[string]map[string]installed
	// refusals are the phones' refusals of an install, by application ID: a reason such as
	// INSTALL_FAILED_OLDER_SDK.
	refusals map[string]string
	broken   map[string]string
	calls    []string
	devices  string
	launched []string
}

// Launched returns the apps started on the phones, each as "<serial> <id>".
func (f *Fake) Launched() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.launched)
}

// New returns a fake with the phones.
func New(phones ...Phone) *Fake {
	return &Fake{phones: phones, apps: map[string]map[string]installed{}, refusals: map[string]string{}, broken: map[string]string{}}
}

// SetPhones replaces the phones.
func (f *Fake) SetPhones(phones ...Phone) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.phones = phones
}

// SetDevices makes adb devices -l print text, in place of the phones' lines.
func (f *Fake) SetDevices(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devices = text
}

// SetApps puts apps on a phone, as another program installed them (signed by nobody Soft knows).
func (f *Fake) SetApps(serial string, ids ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		f.app(serial)[id] = installed{signer: "someone-else"}
	}
}

// Forget takes an app off a phone, as its owner removing it there would.
func (f *Fake) Forget(serial, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.apps[serial], id)
}

// app returns the apps of a phone. f.mu is held.
func (f *Fake) app(serial string) map[string]installed {
	if f.apps[serial] == nil {
		f.apps[serial] = map[string]installed{}
	}
	return f.apps[serial]
}

// Apps returns the application IDs on a phone, sorted.
func (f *Fake) Apps(serial string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for id := range f.apps[serial] {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Refuse makes the phones refuse to install the app of id, with reason.
func (f *Fake) Refuse(id, reason string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refusals[id] = reason
}

// The ways Break breaks a command.
const (
	// BreakStart makes the command fail to start.
	BreakStart = "start"
	// BreakExit makes the command run and fail.
	BreakExit = "exit"
)

// Break breaks a command, named by its program and its first argument that is not -s and a
// serial: "adb devices", "adb getprop", "adb pm", "adb install", "adb uninstall", "zipalign",
// "apksigner sign", "apksigner verify".
func (f *Fake) Break(command, how string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken[command] = how
}

// Calls returns the commands run, each as its program's name and its arguments.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// exitError is the error of a fake program that failed, as the operating system says it.
type exitError struct{}

func (exitError) Error() string { return "exit status 1" }

// errExit is the error of a fake program that failed.
var errExit error = exitError{}

// Run answers the command like the SDK's program of its name would.
func (f *Fake) Run(ctx context.Context, c android.Command, out android.Output) android.Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	program := filepath.Base(c.Path)
	f.calls = append(f.calls, strings.Join(append([]string{program}, c.Args...), " "))
	if err := ctx.Err(); err != nil {
		return android.Result{ExitErr: err}
	}
	args := c.Args
	serial := ""
	if program == "adb" && len(args) >= 2 && args[0] == "-s" {
		serial, args = args[1], args[2:]
	}
	name := program
	if len(args) > 0 {
		name += " " + args[0]
		if program == "adb" && args[0] == "shell" && len(args) > 1 {
			name = "adb " + args[1]
		}
	}
	if program == "zipalign" {
		name = "zipalign"
	}
	switch f.broken[name] {
	case BreakStart:
		return android.Result{StartErr: os.ErrNotExist}
	case BreakExit:
		return android.Result{Tail: name + ": it broke", ExitErr: errExit}
	}
	switch program {
	case "adb":
		return f.adb(serial, args)
	case "zipalign":
		return f.zipalign(args)
	case "apksigner":
		return f.apksigner(args)
	}
	return android.Result{StartErr: os.ErrNotExist}
}

// phone returns the phone of a serial.
func (f *Fake) phone(serial string) (Phone, bool) {
	for _, p := range f.phones {
		if p.Serial == serial {
			return p, true
		}
	}
	return Phone{}, false
}

// adb answers adb's commands.
func (f *Fake) adb(serial string, args []string) android.Result {
	if len(args) == 2 && args[0] == "devices" && args[1] == "-l" {
		if f.devices != "" {
			return android.Result{Stdout: []byte(f.devices)}
		}
		var b strings.Builder
		b.WriteString("List of devices attached\n")
		for _, p := range f.phones {
			b.WriteString(p.Serial + "\t" + p.State + " usb:1-1 product:x model:" + strings.ReplaceAll(p.Model, " ", "_") + " transport_id:1\n")
		}
		return android.Result{Stdout: []byte(b.String())}
	}
	p, ok := f.phone(serial)
	switch {
	case !ok:
		return android.Result{Tail: "adb: device '" + serial + "' not found", ExitErr: errExit}
	case p.State != android.StateDevice:
		return android.Result{Tail: "adb: device " + p.State, ExitErr: errExit}
	}
	switch {
	case slices.Equal(args, []string{"shell", "getprop"}):
		if p.Getprop != "" {
			return android.Result{Stdout: []byte(p.Getprop)}
		}
		text := "[ro.product.model]: [" + p.Model + "]\n[ro.build.version.release]: [" + p.Release + "]\n" +
			"[ro.build.version.sdk]: [" + p.SDK + "]\n[ro.product.cpu.abilist]: [" + strings.Join(p.ABIs, ",") + "]\n"
		return android.Result{Stdout: []byte(text)}
	case slices.Equal(args, []string{"shell", "pm", "list", "packages"}):
		var b strings.Builder
		b.WriteString("package:android\npackage:com.android.settings\n")
		for _, id := range sortedKeys(f.apps[serial]) {
			b.WriteString("package:" + id + "\n")
		}
		return android.Result{Stdout: []byte(b.String())}
	case len(args) == 3 && args[0] == "install" && args[1] == "-r":
		return f.install(serial, args[2])
	case len(args) == 7 && args[0] == "shell" && args[1] == "monkey" && args[2] == "-p" && args[4] == "-c" &&
		args[5] == "android.intent.category.LAUNCHER" && args[6] == "1":
		if _, ok := f.apps[serial][args[3]]; !ok {
			return android.Result{Stdout: []byte("  bash arg: -p\n  bash arg: " + args[3] + "\n** No activities found to run, monkey aborted.\n"), ExitErr: errExit}
		}
		f.launched = append(f.launched, serial+" "+args[3])
		return android.Result{Stdout: []byte("  bash arg: -p\nEvents injected: 1\n## Network stats: elapsed time=12ms\n")}
	case len(args) == 2 && args[0] == "uninstall":
		if _, ok := f.apps[serial][args[1]]; !ok {
			return android.Result{Stdout: []byte("Failure [DELETE_FAILED_INTERNAL_ERROR]\n"), ExitErr: errExit}
		}
		delete(f.apps[serial], args[1])
		return android.Result{Stdout: []byte("Success\n")}
	}
	return android.Result{Tail: "adb: unknown command " + strings.Join(args, " "), ExitErr: errExit}
}

// install installs a fake APK on a phone, refusing it as a phone would.
func (f *Fake) install(serial, path string) android.Result {
	data, err := os.ReadFile(path)
	if err != nil {
		return android.Result{Tail: "adb: failed to stat " + path + ": No such file or directory", ExitErr: errExit}
	}
	id, signer := readAPK(data)
	failure := func(reason string) android.Result {
		return android.Result{Stdout: []byte("Performing Streamed Install\nadb: failed to install " + path + ": Failure [" + reason + "]\n"), ExitErr: errExit}
	}
	old, had := f.apps[serial][id]
	switch {
	case id == "":
		return failure("INSTALL_PARSE_FAILED_NOT_APK: Failed to parse " + path)
	case signer == "":
		return failure("INSTALL_PARSE_FAILED_NO_CERTIFICATES: Failed to collect certificates from " + path)
	case f.refusals[id] != "":
		return failure(f.refusals[id] + ": refused by the fake phone")
	case had && old.signer != signer:
		return failure("INSTALL_FAILED_UPDATE_INCOMPATIBLE: Existing package " + id + " signatures do not match newer version; ignoring!")
	}
	f.app(serial)[id] = installed{signer: signer}
	return android.Result{Stdout: []byte("Performing Streamed Install\nSuccess\n")}
}

// zipalign answers zipalign -p -f 4 <in> <out>: out is in, marked as aligned.
func (f *Fake) zipalign(args []string) android.Result {
	if len(args) != 5 || args[0] != "-p" || args[1] != "-f" || args[2] != "4" {
		return android.Result{Tail: "zipalign: bad arguments", ExitErr: errExit}
	}
	data, err := os.ReadFile(args[3])
	if err != nil {
		return android.Result{Tail: "Unable to open '" + args[3] + "' as zip archive", ExitErr: errExit}
	}
	if err := os.WriteFile(args[4], append(data, []byte("aligned\n")...), 0o600); err != nil {
		return android.Result{Tail: err.Error(), ExitErr: errExit}
	}
	return android.Result{}
}

// apksigner answers apksigner sign --key <key> --cert <cert> <apk> and
// apksigner verify --print-certs <apk>.
func (f *Fake) apksigner(args []string) android.Result {
	switch {
	case len(args) == 6 && args[0] == "sign" && args[1] == "--key" && args[3] == "--cert":
		if _, err := os.ReadFile(args[2]); err != nil {
			return android.Result{Tail: "Failed to load signer: " + err.Error(), ExitErr: errExit}
		}
		certPEM, err := os.ReadFile(args[4])
		if err != nil {
			return android.Result{Tail: "Failed to load signer: " + err.Error(), ExitErr: errExit}
		}
		digest, err := certDigest(certPEM)
		if err != nil {
			return android.Result{Tail: "Failed to load signer: " + err.Error(), ExitErr: errExit}
		}
		data, err := os.ReadFile(args[5])
		if err != nil {
			return android.Result{Tail: err.Error(), ExitErr: errExit}
		}
		var kept []string
		for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			if !strings.HasPrefix(line, "signer: ") {
				kept = append(kept, line) // a new signature replaces the old one
			}
		}
		kept = append(kept, "signer: "+digest)
		if err := os.WriteFile(args[5], []byte(strings.Join(kept, "\n")+"\n"), 0o600); err != nil {
			return android.Result{Tail: err.Error(), ExitErr: errExit}
		}
		return android.Result{}
	case len(args) == 3 && args[0] == "verify" && args[1] == "--print-certs":
		data, err := os.ReadFile(args[2])
		if err != nil {
			return android.Result{Tail: err.Error(), ExitErr: errExit}
		}
		_, signer := readAPK(data)
		if signer == "" {
			return android.Result{Tail: "DOES NOT VERIFY\nERROR: Missing META-INF/MANIFEST.MF", ExitErr: errExit}
		}
		return android.Result{Stdout: []byte("Signer #1 certificate DN: CN=Soft Android key\nSigner #1 certificate SHA-256 digest: " + signer +
			"\nSigner #1 certificate SHA-1 digest: 0000000000000000000000000000000000000000\n")}
	}
	return android.Result{Tail: "apksigner: bad arguments", ExitErr: errExit}
}

// certDigest returns the SHA-256 digest, in lowercase hex, of the certificate in PEM text.
func certDigest(certPEM []byte) (string, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", exitError{}
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:]), nil
}

// APK is a fake APK of the application ID id, unsigned.
func APK(id string) []byte {
	return []byte("fake-apk\npackage: " + id + "\n")
}

// readAPK reads the application ID and the signer of a fake APK.
func readAPK(data []byte) (id, signer string) {
	if !bytes.HasPrefix(data, []byte("fake-apk\n")) {
		return "", ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "package: "); ok {
			id = v
		}
		if v, ok := strings.CutPrefix(line, "signer: "); ok {
			signer = v
		}
	}
	return id, signer
}

// Signer returns the digest of the certificate that signed a fake APK; empty when unsigned.
func Signer(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, signer := readAPK(data)
	return signer
}

// sortedKeys returns the keys of a map, sorted.
func sortedKeys(m map[string]installed) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// SDK makes a fake SDK under t.TempDir(): empty programs where Find looks for them, a version of
// the build-tools and of the NDK, and a java in a folder of its own. It returns the SDK's folder
// and the folder of java, for PATH.
func SDK(t *testing.T) (dir, javaDir string) {
	t.Helper()
	root := t.TempDir()
	dir, javaDir = filepath.Join(root, "Sdk"), filepath.Join(root, "jdk", "bin")
	for _, p := range []string{"platform-tools/adb", "build-tools/35.0.0/zipalign", "build-tools/35.0.0/apksigner"} {
		program(t, filepath.Join(dir, p))
	}
	program(t, filepath.Join(javaDir, "java"))
	file(t, filepath.Join(dir, "ndk", "27.0.12077973", "source.properties"), "Pkg.Revision = 27.0.12077973\n")
	return dir, javaDir
}

// program writes an empty executable file.
func program(t *testing.T, path string) {
	t.Helper()
	file(t, path, "#!/bin/false\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// file writes a file and its folders.
func file(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
