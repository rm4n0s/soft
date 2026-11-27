package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// gsoftFile makes a file that stands for gsoft.
func gsoftFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bin", "gsoft")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAutostartGolden(t *testing.T) {
	for name, data := range map[string][]byte{
		"Golden-autostart.desktop":        RenderAutostart("/home/someone/go/bin/gsoft", "io.github.rm4n0s.soft"),
		"Golden-autostart-quoted.desktop": RenderAutostart("/home/some one/bin/gsoft", ""),
	} {
		golden(t, name, data)
		validate(t, data, "soft-gsoft")
	}
}

func TestAutostart(t *testing.T) {
	ctx := context.Background()
	a := Autostart{Dir: filepath.Join(t.TempDir(), "autostart")}
	path := filepath.Join(a.Dir, AutostartFile)
	gsoft := gsoftFile(t)

	if ok, err := a.UpToDate(ctx, gsoft, ""); ok || err != nil {
		t.Errorf("UpToDate() before Write = %v, %v", ok, err)
	}
	if err := a.Write(ctx, gsoft, "io.github.rm4n0s.soft"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("the entry: %v %v", info, err)
	}
	if ok, err := a.UpToDate(ctx, gsoft, "io.github.rm4n0s.soft"); !ok || err != nil {
		t.Errorf("UpToDate() = %v, %v", ok, err)
	}
	// Another path is not up to date; writing again replaces Soft's own entry.
	other := gsoftFile(t)
	if ok, _ := a.UpToDate(ctx, other, "io.github.rm4n0s.soft"); ok {
		t.Error("an entry of another path is up to date")
	}
	if err := a.Write(ctx, other, ""); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "Exec="+other+" --background\n") || strings.Contains(string(data), "Icon=") {
		t.Errorf("the entry is %s", data)
	}
	if err := a.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the entry was not removed")
	}
	if err := a.Remove(ctx); err != nil {
		t.Errorf("removing again: %v", err)
	}
}

func TestAutostartNeverOverSomebodyElsesEntry(t *testing.T) {
	ctx := context.Background()
	a := Autostart{Dir: t.TempDir()}
	path := filepath.Join(a.Dir, AutostartFile)
	if err := os.WriteFile(path, []byte("[Desktop Entry]\nName=Theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, a.Write(ctx, gsoftFile(t), ""), "Autostart.Write.AutostartEntryExists")
	if err := a.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "[Desktop Entry]\nName=Theirs\n" {
		t.Error("their entry was changed")
	}
	if ok, err := a.UpToDate(ctx, gsoftFile(t), ""); ok || err != nil {
		t.Errorf("UpToDate() = %v, %v", ok, err)
	}
}

func TestAutostartRefuses(t *testing.T) {
	ctx := context.Background()
	gsoft := gsoftFile(t)
	errtest.Route(t, Autostart{}.Write(ctx, gsoft, ""), "Autostart.Write->Autostart.path.AutostartDirUnknown")
	_, err := Autostart{Dir: "relative"}.UpToDate(ctx, gsoft, "")
	errtest.Route(t, err, "Autostart.UpToDate->Autostart.path.AutostartDirUnknown")
	errtest.Route(t, Autostart{}.Remove(ctx), "Autostart.Remove->Autostart.path.AutostartDirUnknown")
	a := Autostart{Dir: t.TempDir()}
	for _, program := range []string{"gsoft", "/a/../gsoft", "/bin/gsoft\n--evil"} {
		errtest.Route(t, a.Write(ctx, program, ""), "Autostart.Write.AutostartPathInvalid")
	}
	errtest.Route(t, a.Write(ctx, filepath.Join(t.TempDir(), "gsoft"), ""), "Autostart.Write.AutostartProgramMissing")
	errtest.Route(t, a.Write(ctx, t.TempDir(), ""), "Autostart.Write.AutostartProgramMissing")
	errtest.Route(t, a.Write(errtest.Cancelled(), gsoft, ""), "Autostart.Write->Autostart.ours->ReadFile.StorageReadCancelled")
}

func TestAutostartFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	ctx := context.Background()
	t.Run("a folder that cannot be made", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		errtest.Route(t, Autostart{Dir: filepath.Join(file, "autostart")}.Write(ctx, gsoftFile(t), ""),
			"Autostart.Write.AutostartDirCreateFailed")
	})
	t.Run("an entry that cannot be removed", func(t *testing.T) {
		a := Autostart{Dir: filepath.Join(t.TempDir(), "autostart")}
		if err := a.Write(ctx, gsoftFile(t), ""); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(a.Dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(a.Dir, 0o755) })
		errtest.Route(t, a.Remove(ctx), "Autostart.Remove.AutostartRemoveFailed")
	})
	t.Run("a folder that cannot be looked into", func(t *testing.T) {
		a := Autostart{Dir: filepath.Join(t.TempDir(), "autostart")}
		if err := os.MkdirAll(a.Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(a.Dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(a.Dir, 0o755) })
		errtest.Route(t, a.Remove(ctx), "Autostart.Remove.AutostartStatFailed")
	})
}
