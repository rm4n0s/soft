package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/soft/internal/core/storage"
)

func validate(ctx context.Context, t *testing.T, entry string) {
	t.Helper()
	tool, err := exec.LookPath("desktop-file-validate")
	if err != nil {
		t.Log("desktop-file-validate is not installed")
		return
	}
	if out, err := exec.CommandContext(ctx, tool, entry).CombinedOutput(); err != nil {
		t.Errorf("desktop-file-validate %s: %v\n%s", entry, err, out)
	}
}

// menuEntryFile is the viewer's menu entry.
func menuEntryFile(dirs storage.Dirs) string {
	return filepath.Join(dirs.ApplicationsDir(), "com.example.viewer.desktop")
}

// menuFiles are the files of the viewer's menu entry: the entry alone on Linux.
func menuFiles(dirs storage.Dirs, _ bool) []string { return []string{menuEntryFile(dirs)} }

// menuEntryLines are lines the viewer's menu entry has.
func menuEntryLines(program, comment string, withIcon bool) []string {
	lines := []string{"Name=Viewer\n", "Comment=" + comment + "\n", "Exec=" + program + "\n"}
	if withIcon {
		lines = append(lines, "Icon=com.example.viewer\n")
	}
	return lines
}
