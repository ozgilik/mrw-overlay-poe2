package invscan

import (
	"image/color"
	"reflect"
	"testing"
)

// The templates kept are bounded, whatever the number of icons and cell
// sizes, and dropping them changes no answer.
func TestTemplatesAreBoundedAndTheAnswersTheSame(t *testing.T) {
	var icons []Icon
	for i := range 8 {
		icons = append(icons, Icon{Key: string(rune('a' + i)), Entries: []Entry{{Name: string(rune('A' + i))}},
			Image: blob(64, color.NRGBA{uint8(40 + i*26), uint8(220 - i*24), uint8(60 + i*37%180), 255}, 1+i%7)})
	}
	all, few := NewTemplates(icons), NewTemplates(icons)
	all.limit = 1 << 40
	few.limit = 100 << 10 // a couple of templates
	for _, cell := range []int{53, 60} {
		pad := Pad(float64(cell))
		for i, ic := range icons {
			c := inCell(ic.Image, cell+2*pad, float64(cell)*0.95/float64(cell+2*pad), i%3-1, 1-i%2)
			want, got := all.Matcher(cell).Classify(c), few.Matcher(cell).Classify(c)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("cell %d, icon %d: %+v with few templates, %+v with all", cell, i, got, want)
			}
			if few.held > few.limit {
				t.Fatalf("%d bytes held, the limit is %d", few.held, few.limit)
			}
		}
	}
	if all.held < 4*few.limit {
		t.Fatalf("the unlimited set holds %d bytes only: the test drops nothing", all.held)
	}
	held := 0
	for e := few.used.Front(); e != nil; e = e.Next() {
		h := e.Value.(heldTemplate)
		held += h.img.bytes()
		if few.fine[h.key] != e {
			t.Fatalf("template %v is in the order and not in the set", h.key)
		}
	}
	if held != few.held || few.used.Len() != len(few.fine) {
		t.Fatalf("held %d counted as %d, %d in the order and %d in the set", held, few.held, few.used.Len(), len(few.fine))
	}
}
