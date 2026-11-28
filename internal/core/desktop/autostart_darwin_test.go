package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// lintPlist runs plutil -lint on a property list.
func lintPlist(t *testing.T, data []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Info.plist")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Errorf("plutil -lint: %v\n%s", err, out)
	}
}

func TestAutostartGolden(t *testing.T) {
	for name, data := range map[string][]byte{
		"Golden-autostart.plist":        RenderAutostart("/Users/someone/go/bin/gsoft", "io.github.rm4n0s.soft"),
		"Golden-autostart-quoted.plist": RenderAutostart("/Users/some one/R&D <bin>/gsoft", ""),
	} {
		golden(t, name, data)
		lintPlist(t, data)
	}
}

// autostartRuns says whether the launch agent starts program in the background.
func autostartRuns(data []byte, program string) bool {
	return strings.Contains(string(data), "\t\t<string>"+xmlText(program)+"</string>\n\t\t<string>--background</string>\n")
}
