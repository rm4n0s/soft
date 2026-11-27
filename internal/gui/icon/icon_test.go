package icon

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDraw(t *testing.T) {
	for _, size := range []int{16, 48, 256} {
		img := Draw(size)
		if img.Bounds().Dx() != size || img.Bounds().Dy() != size {
			t.Fatalf("size %v", img.Bounds())
		}
		if img.NRGBAAt(0, 0).A != 0 {
			t.Errorf("%d: the corner is not transparent", size)
		}
		c := img.NRGBAAt(size/2, size/2)
		if c.A != 0xFF || c.R != 0xFF || c.G != 0xFF {
			t.Errorf("%d: the middle of the arrow is %v, want white", size, c)
		}
		if bg := img.NRGBAAt(size/5, size/2); bg.A != 0xFF || bg.R > 0x40 {
			t.Errorf("%d: the square is %v, want teal", size, bg)
		}
	}
}

func TestDrawMarked(t *testing.T) {
	img := DrawMarked(48)
	if c := img.NRGBAAt(38, 10); c.R != 0xFF || c.B != 0x00 || c.A != 0xFF {
		t.Errorf("the mark is %v, want amber", c)
	}
	if c := img.NRGBAAt(24, 24); c != Draw(48).NRGBAAt(24, 24) {
		t.Errorf("the middle changed: %v", c)
	}
}

func TestThePackagingFilesAreCurrent(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "packaging")
	svg, err := os.ReadFile(filepath.Join(dir, "logo.svg"))
	if err != nil {
		t.Fatalf("%v (run go generate ./internal/gui/icon)", err)
	}
	if string(svg) != SVG() {
		t.Error("packaging/logo.svg is not current: run go generate ./internal/gui/icon")
	}
	for _, size := range Sizes {
		path := filepath.Join(dir, "icons", "soft-"+strconv.Itoa(size)+".png")
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("%v (run go generate ./internal/gui/icon)", err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		want := Draw(size)
		if img.Bounds() != want.Bounds() {
			t.Fatalf("%s is %v, want %v", path, img.Bounds(), want.Bounds())
		}
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				if color.NRGBAModel.Convert(img.At(x, y)) != want.NRGBAAt(x, y) {
					t.Fatalf("%s is not current at %d,%d: run go generate ./internal/gui/icon", path, x, y)
				}
			}
		}
	}
}

func TestTheSVGIsAnSVG(t *testing.T) {
	if !strings.HasPrefix(SVG(), "<svg ") || strings.Contains(SVG(), "<!DOCTYPE") || len(SVG()) > 4<<10 {
		t.Error("the logo's SVG is not a small SVG document without a doctype")
	}
}
