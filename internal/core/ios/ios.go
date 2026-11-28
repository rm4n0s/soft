// Package ios runs Xcode's programs for Soft (docs/SPEC.md §7.7, §23): it finds Xcode, lists the
// iPhones, iPads and Simulators, boots a Simulator, says whether an app is on a device, installs,
// uninstalls and opens one, reads the teams of the keychain's Apple Development certificates and
// what a provisioning profile says. It is the only package that starts Xcode's programs,
// /usr/bin/security for certificates and profiles, and /usr/bin/open for the Simulator (docs/SPEC.md
// §4.2 rule 6). What a device says is hostile text: it is bounded and made safe before it leaves
// this package.
package ios

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// TagNotOnThisSystem is the error of the iOS operations where iOS is not supported (Linux);
// the UIs say nothing of iOS there.
const TagNotOnThisSystem = "IOSNotOnThisSystem"

// The Tags of this package's errors.
const (
	TagXcodeStartFailed         = "IOSXcodeStartFailed"
	TagXcodeMissing             = "IOSXcodeMissing"
	TagXcodeNotApp              = "IOSXcodeNotApp"
	TagXcodeToolMissing         = "IOSXcodeToolMissing"
	TagXcodeCancelled           = "IOSXcodeCancelled"
	TagAnswerFileFailed         = "IOSAnswerFileFailed"
	TagAnswerTooLarge           = "IOSAnswerTooLarge"
	TagAnswerInvalid            = "IOSAnswerInvalid"
	TagDevicesStartFailed       = "IOSDevicesStartFailed"
	TagDevicesFailed            = "IOSDevicesFailed"
	TagDevicesCancelled         = "IOSDevicesCancelled"
	TagDevicesInvalid           = "IOSDevicesInvalid"
	TagSimulatorsFailed         = "IOSSimulatorsFailed"
	TagSimulatorsCancelled      = "IOSSimulatorsCancelled"
	TagSimulatorsInvalid        = "IOSSimulatorsInvalid"
	TagBootArgInvalid           = "IOSBootArgInvalid"
	TagBootFailed               = "IOSBootFailed"
	TagBootWaitFailed           = "IOSBootWaitFailed"
	TagBootCancelled            = "IOSBootCancelled"
	TagBootWaitCancelled        = "IOSBootWaitCancelled"
	TagInstalledArgInvalid      = "IOSInstalledArgInvalid"
	TagInstalledFailed          = "IOSInstalledFailed"
	TagInstalledCancelled       = "IOSInstalledCancelled"
	TagInstalledDeviceCancelled = "IOSInstalledDeviceCancelled"
	TagSimInstalledFailed       = "IOSSimInstalledFailed"
	TagInstallArgInvalid        = "IOSInstallArgInvalid"
	TagInstallRefused           = "IOSInstallRefused"
	TagInstallCancelled         = "IOSInstallCancelled"
	TagUninstallArgInvalid      = "IOSUninstallArgInvalid"
	TagUninstallRefused         = "IOSUninstallRefused"
	TagUninstallCancelled       = "IOSUninstallCancelled"
	TagLaunchArgInvalid         = "IOSLaunchArgInvalid"
	TagLaunchUntrusted          = "IOSLaunchUntrusted"
	TagLaunchRefused            = "IOSLaunchRefused"
	TagLaunchCancelled          = "IOSLaunchCancelled"
	TagSimulatorOpenFailed      = "IOSSimulatorOpenFailed"
	TagSimulatorOpenCancelled   = "IOSSimulatorOpenCancelled"
	TagSimLaunchCancelled       = "IOSSimLaunchCancelled"
	TagSimLaunchRefused         = "IOSSimLaunchRefused"
	TagTeamsFailed              = "IOSTeamsFailed"
	TagTeamsCancelled           = "IOSTeamsCancelled"
	TagProfileArgInvalid        = "IOSProfileArgInvalid"
	TagProfileReadFailed        = "IOSProfileReadFailed"
	TagProfileTooLarge          = "IOSProfileTooLarge"
	TagProfileDecodeFailed      = "IOSProfileDecodeFailed"
	TagProfileCancelled         = "IOSProfileCancelled"
	TagProfileInvalid           = "IOSProfileInvalid"
	TagProfileWrong             = "IOSProfileWrong"
	TagSimulatorUnsupported     = "IOSSimulatorUnsupported"
)

// Limits of what is read of Xcode's programs and of a device (docs/SPEC.md §7.7, §17).
const (
	// MaxAnswerBytes bounds a JSON answer and what is read from standard output.
	MaxAnswerBytes = 4 << 20
	// MaxDevices is the most devices, and the most Simulators, that Devices lists.
	MaxDevices = 64
	// maxDeviceText bounds a text of a device: its name, model and iOS version.
	maxDeviceText = 100
	// maxWords bounds the words of a refusal.
	maxWords = 300
	// maxErrorDepth bounds how deep the underlying errors of an answer are read.
	maxErrorDepth = 8
)

// The states of a device and of a Simulator (docs/SPEC.md §23.2).
const (
	StateAvailable        = "available"
	StateUnpaired         = "unpaired"
	StateDeveloperModeOff = "developer-mode-off"
	StateDisconnected     = "disconnected"
	StateBooted           = "booted"
	StateShutdown         = "shutdown"
)

// The programs this package starts.
const (
	XcodeSelect = "/usr/bin/xcode-select"
	Xcrun       = "/usr/bin/xcrun"
	Security    = "/usr/bin/security"
	Open        = "/usr/bin/open"
)

// The apps that show the Simulators, by their bundle identifiers.
const (
	// SimulatorAppID is Xcode's Simulator app, which is told the device to show
	// (-CurrentDeviceUDID).
	SimulatorAppID = "com.apple.iphonesimulator"
	// DeviceHubID is Xcode's DeviceHub, which shows the Simulators in Xcode 27, which has no
	// Simulator app.
	DeviceHubID = "com.apple.dt.Devices"
)

// Output receives the lines a program prints, one at a time, already made safe to show
// (sanitize.Display). It may be nil.
type Output func(line string)

// Command is a program to run.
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
	// Tail is the end of its standard error, made safe.
	Tail string
	// StartErr is the operating system's error when the program could not be started.
	StartErr error
	// ExitErr is the error of a program that ran and failed (or was killed).
	ExitErr error
	// ExitCode is the exit status of a program that ran and failed; 0 otherwise.
	ExitCode int
}

// Runner runs the programs. Exec starts them; ios/iostest fakes them.
type Runner interface {
	// Run runs the command, giving each line it prints on standard error to out, until it ends
	// or ctx ends, when the program and everything it started are killed.
	Run(ctx context.Context, c Command, out Output) Result
}

// Tool is Xcode and how its programs are run.
type Tool struct {
	// Runner runs them.
	Runner Runner
	// WorkDir is the folder they run in, and where their JSON answers are written.
	WorkDir string
}

// Device is an iPhone, an iPad or a Simulator.
type Device struct {
	// UDID names it: the hardware one of a device, which provisioning profiles name.
	UDID string
	// Name is its owner's name for it ("Alex's iPhone"), or the Simulator's.
	Name string
	// Model is its model: "iPhone 12".
	Model string
	// OSVersion is its iOS version: "18.7.3".
	OSVersion string
	// State is one of the State constants.
	State string
	// Simulator says that it is a Simulator.
	Simulator bool
}

// Usable says whether apps can be installed on it: an available device, or a Simulator.
func (d Device) Usable() bool {
	return d.Simulator || d.State == StateAvailable
}

// run runs a program in the work folder.
func (t Tool) run(ctx context.Context, path string, out Output, args ...string) Result {
	return t.Runner.Run(ctx, Command{Path: path, Args: args, Dir: t.WorkDir}, out)
}

// validUDID matches a device's or Simulator's UDID.
var validUDID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)

// ValidUDID says whether s can be a UDID.
func ValidUDID(s string) bool { return validUDID.MatchString(s) }

// validBundleID matches a bundle identifier (docs/SPEC.md §8.3).
var validBundleID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*(\.[A-Za-z0-9][A-Za-z0-9-]*)+$`)

// ValidBundleID says whether s is a bundle identifier Soft gives.
func ValidBundleID(s string) bool { return len(s) <= 100 && validBundleID.MatchString(s) }

// Find checks that Xcode is there, the full app with its command-line tools selected, and
// returns its developer folder.
func (t Tool) Find(ctx context.Context) (string, error) {
	res := t.run(ctx, XcodeSelect, nil, "-p")
	if res.StartErr != nil {
		return "", errors.NewErr(TagXcodeStartFailed, res.StartErr).SetMetadata("path", XcodeSelect)
	}
	if ctx.Err() != nil {
		return "", errors.NewErr(TagXcodeCancelled, ctx.Err())
	}
	dir := strings.TrimSpace(string(res.Stdout))
	if res.ExitErr != nil || dir == "" {
		return "", errors.New(TagXcodeMissing, "xcode-select names no developer folder", "output", res.Tail)
	}
	if !filepath.IsAbs(dir) || !strings.Contains(dir, ".app/") {
		return "", errors.New(TagXcodeNotApp, "the developer folder is not inside Xcode's app: only the command-line tools are selected", "dir", sanitize.Display(dir, 300))
	}
	for _, name := range []string{"devicectl", "simctl", "xcodebuild"} {
		if res := t.run(ctx, Xcrun, nil, "--find", name); res.StartErr != nil || res.ExitErr != nil {
			return "", errors.New(TagXcodeToolMissing, "xcrun does not find a tool of Xcode", "tool", name, "output", res.Tail)
		}
	}
	return dir, nil
}

// answer is a JSON answer of devicectl (--json-output).
type answer struct {
	Info struct {
		Outcome string `json:"outcome"`
	} `json:"info"`
	Error  *nsError        `json:"error"`
	Result json.RawMessage `json:"result"`
}

// nsError is an error in an answer of devicectl: a domain, a code and what it says, with the
// errors under it.
type nsError struct {
	Code     int                        `json:"code"`
	Domain   string                     `json:"domain"`
	UserInfo map[string]json.RawMessage `json:"userInfo"`
}

// info returns the text of a userInfo entry ({"string": "..."}) and the error of one
// ({"error": {...}}).
func (e *nsError) info(key string) (string, *nsError) {
	var v struct {
		String string   `json:"string"`
		Error  *nsError `json:"error"`
	}
	if raw, ok := e.UserInfo[key]; !ok || json.Unmarshal(raw, &v) != nil {
		return "", nil
	}
	return v.String, v.Error
}

// chain returns the error and those under it, at most maxErrorDepth.
func (e *nsError) chain() []*nsError {
	var errs []*nsError
	for ; e != nil && len(errs) < maxErrorDepth; _, e = e.info("NSUnderlyingError") {
		errs = append(errs, e)
	}
	return errs
}

// has says whether the error or one under it is of the domain and code.
func (e *nsError) has(domain string, code int) bool {
	for _, x := range e.chain() {
		if x.Domain == domain && x.Code == code {
			return true
		}
	}
	return false
}

// words returns what the error and those under it say, each sentence once, made safe.
func (e *nsError) words() string {
	var said []string
	for _, x := range e.chain() {
		for _, key := range []string{"NSLocalizedDescription", "NSLocalizedFailureReason", "NSLocalizedRecoverySuggestion"} {
			if s, _ := x.info(key); s != "" && !slices.Contains(said, s) {
				said = append(said, s)
			}
		}
	}
	return sanitize.Display(strings.Join(said, " "), maxWords)
}

// refusal returns the words of a failed run: those of its answer's error, else the tail of what
// it printed.
func refusal(a answer, res Result) string {
	if a.Error != nil {
		if w := a.Error.words(); w != "" {
			return w
		}
	}
	return sanitize.Display(lastLine(res.Tail), maxWords)
}

// lastLine returns the last line of a text that is not blank.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// devicectl runs xcrun devicectl with args and --json-output, and returns its answer and the run.
// The answer is empty when the program wrote none.
func (t Tool) devicectl(ctx context.Context, out Output, args ...string) (answer, Result, error) {
	f, err := os.CreateTemp(t.WorkDir, "devicectl-*.json")
	if err != nil {
		return answer{}, Result{}, errors.NewErr(TagAnswerFileFailed, err).SetMetadata("dir", t.WorkDir)
	}
	path := f.Name()
	_ = f.Close()
	defer func() { _ = os.Remove(path) }()
	res := t.run(ctx, Xcrun, out, append(append([]string{"devicectl"}, args...), "--json-output", path)...)
	var a answer
	data, err := readBounded(path)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		// A run that failed may have written nothing; one that succeeded must have.
		if res.StartErr == nil && res.ExitErr == nil && ctx.Err() == nil {
			return answer{}, res, errors.New(TagAnswerTooLarge, "devicectl's answer is missing or larger than Soft reads", "command", args[0], "limit", MaxAnswerBytes)
		}
		return answer{}, res, nil
	}
	if err := json.Unmarshal(data, &a); err != nil {
		if res.StartErr == nil && res.ExitErr == nil {
			return answer{}, res, errors.NewErr(TagAnswerInvalid, err).SetMetadata("command", args[0])
		}
		return answer{}, res, nil
	}
	return a, res, nil
}

// readBounded reads a file of at most MaxAnswerBytes; a larger one is an error.
func readBounded(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxAnswerBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxAnswerBytes {
		return nil, io.ErrShortBuffer
	}
	return data, nil
}

// text makes a device's text safe and short.
func text(s string) string {
	return sanitize.Display(strings.TrimSpace(s), maxDeviceText)
}
