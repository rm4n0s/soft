package ios_test

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/ios/iostest"
)

var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files of this package")

// golden compares text with the golden file of name, or rewrites it with -update-goldens.
func golden(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join("testdata", "goldens", name)
	if *updateGoldens {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-goldens to make it)", err)
	}
	if text != string(want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", name, text, want)
	}
}

func TestStubProject(t *testing.T) {
	golden(t, "stub-project.pbxproj", ios.StubProject(appID, team))
	dir := filepath.Join(t.TempDir(), "stub")
	if err := ios.WriteStub(dir, appID, team); err != nil {
		t.Fatal(err)
	}
	if files := tree(t, dir); !slices.Equal(files, []string{"Stub.xcodeproj/", "Stub.xcodeproj/project.pbxproj", "main.c"}) {
		t.Errorf("the stub project holds %q", files)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the stub's folder: %v, %v", info, err)
	}
	errtest.Route(t, ios.WriteStub("stub", appID, team), "WriteStub.IOSStubArgInvalid")
	errtest.Route(t, ios.WriteStub(dir, "notes", team), "WriteStub.IOSStubArgInvalid")
	errtest.Route(t, ios.WriteStub(dir, appID, "abcde12345"), "WriteStub.IOSStubArgInvalid")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, ios.WriteStub(file, appID, team), "WriteStub.IOSStubDirFailed")
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.MkdirAll(filepath.Join(blocked, "main.c"), 0o700); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, ios.WriteStub(blocked, appID, team), "WriteStub.IOSStubWriteFailed")
}

// tree lists the files under dir, relative and sorted, a folder with a slash.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			rel += "/"
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

func TestProvision(t *testing.T) {
	ctx := context.Background()
	f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
	work := t.TempDir()
	var lines []string
	p, file, err := tool(t, f).Provision(ctx, work, team, appID, phoneUDID, now, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	if file != filepath.Join(work, "profile.mobileprovision") || p.Team != team || p.AppID != team+"."+appID ||
		!p.Expires.Equal(iostest.ProfileEnd) || !slices.Equal(p.Devices, []string{phoneUDID}) {
		t.Errorf("Provision() = %+v, %s", p, file)
	}
	want := []string{
		"xcrun xcodebuild -project Stub.xcodeproj -scheme Stub -configuration Release -destination id=" + phoneUDID +
			" -derivedDataPath " + work + "/xcode -allowProvisioningUpdates -allowProvisioningDeviceRegistration DEVELOPMENT_TEAM=" + team +
			" PRODUCT_BUNDLE_IDENTIFIER=" + appID + " build",
		"security cms -D -i " + file,
	}
	if calls := f.Calls(); !slices.Equal(calls, want) {
		t.Errorf("calls\n%q\nwant\n%q", calls, want)
	}
	if files := tree(t, filepath.Join(work, "stub")); !slices.Equal(files, []string{"Stub.xcodeproj/", "Stub.xcodeproj/project.pbxproj", "main.c"}) {
		t.Errorf("the stub project holds %q", files)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the profile: %v, %v", info, err)
	}
}

func TestProvisioningFailures(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		recording, route, words string
	}{
		{"xcodebuild-no-account.txt", "Tool.Provision->provisioningError.IOSProvisioningNoAccount",
			`No Account for Team "ABCDE12345". Add a new account in Accounts settings or verify that your accounts have valid credentials; No profiles for 'io.example.notes' were found`},
		{"xcodebuild-no-device.txt", "Tool.Provision->provisioningError.IOSProvisioningNoDevice", "Your team has no devices"},
		{"xcodebuild-limit.txt", "Tool.Provision->provisioningError.IOSProvisioningLimit", "Your maximum App ID limit has been reached."},
		{"xcodebuild-id-taken.txt", "Tool.Provision->provisioningError.IOSProvisioningIDTaken", `The app identifier "io.example.notes" cannot be registered`},
		{"xcodebuild-other.txt", "Tool.Provision->provisioningError.IOSProvisioningFailed",
			`Signing for "Stub" requires a development team. Select a development team in the Signing & Capabilities editor`},
	} {
		t.Run(tt.recording, func(t *testing.T) {
			f := iostest.New([]iostest.Device{iostest.IPhone(phoneUDID, "Alex’s iPhone")})
			f.Fail("xcodebuild", mustRead(t, filepath.Join("testdata", tt.recording)), 65, "")
			_, _, err := tool(t, f).Provision(ctx, t.TempDir(), team, appID, phoneUDID, now, nil)
			meta := errtest.Route(t, err, tt.route)
			if words, _ := meta["words"].(string); !strings.Contains(words, tt.words) || strings.Count(words, "requires a development team") > 1 ||
				strings.Contains(words, "in target") || strings.HasSuffix(words, ".") {
				t.Errorf("words %q, want %q", words, tt.words)
			}
		})
	}
}

func TestProvisionRefuses(t *testing.T) {
	ctx := context.Background()
	phone := iostest.IPhone(phoneUDID, "Alex’s iPhone")
	off := iostest.IPhone(padUDID, "Alex’s iPad")
	off.DevMode = false
	tests := []struct {
		name  string
		work  func(t *testing.T) string
		udid  string
		setup func(f *iostest.Fake)
		ctx   context.Context
		route string
	}{
		{"a relative work folder", func(*testing.T) string { return "work" }, phoneUDID, nil, nil, "Tool.Provision.IOSProvisionArgInvalid"},
		{"a UDID that is not one", nil, "-bad", nil, nil, "Tool.Provision.IOSProvisionArgInvalid"},
		{"a work folder that is a file", func(t *testing.T) string {
			path := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return path
		}, phoneUDID, nil, nil, "Tool.Provision->WriteStub.IOSStubDirFailed"},
		{"xcrun does not start", nil, phoneUDID, func(f *iostest.Fake) { f.FailStart("xcodebuild") }, nil, "Tool.Provision.IOSProvisionStartFailed"},
		{"cancelled", nil, phoneUDID, nil, errtest.Cancelled(), "Tool.Provision.IOSProvisionCancelled"},
		{"a device Xcode does not find", nil, simUDID, nil, nil, "Tool.Provision->provisioningError.IOSProvisioningNoDevice"},
		{"Developer Mode off", nil, padUDID, nil, nil, "Tool.Provision->provisioningError.IOSProvisioningNoDevice"},
		{"a build without a profile", nil, phoneUDID, func(f *iostest.Fake) { f.Answer("xcodebuild", "** BUILD SUCCEEDED **\n") }, nil,
			"Tool.Provision->copyProfile.IOSProvisionProfileMissing"},
		{"the profile cannot be copied", func(t *testing.T) string {
			work := t.TempDir()
			if err := os.Mkdir(filepath.Join(work, "profile.mobileprovision"), 0o700); err != nil {
				t.Fatal(err)
			}
			return work
		}, phoneUDID, nil, nil, "Tool.Provision->copyProfile.IOSProvisionCopyFailed"},
		{"the profile does not decode", nil, phoneUDID, func(f *iostest.Fake) { f.Fail("cms", "security: failed to decode message", 1, "") }, nil,
			"Tool.Provision->Tool.ReadProfile.IOSProfileDecodeFailed"},
		{"a profile already ended", nil, phoneUDID, func(f *iostest.Fake) { f.SetProfileEnd(now.Add(-time.Hour)) }, nil,
			"Tool.Provision->Profile.Check.IOSProfileWrong"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New([]iostest.Device{phone, off})
			if tt.setup != nil {
				tt.setup(f)
			}
			work := t.TempDir()
			if tt.work != nil {
				work = tt.work(t)
			}
			_, _, err := tool(t, f).Provision(cmpCtx(tt.ctx, ctx), work, team, appID, tt.udid, now, nil)
			errtest.Route(t, err, tt.route)
		})
	}
}
