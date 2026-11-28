// Package android runs the programs of the Android SDK for Soft (docs/SPEC.md §7.4, §21): it
// finds the SDK, lists the phones that adb sees and the apps on them, installs and uninstalls an
// APK, aligns and signs one, and says which certificate signed it. It is the only package that
// starts adb, zipalign and apksigner (docs/SPEC.md §4.2 rule 6). What a phone says is hostile
// text: it is bounded and made safe before it leaves this package.
package android

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of this package's errors.
const (
	TagSDKDirNotAbsolute    = "AndroidSDKDirNotAbsolute"
	TagSDKMissing           = "AndroidSDKMissing"
	TagPhonesStartFailed    = "AndroidPhonesStartFailed"
	TagPhonesFailed         = "AndroidPhonesFailed"
	TagPhonesCancelled      = "AndroidPhonesCancelled"
	TagPropsStartFailed     = "AndroidPropsStartFailed"
	TagPropsFailed          = "AndroidPropsFailed"
	TagPropsCancelled       = "AndroidPropsCancelled"
	TagInstalledArgInvalid  = "AndroidInstalledArgInvalid"
	TagInstalledStartFailed = "AndroidInstalledStartFailed"
	TagInstalledFailed      = "AndroidInstalledFailed"
	TagInstalledCancelled   = "AndroidInstalledCancelled"
	TagInstallArgInvalid    = "AndroidInstallArgInvalid"
	TagInstallStartFailed   = "AndroidInstallStartFailed"
	TagInstallRefused       = "AndroidInstallRefused"
	TagInstallFailed        = "AndroidInstallFailed"
	TagInstallCancelled     = "AndroidInstallCancelled"
	TagUninstallArgInvalid  = "AndroidUninstallArgInvalid"
	TagUninstallStartFailed = "AndroidUninstallStartFailed"
	TagUninstallRefused     = "AndroidUninstallRefused"
	TagUninstallFailed      = "AndroidUninstallFailed"
	TagUninstallCancelled   = "AndroidUninstallCancelled"
	TagAlignArgInvalid      = "AndroidAlignArgInvalid"
	TagAlignStartFailed     = "AndroidAlignStartFailed"
	TagAlignFailed          = "AndroidAlignFailed"
	TagAlignCancelled       = "AndroidAlignCancelled"
	TagSignArgInvalid       = "AndroidSignArgInvalid"
	TagSignStartFailed      = "AndroidSignStartFailed"
	TagSignFailed           = "AndroidSignFailed"
	TagSignCancelled        = "AndroidSignCancelled"
	TagSignerArgInvalid     = "AndroidSignerArgInvalid"
	TagSignerStartFailed    = "AndroidSignerStartFailed"
	TagSignerFailed         = "AndroidSignerFailed"
	TagSignerCancelled      = "AndroidSignerCancelled"
	TagSignerMissing        = "AndroidSignerMissing"
	TagLaunchArgInvalid     = "AndroidLaunchArgInvalid"
	TagLaunchStartFailed    = "AndroidLaunchStartFailed"
	TagLaunchFailed         = "AndroidLaunchFailed"
	TagLaunchCancelled      = "AndroidLaunchCancelled"
)

// Limits of what is read of the SDK's programs and of a phone (docs/SPEC.md §7.4, §17).
const (
	// MaxLineBytes is the length a line of output is cut to.
	MaxLineBytes = 4096
	// MaxTailBytes is how much of the end of the output is kept for an error's metadata.
	MaxTailBytes = 16 << 10
	// MaxAnswerBytes bounds what is read from standard output.
	MaxAnswerBytes = 1 << 20
	// MaxPhones is the most phones Phones lists.
	MaxPhones = 32
	// MaxApps is the most application IDs Installed reads of a phone.
	MaxApps = 10000
	// MaxABIs is the most ABIs of a phone that are kept.
	MaxABIs = 8
	// maxPhoneText bounds a text of a phone: its model, its Android version, a refusal's words.
	maxPhoneText = 100
	// maxReasonText bounds the words of a refusal.
	maxReasonText = 300
)

// The states of a phone, as adb says them (docs/SPEC.md §21.2). A state adb gives that is none
// of these is StateOffline: the phone cannot be used.
const (
	StateDevice       = "device"
	StateUnauthorized = "unauthorized"
	StateOffline      = "offline"
)

// The ABIs the Android tools build for, in the order they are chosen (docs/SPEC.md §21.2).
const (
	ABIArm64 = "arm64-v8a"
	ABIx8664 = "x86_64"
)

// Output receives the lines an SDK program prints, one at a time, already made safe to show
// (sanitize.Display). It may be nil.
type Output func(line string)

// Command is a program of the SDK to run.
type Command struct {
	// Path is the program's path; Args its arguments.
	Path string
	Args []string
	// Dir is the folder it runs in.
	Dir string
}

// Result is what a run of a program gave.
type Result struct {
	// Stdout is its standard output, at most MaxAnswerBytes.
	Stdout []byte
	// Tail is the end of its standard error, made safe, at most MaxTailBytes.
	Tail string
	// StartErr is the operating system's error when the program could not be started.
	StartErr error
	// ExitErr is the error of a program that ran and failed (or was killed).
	ExitErr error
}

// Runner runs the programs of the SDK. Exec starts them; android/androidtest fakes them.
type Runner interface {
	// Run runs the command, giving each line it prints on standard error to out, until it ends
	// or ctx ends, when the program and everything it started are killed.
	Run(ctx context.Context, c Command, out Output) Result
}

// Tool is the Android SDK and how its programs are run.
type Tool struct {
	// SDK is where the programs are.
	SDK SDK
	// Runner runs them.
	Runner Runner
	// WorkDir is the folder they run in.
	WorkDir string
}

// run runs a program of the SDK in the work folder.
func (t Tool) run(ctx context.Context, path string, out Output, args ...string) Result {
	return t.Runner.Run(ctx, Command{Path: path, Args: args, Dir: t.WorkDir}, out)
}

// SDKDir returns the folder of the Android SDK by docs/SPEC.md §5.1: explicit (--android-sdk)
// when given, else SOFT_ANDROID_SDK, else ANDROID_HOME, else ANDROID_SDK_ROOT, else defaultSDK in
// the home folder (Android Studio's folder: ~/Android/Sdk, on macOS ~/Library/Android/sdk).
// The first two must be absolute paths; a relative ANDROID_HOME or ANDROID_SDK_ROOT is ignored.
// It is empty when none is set and HOME is not either.
func SDKDir(explicit string, env storage.Env) (string, error) {
	for _, dir := range []string{explicit, env[storage.EnvAndroidSDK]} {
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			return "", errors.New(TagSDKDirNotAbsolute, "the Android SDK given by --android-sdk or SOFT_ANDROID_SDK must be an absolute path", "dir", dir)
		}
		return filepath.Clean(dir), nil
	}
	for _, name := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if dir := env[name]; filepath.IsAbs(dir) {
			return filepath.Clean(dir), nil
		}
	}
	if home := env["HOME"]; filepath.IsAbs(home) {
		return filepath.Join(home, defaultSDK), nil
	}
	return "", nil
}

// SDK is what was found of the Android SDK: the path of each program, empty when it is missing.
type SDK struct {
	// Dir is the SDK's folder.
	Dir string
	// ADB is platform-tools/adb.
	ADB string
	// Zipalign and Apksigner are those of the highest version under build-tools/.
	Zipalign, Apksigner string
	// NDK is ANDROID_NDK_HOME when it is set, else the highest version under ndk/.
	NDK string
	// Java is java in PATH: apksigner runs on it.
	Java string
}

// Part is a part of the SDK that an operation needs.
type Part int

// The parts of the SDK.
const (
	// PartADB is adb, which talks to the phones.
	PartADB Part = iota
	// PartBuildTools are zipalign and apksigner.
	PartBuildTools
	// PartNDK is the NDK, which compiles for the phone.
	PartNDK
	// PartJava is java, which apksigner runs on.
	PartJava
)

// Find looks for the programs of the SDK in dir, and for java in the PATH of env. It returns
// what it found; Check says what is missing.
func Find(dir string, env storage.Env) SDK {
	sdk := SDK{Dir: dir}
	if dir != "" {
		if path := filepath.Join(dir, "platform-tools", "adb"); executable(path) {
			sdk.ADB = path
		}
		if tools := highest(filepath.Join(dir, "build-tools"), func(d string) bool {
			return executable(filepath.Join(d, "zipalign")) && executable(filepath.Join(d, "apksigner"))
		}); tools != "" {
			sdk.Zipalign, sdk.Apksigner = filepath.Join(tools, "zipalign"), filepath.Join(tools, "apksigner")
		}
		sdk.NDK = highest(filepath.Join(dir, "ndk"), isNDK)
	}
	if ndk := env["ANDROID_NDK_HOME"]; filepath.IsAbs(ndk) && isNDK(ndk) {
		sdk.NDK = filepath.Clean(ndk)
	}
	for _, d := range filepath.SplitList(env["PATH"]) {
		if !filepath.IsAbs(d) {
			continue // a relative folder of PATH would depend on where Soft was started
		}
		if path := filepath.Join(d, "java"); executable(path) {
			sdk.Java = path
			break
		}
	}
	return sdk
}

// Check returns AndroidSDKMissing when a part of the SDK the operation needs is missing; the
// error names each part and the sdkmanager package that gives it.
func (s SDK) Check(parts ...Part) error {
	var missing, packages []string
	for _, p := range parts {
		switch {
		case p == PartADB && s.ADB == "":
			missing, packages = append(missing, "adb"), append(packages, "platform-tools")
		case p == PartBuildTools && (s.Zipalign == "" || s.Apksigner == ""):
			missing, packages = append(missing, "zipalign and apksigner"), append(packages, "build-tools;<version>")
		case p == PartNDK && s.NDK == "":
			missing, packages = append(missing, "the NDK"), append(packages, "ndk;<version>")
		case p == PartJava && s.Java == "":
			missing, packages = append(missing, "java"), append(packages, "a Java runtime in PATH (not an sdkmanager package)")
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return errors.New(TagSDKMissing, "the Android SDK lacks what the operation needs", "dir", s.Dir,
		"missing", strings.Join(missing, ", "), "packages", strings.Join(packages, ", "))
}

// executable says whether path is a regular file that somebody may run.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// isNDK says whether dir is an NDK: a folder with its source.properties.
func isNDK(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "source.properties"))
	return err == nil && info.Mode().IsRegular()
}

// highest returns the folder of the highest version under dir for which ok holds; empty when
// there is none.
func highest(dir string, ok func(string) bool) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var versions []string
	for _, e := range entries {
		if e.IsDir() && ok(filepath.Join(dir, e.Name())) {
			versions = append(versions, e.Name())
		}
	}
	if len(versions) == 0 {
		return ""
	}
	return filepath.Join(dir, slices.MaxFunc(versions, compareVersions))
}

// compareVersions orders folder names such as 35.0.0, 36.0.0-rc1 and 27.0.12077973 by their
// numbers, part by part; a name with a suffix comes before the same numbers without one.
func compareVersions(a, b string) int {
	numsA, restA := versionNumbers(a)
	numsB, restB := versionNumbers(b)
	if c := slices.Compare(numsA, numsB); c != 0 {
		return c
	}
	switch {
	case restA == restB:
		return 0
	case restA == "":
		return 1
	case restB == "":
		return -1
	}
	return strings.Compare(restA, restB)
}

// versionNumbers returns the numbers of a version's dotted parts, and what follows them.
func versionNumbers(v string) ([]int, string) {
	var nums []int
	for v != "" {
		end := strings.IndexFunc(v, func(r rune) bool { return r < '0' || r > '9' })
		if end == 0 {
			break
		}
		if end < 0 {
			end = len(v)
		}
		n, err := strconv.Atoi(v[:end])
		if err != nil {
			break
		}
		nums = append(nums, n)
		v = v[end:]
		if !strings.HasPrefix(v, ".") {
			break
		}
		v = v[1:]
	}
	return nums, v
}

// Phone is a phone that adb sees.
type Phone struct {
	// Serial is how adb names it.
	Serial string
	// State is StateDevice, StateUnauthorized or StateOffline.
	State string
	// Model, Release (the Android version), API (the API level) and ABIs are known only for a
	// phone in StateDevice. The texts are made safe.
	Model, Release string
	API            int
	ABIs           []string
}

// Supported says whether the tools can build for the phone: it has a 64-bit ABI they know.
func (p Phone) Supported() bool {
	return slices.Contains(p.ABIs, ABIArm64) || slices.Contains(p.ABIs, ABIx8664)
}

// validSerial matches a serial Soft gives to adb: letters, digits, ".", "_", ":" and "-", not
// starting with "-" (an emulator is emulator-5554, a phone over the network 192.168.1.2:5555).
var validSerial = regexp.MustCompile(`^[A-Za-z0-9._:][A-Za-z0-9._:-]{0,99}$`)

// ValidSerial says whether s is a serial Soft gives to adb.
func ValidSerial(s string) bool { return validSerial.MatchString(s) }

// validAppID matches an application ID as a phone lists it: a letter, then letters, digits, "_"
// and ".". The system's own "android" is one.
var validAppID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]{0,254}$`)

// validABI matches an ABI's name.
var validABI = regexp.MustCompile(`^[a-z0-9_-]{1,20}$`)

// Phones lists the phones adb sees, at most MaxPhones, and asks each one in StateDevice for its
// model, Android version, API level and ABIs.
func (t Tool) Phones(ctx context.Context, out Output) ([]Phone, error) {
	res := t.run(ctx, t.SDK.ADB, out, "devices", "-l")
	switch {
	case ctx.Err() != nil:
		return nil, errors.NewErr(TagPhonesCancelled, ctx.Err())
	case res.StartErr != nil:
		return nil, errors.NewErr(TagPhonesStartFailed, res.StartErr).SetMetadata("path", t.SDK.ADB)
	case res.ExitErr != nil:
		return nil, errors.NewErr(TagPhonesFailed, res.ExitErr).SetMetadata("output", res.Tail)
	}
	phones := parseDevices(res.Stdout)
	for i := range phones {
		if phones[i].State != StateDevice {
			continue
		}
		props := t.run(ctx, t.SDK.ADB, out, "-s", phones[i].Serial, "shell", "getprop")
		switch {
		case ctx.Err() != nil:
			return nil, errors.NewErr(TagPropsCancelled, ctx.Err()).SetMetadata("serial", phones[i].Serial)
		case props.StartErr != nil:
			return nil, errors.NewErr(TagPropsStartFailed, props.StartErr).SetMetadata("path", t.SDK.ADB)
		case props.ExitErr != nil:
			return nil, errors.NewErr(TagPropsFailed, props.ExitErr).SetMetadata("serial", phones[i].Serial, "output", props.Tail)
		}
		readProps(&phones[i], props.Stdout)
	}
	return phones, nil
}

// parseDevices reads what adb devices -l prints: a line for each phone, its serial and its state
// first. Lines that are not a phone's, and serials Soft would not give back to adb, are left out.
func parseDevices(stdout []byte) []Phone {
	var phones []Phone
	for _, line := range strings.Split(string(stdout), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !ValidSerial(fields[0]) || strings.HasPrefix(line, "List of devices") {
			continue
		}
		if slices.ContainsFunc(phones, func(p Phone) bool { return p.Serial == fields[0] }) {
			continue
		}
		state := fields[1]
		if state != StateDevice && state != StateUnauthorized {
			state = StateOffline // also "no permissions", "recovery", "sideload": not usable
		}
		phones = append(phones, Phone{Serial: fields[0], State: state})
		if len(phones) == MaxPhones {
			break
		}
	}
	return phones
}

// readProps reads the properties of a phone from what getprop prints: "[name]: [value]" lines.
func readProps(p *Phone, stdout []byte) {
	for _, line := range strings.Split(string(stdout), "\n") {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "]: [")
		if !ok || !strings.HasPrefix(name, "[") || !strings.HasSuffix(value, "]") {
			continue
		}
		name, value = name[1:], value[:len(value)-1]
		switch name {
		case "ro.product.model":
			p.Model = sanitize.Display(value, maxPhoneText)
		case "ro.build.version.release":
			p.Release = sanitize.Display(value, maxPhoneText)
		case "ro.build.version.sdk":
			if n, err := strconv.Atoi(value); err == nil && n > 0 && n < 1000 {
				p.API = n
			}
		case "ro.product.cpu.abilist":
			p.ABIs = nil
			for _, abi := range strings.Split(value, ",") {
				if validABI.MatchString(abi) && !slices.Contains(p.ABIs, abi) && len(p.ABIs) < MaxABIs {
					p.ABIs = append(p.ABIs, abi)
				}
			}
		}
	}
}

// Installed returns the application IDs on the phone, at most MaxApps.
func (t Tool) Installed(ctx context.Context, serial string, out Output) (map[string]bool, error) {
	if !ValidSerial(serial) {
		return nil, errors.New(TagInstalledArgInvalid, "the serial is not one Soft gives to adb", "serial", serial)
	}
	res := t.run(ctx, t.SDK.ADB, out, "-s", serial, "shell", "pm", "list", "packages")
	switch {
	case ctx.Err() != nil:
		return nil, errors.NewErr(TagInstalledCancelled, ctx.Err()).SetMetadata("serial", serial)
	case res.StartErr != nil:
		return nil, errors.NewErr(TagInstalledStartFailed, res.StartErr).SetMetadata("path", t.SDK.ADB)
	case res.ExitErr != nil:
		return nil, errors.NewErr(TagInstalledFailed, res.ExitErr).SetMetadata("serial", serial, "output", res.Tail)
	}
	ids := map[string]bool{}
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		id, ok := strings.CutPrefix(strings.TrimSpace(line), "package:")
		if ok && validAppID.MatchString(id) && len(ids) < MaxApps {
			ids[id] = true
		}
	}
	return ids, nil
}

// validReason matches a refusal's code, such as INSTALL_FAILED_OLDER_SDK.
var validReason = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,79}$`)

// failureReason finds the phone's reason in what adb printed about a refusal:
// "Failure [INSTALL_FAILED_OLDER_SDK: ...]" gives INSTALL_FAILED_OLDER_SDK and the words in the
// brackets, made safe. ok is false when adb printed no Failure.
func failureReason(text string) (code, words string, ok bool) {
	_, after, found := strings.Cut(text, "Failure [")
	if !found {
		return "", "", false
	}
	inside, _, _ := strings.Cut(after, "]")
	words = sanitize.Display(strings.TrimSpace(inside), maxReasonText)
	code, _, _ = strings.Cut(inside, ":")
	if !validReason.MatchString(code) {
		code = ""
	}
	return code, words, true
}

// refusalWords says why a phone refused an install, from its reason (docs/SPEC.md §21.4 step 6):
// the reasons a user can act on in words, the others in the phone's own.
func refusalWords(code, words string) string {
	switch code {
	case "INSTALL_FAILED_UPDATE_INCOMPATIBLE":
		return "the app on the phone was signed with another key. Remove it from the phone first, which loses its data, or import the key it was signed with"
	case "INSTALL_FAILED_OLDER_SDK":
		return "the phone's Android is too old for the app"
	case "INSTALL_FAILED_INSUFFICIENT_STORAGE":
		return "the phone has no room left for the app"
	}
	return strings.TrimSuffix(words, ".")
}

// Install installs the APK at apk on the phone, replacing the app of its ID and keeping its data
// (adb install -r). The phone's refusal is AndroidInstallRefused, with its reason.
func (t Tool) Install(ctx context.Context, serial, apk string, out Output) error {
	if !ValidSerial(serial) || !filepath.IsAbs(apk) {
		return errors.New(TagInstallArgInvalid, "the serial or the APK is not one Soft gives to adb", "serial", serial, "apk", apk)
	}
	res := t.run(ctx, t.SDK.ADB, out, "-s", serial, "install", "-r", apk)
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagInstallCancelled, ctx.Err()).SetMetadata("serial", serial)
	case res.StartErr != nil:
		return errors.NewErr(TagInstallStartFailed, res.StartErr).SetMetadata("path", t.SDK.ADB)
	}
	if code, words, ok := failureReason(string(res.Stdout) + "\n" + res.Tail); ok {
		return errors.New(TagInstallRefused, "the phone refused the app", "serial", serial, "reason", code, "words", words, "why", refusalWords(code, words))
	}
	if res.ExitErr != nil {
		return errors.NewErr(TagInstallFailed, res.ExitErr).SetMetadata("serial", serial, "output", res.Tail)
	}
	return nil
}

// Uninstall removes the app of the ID from the phone, with its data. The phone's refusal (such as
// an app that is not there) is AndroidUninstallRefused, with its reason.
func (t Tool) Uninstall(ctx context.Context, serial, id string, out Output) error {
	if !ValidSerial(serial) || !validAppID.MatchString(id) {
		return errors.New(TagUninstallArgInvalid, "the serial or the application ID is not one Soft gives to adb", "serial", serial, "id", id)
	}
	res := t.run(ctx, t.SDK.ADB, out, "-s", serial, "uninstall", id)
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagUninstallCancelled, ctx.Err()).SetMetadata("serial", serial, "id", id)
	case res.StartErr != nil:
		return errors.NewErr(TagUninstallStartFailed, res.StartErr).SetMetadata("path", t.SDK.ADB)
	}
	if code, words, ok := failureReason(string(res.Stdout) + "\n" + res.Tail); ok {
		return errors.New(TagUninstallRefused, "the phone refused to remove the app", "serial", serial, "id", id, "reason", code, "words", words)
	}
	if res.ExitErr != nil {
		return errors.NewErr(TagUninstallFailed, res.ExitErr).SetMetadata("serial", serial, "id", id, "output", res.Tail)
	}
	return nil
}

// Align aligns the APK at in into out, which it replaces (zipalign -p -f 4).
func (t Tool) Align(ctx context.Context, in, out string, output Output) error {
	if !filepath.IsAbs(in) || !filepath.IsAbs(out) {
		return errors.New(TagAlignArgInvalid, "the APKs of zipalign must be absolute paths", "in", in, "out", out)
	}
	res := t.run(ctx, t.SDK.Zipalign, output, "-p", "-f", "4", in, out)
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagAlignCancelled, ctx.Err())
	case res.StartErr != nil:
		return errors.NewErr(TagAlignStartFailed, res.StartErr).SetMetadata("path", t.SDK.Zipalign)
	case res.ExitErr != nil:
		return errors.NewErr(TagAlignFailed, res.ExitErr).SetMetadata("apk", in, "output", res.Tail)
	}
	return nil
}

// Sign signs the APK at apk in place with the PKCS#8 key and the certificate in the files key and
// cert (apksigner sign), replacing any signature it had.
func (t Tool) Sign(ctx context.Context, apk, key, cert string, out Output) error {
	if !filepath.IsAbs(apk) || !filepath.IsAbs(key) || !filepath.IsAbs(cert) {
		return errors.New(TagSignArgInvalid, "the files of apksigner must be absolute paths", "apk", apk)
	}
	res := t.run(ctx, t.SDK.Apksigner, out, "sign", "--key", key, "--cert", cert, apk)
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagSignCancelled, ctx.Err())
	case res.StartErr != nil:
		return errors.NewErr(TagSignStartFailed, res.StartErr).SetMetadata("path", t.SDK.Apksigner)
	case res.ExitErr != nil:
		return errors.NewErr(TagSignFailed, res.ExitErr).SetMetadata("apk", apk, "output", res.Tail)
	}
	return nil
}

// signerLine is the line of apksigner verify --print-certs that gives the first signer's
// certificate digest.
var signerLine = regexp.MustCompile(`(?m)^Signer #1 certificate SHA-256 digest: ([0-9a-f]{64})\s*$`)

// Signer returns the SHA-256 digest, in lowercase hex, of the certificate that signed the APK at
// apk (apksigner verify --print-certs): the one to compare with SigningKey.Digest.
func (t Tool) Signer(ctx context.Context, apk string, out Output) (string, error) {
	if !filepath.IsAbs(apk) {
		return "", errors.New(TagSignerArgInvalid, "the APK of apksigner must be an absolute path", "apk", apk)
	}
	res := t.run(ctx, t.SDK.Apksigner, out, "verify", "--print-certs", apk)
	switch {
	case ctx.Err() != nil:
		return "", errors.NewErr(TagSignerCancelled, ctx.Err())
	case res.StartErr != nil:
		return "", errors.NewErr(TagSignerStartFailed, res.StartErr).SetMetadata("path", t.SDK.Apksigner)
	case res.ExitErr != nil:
		return "", errors.NewErr(TagSignerFailed, res.ExitErr).SetMetadata("apk", apk, "output", res.Tail)
	}
	m := signerLine.FindSubmatch(bytes.ReplaceAll(res.Stdout, []byte("\r\n"), []byte("\n")))
	if m == nil {
		return "", errors.New(TagSignerMissing, "apksigner named no signer of the APK", "apk", apk)
	}
	return string(m[1]), nil
}

// Launch starts the app of the ID on the phone, as its icon does (adb shell monkey with the
// launcher's category and one event).
func (t Tool) Launch(ctx context.Context, serial, id string, out Output) error {
	if !ValidSerial(serial) || !validAppID.MatchString(id) {
		return errors.New(TagLaunchArgInvalid, "the serial or the application ID is not one Soft gives to adb", "serial", serial, "id", id)
	}
	res := t.run(ctx, t.SDK.ADB, out, "-s", serial, "shell", "monkey", "-p", id, "-c", "android.intent.category.LAUNCHER", "1")
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagLaunchCancelled, ctx.Err()).SetMetadata("serial", serial, "id", id)
	case res.StartErr != nil:
		return errors.NewErr(TagLaunchStartFailed, res.StartErr).SetMetadata("path", t.SDK.ADB)
	case res.ExitErr != nil || bytes.Contains(res.Stdout, []byte("monkey aborted")):
		return errors.New(TagLaunchFailed, "the phone did not start the app", "serial", serial, "id", id,
			"output", sanitize.Display(strings.TrimSpace(string(res.Stdout))+"\n"+res.Tail, maxReasonText))
	}
	return nil
}
