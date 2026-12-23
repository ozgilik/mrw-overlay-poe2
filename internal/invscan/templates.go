package invscan

import (
	"container/list"
	"sync"
)

// templateLimit is how many bytes of full-size templates are kept. A stash
// tab or an inventory uses about as much in one read; the templates of every
// icon at every size would be several times that.
const templateLimit = 64 << 20

// Templates are the icons at the sizes they are matched at. One set serves
// the matchers of every cell size (the inventory's, each kind of stash
// tab's): the rough pass has one size for all of them, and cells of nearly
// the same side share their full-size templates. Those are made when first
// needed and, past templateLimit, dropped again, the longest unused first; a
// template made again is the same to the last bit.
type Templates struct {
	icons  []Icon
	coarse []Img
	limit  int

	mu   sync.Mutex
	fine map[templateKey]*list.Element
	used *list.List // of heldTemplate, the last used first
	held int        // bytes in fine
}

type templateKey struct{ icon, side int }

type heldTemplate struct {
	key templateKey
	img Img
}

// NewTemplates prepares the icons.
func NewTemplates(icons []Icon) *Templates {
	t := &Templates{icons: icons, limit: templateLimit, fine: map[templateKey]*list.Element{}, used: list.New()}
	side := int(coarseCell * coarseScale)
	for _, ic := range icons {
		t.coarse = append(t.coarse, fit(fromIcon(ic.Image), side))
	}
	return t
}

// Matcher is the matcher for cells of the given side in pixels.
func (t *Templates) Matcher(cell int) *Matcher { return &Matcher{Templates: t, cell: cell} }

// at is icon i scaled into a side×side template.
func (t *Templates) at(i, side int) Img {
	key := templateKey{i, side}
	t.mu.Lock()
	if e, ok := t.fine[key]; ok {
		t.used.MoveToFront(e)
		img := e.Value.(heldTemplate).img
		t.mu.Unlock()
		return img
	}
	t.mu.Unlock()
	img := fit(fromIcon(t.icons[i].Image), side)
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.fine[key]; ok {
		return img // made by another cell meanwhile
	}
	t.fine[key] = t.used.PushFront(heldTemplate{key, img})
	t.held += img.bytes()
	for t.held > t.limit && t.used.Len() > 1 {
		old := t.used.Remove(t.used.Back()).(heldTemplate)
		delete(t.fine, old.key)
		t.held -= old.img.bytes()
	}
	return img
}

// bytes is the memory m's pixels take.
func (m Img) bytes() int { return 4 * (cap(m.Pix) + cap(m.Mask)) }
