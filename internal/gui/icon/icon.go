// Package icon draws Soft's logo: a teal rounded square with a white arrow that goes down into
// a tray, "install". It is drawn in code, so that every size is sharp and the files of
// packaging/ can be made from it (step 4.5).
package icon

import (
	"image"
	"image/color"
	"math"
)

// The colors of the logo: a teal from the top to the bottom, and white.
var (
	top    = color.NRGBA{R: 0x26, G: 0xA6, B: 0x9A, A: 0xFF}
	bottom = color.NRGBA{R: 0x00, G: 0x69, B: 0x5C, A: 0xFF}
	white  = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
)

// samples is the side of the grid of samples taken in each pixel, for smooth edges.
const samples = 4

// Draw draws the logo in a square of size pixels.
func Draw(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var square, mark int
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					u := (float64(x) + (float64(sx)+0.5)/samples) / s
					v := (float64(y) + (float64(sy)+0.5)/samples) / s
					if inSquare(u, v) {
						square++
						if inMark(u, v) {
							mark++
						}
					}
				}
			}
			if square == 0 {
				continue
			}
			t := (float64(y) + 0.5) / s
			bg := mix(top, bottom, t)
			c := mix(bg, white, float64(mark)/float64(square))
			c.A = uint8(math.Round(255 * float64(square) / (samples * samples)))
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// mix is a + (b-a)·t, per channel.
func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(p, q uint8) uint8 { return uint8(math.Round(float64(p) + (float64(q)-float64(p))*t)) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}

// The rounded square fills the image but a margin; its corners have the radius r.
const (
	margin = 0.06
	radius = 0.2
)

// inSquare says whether the point (u, v) of the unit square is inside the rounded square.
func inSquare(u, v float64) bool {
	lo, hi := margin, 1-margin
	if u < lo || u > hi || v < lo || v > hi {
		return false
	}
	cx := math.Max(lo+radius, math.Min(u, hi-radius))
	cy := math.Max(lo+radius, math.Min(v, hi-radius))
	return (u-cx)*(u-cx)+(v-cy)*(v-cy) <= radius*radius
}

// inMark says whether the point (u, v) is on the white mark: the arrow's shaft and head, and
// the tray under it.
func inMark(u, v float64) bool {
	// The shaft.
	if math.Abs(u-0.5) <= 0.065 && v >= 0.2 && v <= 0.52 {
		return true
	}
	// The head: a triangle from (0.3, 0.46) and (0.7, 0.46) down to (0.5, 0.66).
	if v >= 0.46 && v <= 0.66 && math.Abs(u-0.5) <= (0.66-v)*1.0 {
		return true
	}
	// The tray: a bottom bar and two short walls.
	if v >= 0.72 && v <= 0.8 && u >= 0.24 && u <= 0.76 {
		return true
	}
	if v >= 0.6 && v <= 0.8 && (math.Abs(u-0.28) <= 0.04 || math.Abs(u-0.72) <= 0.04) {
		return true
	}
	return false
}

// amber is the color of the mark that says updates are available.
var amber = color.NRGBA{R: 0xFF, G: 0xB3, B: 0x00, A: 0xFF}

// DrawMarked draws the logo with an amber dot at its top right corner: updates are available.
func DrawMarked(size int) *image.NRGBA {
	img := Draw(size)
	s := float64(size)
	cx, cy, r := 0.8*s, 0.2*s, 0.2*s
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			inside := 0
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					dx := float64(x) + (float64(sx)+0.5)/samples - cx
					dy := float64(y) + (float64(sy)+0.5)/samples - cy
					if dx*dx+dy*dy <= r*r {
						inside++
					}
				}
			}
			if inside == 0 {
				continue
			}
			t := float64(inside) / (samples * samples)
			under := img.NRGBAAt(x, y)
			c := mix(under, amber, t)
			c.A = uint8(math.Max(float64(under.A), math.Round(255*t)))
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// Sizes are the sizes of the PNG files of packaging/icons, one for each folder of the icon theme
// that a desktop asks for most.
var Sizes = []int{16, 24, 32, 48, 64, 128, 256, 512}

// SVG is the logo as an SVG document: the same shapes as Draw, for the scalable folder of the
// icon theme.
func SVG() string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="512" height="512">
  <defs>
    <linearGradient id="teal" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#26A69A"/>
      <stop offset="1" stop-color="#00695C"/>
    </linearGradient>
  </defs>
  <rect x="6" y="6" width="88" height="88" rx="20" fill="url(#teal)"/>
  <g fill="#FFFFFF">
    <rect x="43.5" y="20" width="13" height="32"/>
    <path d="M30 46 L70 46 L50 66 Z"/>
    <rect x="24" y="72" width="52" height="8"/>
    <rect x="24" y="60" width="8" height="20"/>
    <rect x="68" y="60" width="8" height="20"/>
  </g>
</svg>
`
}
