package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// realApp opens an application with the real Go command over a proxy on disk and the real
// desktop in isolated folders.
func realApp(t *testing.T) (*App, *gotooltest.Proxy, storagetest.Isolated) {
	t.Helper()
	gotooltest.Require(t)
	iso := storagetest.Isolate(t)
	proxy := gotooltest.NewProxy(t)
	a, err := Open(context.Background(), Options{Program: "soft", Env: iso.Env.With(proxy.Env())})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a, proxy, iso
}

func TestScenarioInstallWithTheRealGoCommand(t *testing.T) {
	a, proxy, iso := realApp(t)
	proxy.Add(t, "example.com/viewer", "v1.0.0", gotooltest.MainModule("example.com/viewer", "viewer", "a viewer", map[string]string{
		"soft.toml":                     "[[app]]\ncmd = \"./cmd/viewer\"\nname = \"Viewer\"\ncomment = \"Looks at things\"\ncategories = [\"Graphics\"]\nid = \"com.example.viewer\"\nicons = [\"packaging/icons/viewer-*.png\", \"packaging/viewer.svg\"]\n",
		"packaging/icons/viewer-48.png": pngData(t, 48),
		"packaging/viewer.svg":          "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
	}))
	results, err := a.Install(context.Background(), []string{"example.com/viewer/cmd/viewer"}, InstallOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].After != "v1.0.0" || results[0].Menu != "Viewer" {
		t.Fatalf("results = %+v", results)
	}
	program := filepath.Join(iso.Dirs.Bin, "viewer")
	out, err := exec.Command(program).Output()
	if err != nil || strings.TrimSpace(string(out)) != "a viewer" {
		t.Errorf("the installed program says %q, %v", out, err)
	}
	entry := filepath.Join(iso.Dirs.Data, "applications", "com.example.viewer.desktop")
	data, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Name=Viewer\n", "Exec=" + program + "\n", "Icon=com.example.viewer\n", "Categories=Graphics;\n", "X-Soft-Program=viewer\n"} {
		if !strings.Contains(string(data), line) {
			t.Errorf("the entry has no %q:\n%s", line, data)
		}
	}
	for _, icon := range []string{"48x48/apps/com.example.viewer.png", "scalable/apps/com.example.viewer.svg"} {
		if _, err := os.Stat(filepath.Join(iso.Dirs.Data, "icons", "hicolor", icon)); err != nil {
			t.Errorf("icon %s: %v", icon, err)
		}
	}
	if tool, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(tool, entry).CombinedOutput(); err != nil {
			t.Errorf("desktop-file-validate: %v\n%s", err, out)
		}
	}
}

// gotooltestModule is a module with one main package at cmd/<name> that prints text.
func gotooltestModule(name, text string) map[string]string {
	return gotooltest.MainModule("example.com/"+name, name, text, nil)
}
