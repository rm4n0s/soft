package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/storage"
)

// checkMenuEntry checks the menu entry of the application id, named name, that starts program.
func checkMenuEntry(t *testing.T, dirs storage.Dirs, id, name, program string) {
	t.Helper()
	entry := filepath.Join(dirs.ApplicationsDir(), id+".desktop")
	data, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Name=" + name + "\n", "Exec=" + program + "\n", "Icon=" + id + "\n", "Categories=Graphics;\n", "X-Soft-Program=" + filepath.Base(program) + "\n"} {
		if !strings.Contains(string(data), line) {
			t.Errorf("the entry has no %q:\n%s", line, data)
		}
	}
	if tool, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(tool, entry).CombinedOutput(); err != nil {
			t.Errorf("desktop-file-validate: %v\n%s", err, out)
		}
	}
}
