package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/soft/internal/core/storage"
)

// validate runs plutil -lint on an Info.plist.
func validate(ctx context.Context, t *testing.T, plist string) {
	t.Helper()
	if out, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-lint", plist).CombinedOutput(); err != nil {
		t.Errorf("plutil -lint %s: %v\n%s", plist, err, out)
	}
}

// menuEntryFile is the Info.plist of the viewer's app bundle.
func menuEntryFile(dirs storage.Dirs) string {
	return filepath.Join(dirs.ApplicationsDir(), "Viewer.app", "Contents", "Info.plist")
}

// menuFiles are the files of the viewer's app bundle: its Info.plist, its executable and, when
// it has a PNG of a side of the icns format, its icon.
func menuFiles(dirs storage.Dirs, withIcon bool) []string {
	contents := filepath.Dir(menuEntryFile(dirs))
	files := []string{filepath.Join(contents, "Info.plist"), filepath.Join(contents, "MacOS", "viewer")}
	if withIcon {
		files = append(files, filepath.Join(contents, "Resources", "com.example.viewer.icns"))
	}
	return files
}

// menuEntryLines are lines the viewer's Info.plist has.
func menuEntryLines(_, comment string, withIcon bool) []string {
	lines := []string{"<key>CFBundleName</key><string>Viewer</string>", "<key>CFBundleGetInfoString</key><string>" + comment + "</string>",
		"<key>SoftProgram</key><string>viewer</string>"}
	if withIcon {
		lines = append(lines, "<key>CFBundleIconFile</key><string>com.example.viewer</string>")
	}
	return lines
}
