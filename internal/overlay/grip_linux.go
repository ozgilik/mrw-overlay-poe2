//go:build linux

package overlay

import (
	"image"
	"sync"
)

// Grip is the handle a box over the game is dragged by. On Linux the grip is
// a small web page of its own (made lazily with the app's other pages); the
// app binds its show/hide/handle operations here and the page's pointer drag
// calls back into DragBox.
type Grip struct {
	down func()

	mu       sync.Mutex
	showFn   func(image.Rectangle)
	hideFn   func()
	handleFn func() uintptr
	shown    bool
}

func NewGrip(down func()) *Grip { return &Grip{down: down} }

// Bind gives the grip the app's page operations.
func (g *Grip) Bind(show func(image.Rectangle), hide func(), handle func() uintptr) {
	g.mu.Lock()
	g.showFn, g.hideFn, g.handleFn = show, hide, handle
	g.mu.Unlock()
}

func (g *Grip) Handle() uintptr {
	g.mu.Lock()
	fn := g.handleFn
	g.mu.Unlock()
	if fn == nil {
		return 0
	}
	return fn()
}

func (g *Grip) Shown() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.shown
}

func (g *Grip) Show(r image.Rectangle) {
	if r.Empty() {
		return
	}
	g.mu.Lock()
	fn := g.showFn
	g.shown = true
	g.mu.Unlock()
	if fn != nil {
		fn(r)
	}
}

func (g *Grip) Hide() {
	g.mu.Lock()
	fn := g.hideFn
	g.shown = false
	g.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// BindGrip hands a Linux grip the app's page operations.
func BindGrip(g *Grip, show func(image.Rectangle), hide func(), handle func() uintptr) {
	if g != nil {
		g.Bind(show, hide, handle)
	}
}
