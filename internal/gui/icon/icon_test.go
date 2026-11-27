package icon

import "testing"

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
