package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"slices"
	"testing"
)

// pngOf makes a PNG of width by height pixels.
func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestICNS(t *testing.T) {
	p16, p32 := pngOf(t, 16, 16), pngOf(t, 32, 32)
	data := ICNS([][]byte{pngOf(t, 48, 48), p32, pngOf(t, 30, 16), []byte("not a png"), p16, pngOf(t, 16, 16)})
	if string(data[:4]) != "icns" || int(binary.BigEndian.Uint32(data[4:8])) != len(data) {
		t.Fatalf("the header is %q", data[:8])
	}
	var kinds []string
	for rest := data[8:]; len(rest) > 0; {
		size := int(binary.BigEndian.Uint32(rest[4:8]))
		if size < 8 || size > len(rest) {
			t.Fatalf("an entry of %d bytes in %d", size, len(rest))
		}
		kind, body := string(rest[:4]), rest[8:size]
		kinds = append(kinds, kind)
		want := p32
		if kind == "icp4" {
			want = p16
		}
		if !bytes.Equal(body, want) {
			t.Errorf("%s does not hold its PNG", kind)
		}
		rest = rest[size:]
	}
	// 16 is icp4; 32 is icp5 and 16@2x (ic11); 48, the rectangle and the text are left out.
	if !slices.Equal(kinds, []string{"ic11", "icp4", "icp5"}) {
		t.Errorf("the types are %v", kinds)
	}
	if got := ICNS([][]byte{pngOf(t, 48, 48)}); got != nil {
		t.Errorf("ICNS() without a fitting PNG = %d bytes", len(got))
	}
}
