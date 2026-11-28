package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/storage"
)

// checkMenuEntry checks the app bundle of the application id, named name, that starts program. Its
// icons (48 pixels and an SVG) have no side of the icns format, so the bundle has no icon of its
// own: Soft does not scale images.
func checkMenuEntry(t *testing.T, dirs storage.Dirs, id, name, program string) {
	t.Helper()
	contents := filepath.Join(dirs.ApplicationsDir(), name+".app", "Contents")
	if target, err := os.Readlink(filepath.Join(contents, "MacOS", filepath.Base(program))); err != nil || target != program {
		t.Errorf("the bundle's executable links to %q, %v", target, err)
	}
	plist := filepath.Join(contents, "Info.plist")
	data, err := os.ReadFile(plist)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"<key>CFBundleName</key><string>" + name + "</string>", "<key>CFBundleIdentifier</key><string>" + id + "</string>",
		"<key>SoftProgram</key><string>" + filepath.Base(program) + "</string>"} {
		if !strings.Contains(string(data), line) {
			t.Errorf("the Info.plist has no %q:\n%s", line, data)
		}
	}
	if out, err := exec.Command("/usr/bin/plutil", "-lint", plist).CombinedOutput(); err != nil {
		t.Errorf("plutil -lint: %v\n%s", err, out)
	}
	if strings.Contains(string(data), "CFBundleIconFile") {
		t.Error("the Info.plist names an icon the bundle does not have")
	}
}
