package overlay

import (
	"image"
	"image/color"
	"testing"
)

func TestGripPicture(t *testing.T) {
	for _, size := range []image.Point{{14, 11}, {21, 16}, {28, 22}} {
		plain, hover := gripPicture(size.X, size.Y, false), gripPicture(size.X, size.Y, true)
		dots := 0
		for y := range size.Y {
			for x := range size.X {
				c := plain.RGBAAt(x, y)
				edge := x == 0 || y == 0 || x == size.X-1 || y == size.Y-1
				if !edge && c.A == 0 {
					t.Fatalf("%v: a click at %d,%d would go through to the game", size, x, y)
				}
				if c.R > c.A || c.G > c.A || c.B > c.A {
					t.Fatalf("%v: %d,%d is not premultiplied: %v", size, x, y, c)
				}
				if c.R > 0x80 {
					dots++
				}
				if mirror := plain.RGBAAt(size.X-1-x, y); !near(c, mirror) {
					t.Fatalf("%v: %d,%d and its mirror differ: %v %v", size, x, y, c, mirror)
				}
			}
		}
		if corner := plain.RGBAAt(0, 0); corner.A > 200 {
			t.Errorf("%v: the corner is not rounded: %v", size, corner)
		}
		if dots < 4 {
			t.Errorf("%v: %d bright pixels, want the four dots", size, dots)
		}
		if a, b := plain.RGBAAt(size.X/2, 0), hover.RGBAAt(size.X/2, 0); b.R <= a.R {
			t.Errorf("%v: the line does not light up under the pointer: %v %v", size, a, b)
		}
	}
}

func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R) <= 1 && d(a.G, b.G) <= 1 && d(a.B, b.B) <= 1 && d(a.A, b.A) <= 1
}
