package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
	"github.com/rm4n0s/soft/internal/core/toml"
)

// tomlBlocks returns the ```toml blocks of a Markdown file.
func tomlBlocks(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	for _, part := range strings.Split(string(data), "```toml\n")[1:] {
		end := strings.Index(part, "```")
		if end < 0 {
			t.Fatalf("%s: a toml block has no end", path)
		}
		blocks = append(blocks, part[:end])
	}
	return blocks
}

func TestTheExamplesOfTheGuideAndTheREADMEAreRead(t *testing.T) {
	for _, doc := range []string{"docs/GUIDE.md", "README.md"} {
		blocks := tomlBlocks(t, filepath.Join(moduleRoot(t), doc))
		if len(blocks) == 0 {
			t.Fatalf("%s has no soft.toml example", doc)
		}
		for _, block := range blocks {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, manifest.FileName), []byte(block), 0o644); err != nil {
				t.Fatal(err)
			}
			doc2, err := toml.Parse([]byte(block))
			if err != nil {
				t.Fatalf("%s: %v", doc, err)
			}
			// The icon files the example names, so that the manifest finds them.
			for _, app := range doc2["app"].([]toml.Table) {
				var paths []string
				if icon, ok := app["icon"].(string); ok {
					paths = append(paths, icon)
				}
				if list, ok := app["icons"].([]any); ok {
					for _, p := range list {
						paths = append(paths, strings.ReplaceAll(p.(string), "*", "48"))
					}
				}
				for _, p := range paths {
					full := filepath.Join(dir, filepath.FromSlash(p))
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, []byte("<svg/>"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			apps, warnings, found, err := manifest.Read(context.Background(), dir, "github.com/someone/viewer")
			if err != nil || !found || len(apps) == 0 || len(warnings) != 0 {
				t.Errorf("%s: Read() = %+v, %v, %v, %v", doc, apps, warnings, found, err)
			}
		}
	}
}

func TestSoftsOwnManifest(t *testing.T) {
	ctx := context.Background()
	root := moduleRoot(t)
	apps, warnings, found, err := manifest.Read(ctx, root, "github.com/rm4n0s/soft")
	if err != nil || !found || len(warnings) != 0 {
		t.Fatalf("Read() = %v, %v, %v", warnings, found, err)
	}
	if len(apps) != 2 {
		t.Fatalf("%d applications, want gsoft and tsoft", len(apps))
	}
	byID := map[string]manifest.App{}
	for _, a := range apps {
		byID[a.ID] = a
	}
	g, ok := byID["gsoft"]
	if !ok || g.Package != "github.com/rm4n0s/soft/cmd/gsoft" || g.Name != "Soft" || g.Terminal || g.WMClass != "gsoft" {
		t.Errorf("gsoft = %+v", g)
	}
	ts, ok := byID["tsoft"]
	if !ok || ts.Package != "github.com/rm4n0s/soft/cmd/tsoft" || !ts.Terminal {
		t.Errorf("tsoft = %+v", ts)
	}
	// Every picture goes into the icon theme: the eight PNGs and the SVG.
	set, err := icons.Load(ctx, g.Icons)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := set.Plan(g.ID, storagetest.Isolate(t).Dirs)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Files) != 9 || len(plan.Warnings) != 0 || plan.Icon != "gsoft" {
		t.Errorf("plan: %d files, warnings %q, icon %q", len(plan.Files), plan.Warnings, plan.Icon)
	}
}
