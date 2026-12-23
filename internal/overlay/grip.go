package overlay

import (
	"image"
	"image/color"
)

// A grip's size in window (DIP) pixels.
const (
	GripWidth  = 14
	GripHeight = 11
)

var (
	gripGround     = color.RGBA{0x14, 0x11, 0x0c, 0xff}
	gripLine       = color.RGBA{0x5c, 0x4c, 0x30, 0xff}
	gripDots       = color.RGBA{0xb8, 0xa9, 0x88, 0xff}
	gripLineHover  = color.RGBA{0xb8, 0x97, 0x5a, 0xff}
	gripDotsHover  = color.RGBA{0xf3, 0xd3, 0x8a, 0xff}
	gripDotCentres = [4][2]float64{{5.5, 3.5}, {8.5, 3.5}, {5.5, 7.5}, {8.5, 7.5}}
)

// gripPicture draws a grip w×h pixels large: four dots on a dark ground with
// a thin line around it, its corners rounded. The ground is solid, for a
// window takes the mouse only where it shows something. The colours are
// premultiplied, as image.RGBA has them.
func gripPicture(w, h int, hover bool) *image.RGBA {
	line, dots := gripLine, gripDots
	if hover {
		line, dots = gripLineHover, gripDotsHover
	}
	const (
		sub    = 4   // samples per pixel and side
		radius = 2.0 // of the corners; the line is 1 wide
		dot    = 0.7 // half a dot's side
	)
	// inside tells whether a point is in the grip less an edge of inset.
	inside := func(x, y, inset float64) bool {
		x0, y0, x1, y1, r := inset, inset, GripWidth-inset, GripHeight-inset, radius-inset
		if x < x0 || y < y0 || x > x1 || y > y1 {
			return false
		}
		dx, dy := max(x0+r-x, x-x1+r, 0), max(y0+r-y, y-y1+r, 0)
		return dx*dx+dy*dy <= r*r
	}
	at := func(x, y float64) color.RGBA {
		switch {
		case !inside(x, y, 0):
			return color.RGBA{}
		case !inside(x, y, 1):
			return line
		}
		for _, c := range gripDotCentres {
			if max(x-c[0], c[0]-x) <= dot && max(y-c[1], c[1]-y) <= dot {
				return dots
			}
		}
		return gripGround
	}
	pic := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var r, g, b, a int
			for i := range sub * sub {
				c := at((float64(x)+(float64(i%sub)+0.5)/sub)*GripWidth/float64(w), (float64(y)+(float64(i/sub)+0.5)/sub)*GripHeight/float64(h))
				r, g, b, a = r+int(c.R), g+int(c.G), b+int(c.B), a+int(c.A)
			}
			const n = sub * sub
			pic.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(a / n)})
		}
	}
	return pic
}
