package ios

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of the provisioning profile (docs/SPEC.md §23.3).
const (
	TagProvisionArgInvalid     = "IOSProvisionArgInvalid"
	TagStubArgInvalid          = "IOSStubArgInvalid"
	TagStubDirFailed           = "IOSStubDirFailed"
	TagStubWriteFailed         = "IOSStubWriteFailed"
	TagProvisionStartFailed    = "IOSProvisionStartFailed"
	TagProvisionCancelled      = "IOSProvisionCancelled"
	TagProvisioningNoAccount   = "IOSProvisioningNoAccount"
	TagProvisioningNoDevice    = "IOSProvisioningNoDevice"
	TagProvisioningLimit       = "IOSProvisioningLimit"
	TagProvisioningIDTaken     = "IOSProvisioningIDTaken"
	TagProvisioningFailed      = "IOSProvisioningFailed"
	TagProvisionProfileMissing = "IOSProvisionProfileMissing"
	TagProvisionCopyFailed     = "IOSProvisionCopyFailed"
)

// StubMain is the one line of the stub project's main.c.
const StubMain = "int main(void) { return 0; }\n"

// StubProject returns the project.pbxproj of the stub project (docs/SPEC.md §23.3): one app
// target, Stub, of main.c, with the bundle identifier and the team, for iOS 15 and later,
// signed automatically. xcodebuild is given the identifier and the team again on its command
// line. id and team must be valid (ValidBundleID, ValidTeam).
func StubProject(id, team string) string {
	return `// !$*UTF8*$!
{
	archiveVersion = 1;
	classes = {
	};
	objectVersion = 56;
	objects = {
		A0000000000000000000000A /* main.c in Sources */ = {isa = PBXBuildFile; fileRef = A0000000000000000000000B /* main.c */; };
		A0000000000000000000000B /* main.c */ = {isa = PBXFileReference; lastKnownFileType = sourcecode.c.c; path = main.c; sourceTree = "<group>"; };
		A0000000000000000000000C /* Stub.app */ = {isa = PBXFileReference; explicitFileType = wrapper.application; includeInIndex = 0; path = Stub.app; sourceTree = BUILT_PRODUCTS_DIR; };
		A0000000000000000000000D = {isa = PBXGroup; children = (A0000000000000000000000B, A0000000000000000000000E); sourceTree = "<group>"; };
		A0000000000000000000000E /* Products */ = {isa = PBXGroup; children = (A0000000000000000000000C); name = Products; sourceTree = "<group>"; };
		A0000000000000000000000F /* Sources */ = {isa = PBXSourcesBuildPhase; buildActionMask = 2147483647; files = (A0000000000000000000000A); runOnlyForDeploymentPostprocessing = 0; };
		A00000000000000000000010 /* Stub */ = {isa = PBXNativeTarget; buildConfigurationList = A00000000000000000000011; buildPhases = (A0000000000000000000000F); buildRules = (); dependencies = (); name = Stub; productName = Stub; productReference = A0000000000000000000000C; productType = "com.apple.product-type.application"; };
		A00000000000000000000011 = {isa = XCConfigurationList; buildConfigurations = (A00000000000000000000012); defaultConfigurationIsVisible = 0; defaultConfigurationName = Release; };
		A00000000000000000000012 /* Release */ = {isa = XCBuildConfiguration; buildSettings = {
			CODE_SIGN_STYLE = Automatic;
			DEVELOPMENT_TEAM = ` + team + `;
			GENERATE_INFOPLIST_FILE = YES;
			INFOPLIST_KEY_UILaunchScreen_Generation = YES;
			IPHONEOS_DEPLOYMENT_TARGET = 15.0;
			PRODUCT_BUNDLE_IDENTIFIER = ` + id + `;
			PRODUCT_NAME = Stub;
			SDKROOT = iphoneos;
			TARGETED_DEVICE_FAMILY = "1,2";
		}; name = Release; };
		A00000000000000000000013 = {isa = XCConfigurationList; buildConfigurations = (A00000000000000000000014); defaultConfigurationIsVisible = 0; defaultConfigurationName = Release; };
		A00000000000000000000014 /* Release */ = {isa = XCBuildConfiguration; buildSettings = {
			SDKROOT = iphoneos;
		}; name = Release; };
		A00000000000000000000015 /* Project object */ = {isa = PBXProject; buildConfigurationList = A00000000000000000000013; compatibilityVersion = "Xcode 14.0"; mainGroup = A0000000000000000000000D; productRefGroup = A0000000000000000000000E; projectDirPath = ""; projectRoot = ""; targets = (A00000000000000000000010); };
	};
	rootObject = A00000000000000000000015 /* Project object */;
}
`
}

// WriteStub writes the stub project into dir, which it makes (mode 0700): Stub.xcodeproj and
// main.c. Nothing else is in it.
func WriteStub(dir, id, team string) error {
	if !filepath.IsAbs(dir) || !ValidBundleID(id) || !ValidTeam(team) {
		return errors.New(TagStubArgInvalid, "the stub project needs a full path, a bundle identifier and a team Soft gives",
			"dir", dir, "id", id, "team", team)
	}
	project := filepath.Join(dir, "Stub.xcodeproj")
	if err := os.MkdirAll(project, 0o700); err != nil {
		return errors.NewErr(TagStubDirFailed, err).SetMetadata("path", project)
	}
	for path, text := range map[string]string{filepath.Join(project, "project.pbxproj"): StubProject(id, team), filepath.Join(dir, "main.c"): StubMain} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			return errors.NewErr(TagStubWriteFailed, err).SetMetadata("path", path)
		}
	}
	return nil
}

// stubProfile is where xcodebuild puts the profile it embedded in the stub app, under the
// derived data folder.
var stubProfile = filepath.Join("Build", "Products", "Release-iphoneos", "Stub.app", "embedded.mobileprovision")

// Provision gets a development profile of the team for the app id and the device udid
// (docs/SPEC.md §23.3): it writes the stub project into <work>/stub, builds it with xcodebuild,
// which registers the device and the identifier with the team through the account Xcode has,
// and copies the profile embedded in the stub app to <work>/profile.mobileprovision. It returns
// the profile, checked against the team, the identifier, the device and now, and its path.
func (t Tool) Provision(ctx context.Context, work, team, id, udid string, now time.Time, out Output) (Profile, string, error) {
	if !filepath.IsAbs(work) || !ValidTeam(team) || !ValidBundleID(id) || !ValidUDID(udid) {
		return Profile{}, "", errors.New(TagProvisionArgInvalid, "a profile needs a full work path, a team, a bundle identifier and a UDID Soft gives",
			"dir", work, "id", id, "team", team)
	}
	stub := filepath.Join(work, "stub")
	if err := WriteStub(stub, id, team); err != nil {
		return Profile{}, "", err
	}
	derived := filepath.Join(work, "xcode")
	res := t.Runner.Run(ctx, Command{Path: Xcrun, Dir: stub, Args: []string{"xcodebuild",
		"-project", "Stub.xcodeproj", "-scheme", "Stub", "-configuration", "Release", "-destination", "id=" + udid,
		"-derivedDataPath", derived, "-allowProvisioningUpdates", "-allowProvisioningDeviceRegistration",
		"DEVELOPMENT_TEAM=" + team, "PRODUCT_BUNDLE_IDENTIFIER=" + id, "build"}}, out)
	if res.StartErr != nil {
		return Profile{}, "", errors.NewErr(TagProvisionStartFailed, res.StartErr).SetMetadata("path", Xcrun)
	}
	if ctx.Err() != nil {
		return Profile{}, "", errors.NewErr(TagProvisionCancelled, ctx.Err())
	}
	if res.ExitErr != nil {
		return Profile{}, "", provisioningError(string(res.Stdout)+"\n"+res.Tail, team, id, udid)
	}
	file := filepath.Join(work, "profile.mobileprovision")
	if err := copyProfile(ctx, filepath.Join(derived, stubProfile), file); err != nil {
		return Profile{}, "", err
	}
	p, err := t.ReadProfile(ctx, file, out)
	if err != nil {
		return Profile{}, "", err
	}
	if err := p.Check(team, id, udid, now); err != nil {
		return Profile{}, "", err
	}
	return p, file, nil
}

// copyProfile copies the profile xcodebuild embedded, a regular file of at most
// MaxPlistBytes, to dst (mode 0600).
func copyProfile(ctx context.Context, src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxPlistBytes {
		return errors.New(TagProvisionProfileMissing, "xcodebuild built the stub app without a provisioning profile Soft reads", "file", src)
	}
	data, err := storage.ReadFile(ctx, src, MaxPlistBytes)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return errors.NewErr(TagProvisionCopyFailed, err).SetMetadata("file", dst)
	}
	return nil
}

// provisioningError is the error of an xcodebuild that failed, from what it printed
// (docs/SPEC.md §23.3): no account in Xcode, a device the team does not have, a limit of a free
// team, an identifier of another team, or else xcodebuild's own words.
func provisioningError(output, team, id, udid string) error {
	lower := strings.ToLower(output)
	words := xcodebuildWords(output)
	has := func(phrases ...string) bool {
		for _, p := range phrases {
			if strings.Contains(lower, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("no accounts", "no account for team", "sign in to your account", "is not logged in"):
		return errors.New(TagProvisioningNoAccount, "Xcode has no account of the team", "team", team, "words", words)
	case has("maximum app id limit", "maximum number of apps", "you may create up to 10 app ids"):
		return errors.New(TagProvisioningLimit, "the free team reached a limit of its apps or identifiers", "team", team, "words", words)
	case has("cannot be registered to your development team", "is not available. please enter a different string"):
		return errors.New(TagProvisioningIDTaken, "another team has the bundle identifier", "team", team, "id", id, "words", words)
	case has("has no devices", "unable to find a destination", "is not registered", "device is not available"):
		return errors.New(TagProvisioningNoDevice, "Xcode cannot sign for the device", "team", team, "udid", udid, "words", words)
	}
	return errors.New(TagProvisioningFailed, "xcodebuild could not make a provisioning profile", "team", team, "id", id, "words", words)
}

// xcodebuildWords returns the error lines of xcodebuild's output, each once, without the target
// they name or their full stop, joined by semicolons, made safe and bounded; else its last line.
func xcodebuildWords(output string) string {
	var lines []string
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		if i := strings.Index(l, "error: "); i >= 0 {
			l = l[i+len("error: "):]
			if j := strings.LastIndex(l, " (in target '"); j >= 0 {
				l = l[:j]
			}
			l = strings.TrimRight(strings.TrimSpace(l), ".")
			if l != "" && !slices.Contains(lines, l) {
				lines = append(lines, l)
			}
		}
	}
	if len(lines) == 0 {
		return sanitize.Display(strings.TrimRight(lastLine(output), "."), maxWords)
	}
	return sanitize.Display(strings.Join(lines, "; "), maxWords)
}
