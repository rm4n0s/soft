package desktop

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files of this package")

// golden compares data with the golden file of name, or rewrites it with -update-goldens.
func golden(t *testing.T, name string, data []byte) {
	t.Helper()
	path := filepath.Join("testdata", "goldens", name)
	if *updateGoldens {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-goldens to make it)", err)
	}
	if string(data) != string(want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", name, data, want)
	}
}

func fullEntry() Entry {
	return Entry{
		ID: "io.github.someone.app", Program: "app", Package: "github.com/someone/app/cmd/app",
		Exec: "/home/someone/go/bin/app", Name: "App", Comment: "What it does, in one line",
		Categories: []string{"Network", "RemoteAccess"}, Keywords: []string{"ssh", "server"},
		WMClass: "io.github.someone.app", Icon: "io.github.someone.app",
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
