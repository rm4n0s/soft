package icons

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// pngOf makes a PNG of a size.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// files writes files into a folder and returns their paths in the order given.
func files(t *testing.T, contents ...[]byte) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i, data := range contents {
		path := filepath.Join(dir, "icon"+string(rune('a'+i)))
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func TestLoadKinds(t *testing.T) {
	svgs := []string{
		`<svg xmlns="http://www.w3.org/2000/svg"/>`,
		"\uFEFF<?xml version=\"1.0\"?>\n<!-- a comment -->\n<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"x\">\n<svg>\n</svg>",
		"  \n\t<svg\nwidth=\"1\"></svg>",
		"<svg>",
	}
	for _, svg := range svgs {
		set, err := Load(context.Background(), files(t, []byte(svg)))
		if err != nil {
			t.Errorf("%q: %v", svg, err)
			continue
		}
		if set.Files[0].Kind != SVG {
			t.Errorf("%q: kind %v", svg, set.Files[0].Kind)
		}
	}
	set, err := Load(context.Background(), files(t, pngOf(t, 48, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if f := set.Files[0]; f.Kind != PNG || f.Width != 48 || f.Height != 32 || len(f.Data) == 0 {
		t.Errorf("Load() = %+v", f)
	}
}

func TestLoadRefuses(t *testing.T) {
	good := pngOf(t, 16, 16)
	broken := append([]byte(nil), good...)
	broken = broken[:len(broken)-20] // the image data is cut
	tests := []struct {
		name      string
		data      [][]byte
		wantRoute string
	}{
		{"text", [][]byte{[]byte("hello")}, "Load.IconKindUnknown"},
		{"an svg element later in the file", [][]byte{[]byte("<html><svg></svg></html>")}, "Load.IconKindUnknown"},
		{"<svgx>", [][]byte{[]byte("<svgx>")}, "Load.IconKindUnknown"},
		{"an unterminated comment", [][]byte{[]byte("<!-- <svg>")}, "Load.IconKindUnknown"},
		{"an unterminated declaration", [][]byte{[]byte("<?xml <svg>")}, "Load.IconKindUnknown"},
		{"a JPEG", [][]byte{{0xff, 0xd8, 0xff, 0xe0}}, "Load.IconKindUnknown"},
		{"a PNG header only", [][]byte{pngSignature}, "Load.IconPNGInvalid"},
		{"a cut PNG", [][]byte{broken}, "Load.IconPNGUndecodable"},
		{"a doctype with entities", [][]byte{[]byte(`<!DOCTYPE svg [<!ENTITY a "aaaa">]><svg>&a;</svg>`)}, "Load.IconSVGDoctypeSubset"},
		{"two SVGs", [][]byte{[]byte("<svg/>"), []byte("<svg/>")}, "Load.IconSecondSVG"},
		{"too large", [][]byte{append(append([]byte(nil), good...), make([]byte, MaxFileBytes)...)}, "Load->ReadFile.FileTooLarge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(context.Background(), files(t, tt.data...))
			errtest.Route(t, err, tt.wantRoute)
		})
	}
	t.Run("a PNG too wide", func(t *testing.T) {
		_, err := Load(context.Background(), files(t, pngOf(t, MaxSide+1, 1)))
		errtest.Route(t, err, "Load.IconPNGTooLarge")
	})
	t.Run("a link", func(t *testing.T) {
		paths := files(t, good)
		link := paths[0] + ".link"
		if err := os.Symlink(paths[0], link); err != nil {
			t.Fatal(err)
		}
		_, err := Load(context.Background(), []string{link})
		errtest.Route(t, err, "Load.IconNotFile")
	})
	t.Run("a folder", func(t *testing.T) {
		_, err := Load(context.Background(), []string{t.TempDir()})
		errtest.Route(t, err, "Load.IconNotFile")
	})
	t.Run("a file that is gone", func(t *testing.T) {
		_, err := Load(context.Background(), []string{filepath.Join(t.TempDir(), "gone")})
		errtest.Route(t, err, "Load.IconStatFailed")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, err := Load(errtest.Cancelled(), files(t, good))
		errtest.Route(t, err, "Load->ReadFile.StorageReadCancelled")
	})
}

func TestPlan(t *testing.T) {
	dirs := storage.Dirs{State: "/s", Data: "/d"}
	theme := "/d/icons/hicolor"
	tests := []struct {
		name     string
		data     [][]byte
		files    []string
		icon     string
		best     string
		warnings int
	}{
		{"theme sizes and an SVG", [][]byte{pngOf(t, 16, 16), []byte("<svg/>"), pngOf(t, 256, 256), pngOf(t, 48, 48)},
			[]string{theme + "/16x16/apps/app.png", theme + "/256x256/apps/app.png", theme + "/48x48/apps/app.png", theme + "/scalable/apps/app.svg"},
			"app", theme + "/256x256/apps/app.png", 0},
		{"an SVG alone", [][]byte{[]byte("<svg/>")}, []string{theme + "/scalable/apps/app.svg"}, "app", theme + "/scalable/apps/app.svg", 0},
		{"other sizes beside a theme size are left out", [][]byte{pngOf(t, 32, 32), pngOf(t, 100, 100), pngOf(t, 64, 32)},
			[]string{theme + "/32x32/apps/app.png"}, "app", theme + "/32x32/apps/app.png", 2},
		{"only other sizes: the largest is the application's own", [][]byte{pngOf(t, 100, 100), pngOf(t, 300, 200), pngOf(t, 10, 10)},
			[]string{"/d/soft/icons/app.png"}, "/d/soft/icons/app.png", "/d/soft/icons/app.png", 0},
		{"no icon", nil, nil, "", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set, err := Load(context.Background(), files(t, tt.data...))
			if err != nil {
				t.Fatal(err)
			}
			plan, err := set.Plan("app", dirs)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range plan.Files {
				got = append(got, f.Path)
				if len(f.Data) == 0 {
					t.Errorf("%s has no content", f.Path)
				}
			}
			if strings.Join(got, " ") != strings.Join(tt.files, " ") {
				t.Errorf("files = %q, want %q", got, tt.files)
			}
			if plan.Icon != tt.icon || plan.Best != tt.best || len(plan.Warnings) != tt.warnings {
				t.Errorf("Icon = %q, Best = %q, Warnings = %q", plan.Icon, plan.Best, plan.Warnings)
			}
		})
	}
	t.Run("the largest of other sizes is the content written", func(t *testing.T) {
		large := pngOf(t, 300, 200)
		set, err := Load(context.Background(), files(t, pngOf(t, 100, 100), large))
		if err != nil {
			t.Fatal(err)
		}
		plan, err := set.Plan("app", dirs)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(plan.Files[0].Data, large) {
			t.Error("the written icon is not the largest")
		}
	})
	t.Run("two PNGs of one size", func(t *testing.T) {
		set, err := Load(context.Background(), files(t, pngOf(t, 48, 48), pngOf(t, 48, 48)))
		if err != nil {
			t.Fatal(err)
		}
		_, err = set.Plan("app", dirs)
		meta := errtest.Route(t, err, "Set.Plan.IconSizeTwice")
		if meta["size"] != 48 {
			t.Errorf("metadata = %v", meta)
		}
	})
}
