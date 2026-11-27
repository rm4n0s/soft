package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/store"
)

func TestProgramIcon(t *testing.T) {
	f := newFixture(t)
	a := f.open(t, nil)
	theme := a.Dirs().IconThemeDir()
	write := func(rel, content string) string {
		path := filepath.Join(theme, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	svg := write("scalable/apps/a.svg", "<svg/>")
	png48 := write("48x48/apps/a.png", "png48")
	png256 := write("256x256/apps/a.png", "png256")
	outside := filepath.Join(t.TempDir(), "256x256", "apps", "x.png")
	desktopFile := filepath.Join(a.Dirs().ApplicationsDir(), "a.desktop")
	tests := []struct {
		name   string
		files  []string
		want   string
		wantOK bool
		svg    bool
	}{
		{name: "the SVG first", files: []string{desktopFile, png256, svg, png48}, want: "<svg/>", wantOK: true, svg: true},
		{name: "else the largest PNG", files: []string{desktopFile, png48, png256}, want: "png256", wantOK: true},
		{name: "one PNG", files: []string{png48}, want: "png48", wantOK: true},
		{name: "no icon", files: []string{desktopFile}},
		{name: "no files", files: nil},
		{name: "a file outside the theme is left out", files: []string{outside, filepath.Join(theme, "..", "x.png")}},
		{name: "a file that is gone", files: []string{filepath.Join(theme, "64x64", "apps", "gone.png")}},
		{name: "a file that is not an icon of the theme", files: []string{write("index.theme", "x"), write("a/b/c/d.png", "x")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			icon, ok, err := a.ProgramIcon(context.Background(), Program{Program: store.Program{Name: "a", Files: tt.files}})
			if err != nil || ok != tt.wantOK || string(icon.Data) != tt.want || icon.SVG != tt.svg {
				t.Errorf("ProgramIcon() = %q svg %v, %v, %v", icon.Data, icon.SVG, ok, err)
			}
		})
	}
}

func TestProgramIconThatCannotBeRead(t *testing.T) {
	f := newFixture(t)
	a := f.open(t, nil)
	path := filepath.Join(a.Dirs().IconThemeDir(), "scalable", "apps", "big.svg")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, icons.MaxFileBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	_, ok, err := a.ProgramIcon(context.Background(), Program{Program: store.Program{Files: []string{path}}})
	if ok {
		t.Error("an icon that is too large was read")
	}
	errtest.Route(t, err, "App.ProgramIcon->ReadFile."+storage.TagFileTooLarge)
}

func TestProgramsDir(t *testing.T) {
	f := newFixture(t)
	a := f.open(t, nil)
	dir, err := a.ProgramsDir(context.Background())
	if err != nil || dir != a.Dirs().Bin || dir == "" {
		t.Errorf("ProgramsDir() = %q, %v; Dirs().Bin = %q", dir, err, a.Dirs().Bin)
	}
}
