package ios_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// TestTheStubBuildsWithXcode builds the stub project with the real xcodebuild, for the Simulator
// and without signing, so that no account, device or network is used, when Xcode is there: the
// project's text has no checker of its own (docs/IMPLEMENTATION.md, step 17.3).
func TestTheStubBuildsWithXcode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds with Xcode")
	}
	home := t.TempDir()
	run := ios.Exec{Environ: storage.Env{"PATH": "/usr/bin:/bin", "HOME": home, "TMPDIR": home}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if res := run.Run(ctx, ios.Command{Path: ios.Xcrun, Args: []string{"--find", "xcodebuild"}, Dir: home}, nil); res.StartErr != nil || res.ExitErr != nil {
		t.Skip("Xcode is not here")
	}
	work := t.TempDir()
	stub := filepath.Join(work, "stub")
	if err := ios.WriteStub(stub, appID, team); err != nil {
		t.Fatal(err)
	}
	derived := filepath.Join(work, "xcode")
	res := run.Run(ctx, ios.Command{Path: ios.Xcrun, Dir: stub, Args: []string{"xcodebuild", "-project", "Stub.xcodeproj", "-scheme", "Stub",
		"-configuration", "Release", "-sdk", "iphonesimulator", "-derivedDataPath", derived, "CODE_SIGNING_ALLOWED=NO", "build"}}, nil)
	if res.StartErr != nil || res.ExitErr != nil {
		t.Fatalf("xcodebuild: %v, %v\n%s\n%s", res.StartErr, res.ExitErr, res.Tail, lastBytes(res.Stdout, 4000))
	}
	if _, err := os.Stat(filepath.Join(derived, "Build", "Products", "Release-iphonesimulator", "Stub.app", "Stub")); err != nil {
		t.Errorf("the stub app was not built: %v", err)
	}
}

// lastBytes returns the end of b, at most n bytes.
func lastBytes(b []byte, n int) string {
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return string(b)
}
