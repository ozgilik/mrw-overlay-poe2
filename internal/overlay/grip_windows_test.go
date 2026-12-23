//go:build windows

package overlay

import (
	"image"
	"sync"
	"testing"
	"time"
)

// A grip is placed off the screen while its own thread hears of the pointer
// coming and going; pressed, it calls down.
func TestGripWindow(t *testing.T) {
	pressed := make(chan bool, 1)
	g := NewGrip(func() { pressed <- true })
	if g.Handle() != 0 || g.Shown() {
		t.Fatal("made before it is needed")
	}
	g.Hide()
	at := image.Rect(-4000, -4000, -3979, -3984)
	g.Show(at)
	hwnd := g.Handle()
	if hwnd == 0 || !g.Shown() || !WindowVisible(hwnd) {
		t.Fatalf("window %#x, shown %v", hwnd, g.Shown())
	}
	if r, ok := WindowRect(hwnd); !ok || r != at {
		t.Fatalf("at %v, want %v", r, at)
	}
	if ForegroundWindow() == hwnd {
		t.Error("it took the keyboard")
	}
	if !ExcludeFromCapture(hwnd, true) || !ExcludeFromCapture(hwnd, false) {
		t.Error("it cannot be left out of a screen read")
	}

	drawings := func() int {
		n, _, _ := user32.NewProc("GetGuiResources").Call(^uintptr(0), 0) // this process, GDI objects
		return int(n)
	}
	before := drawings()
	send := user32.NewProc("SendMessageW")
	done := make(chan bool)
	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := range 200 {
				send.Call(hwnd, wmMouseMove, 0, 0)
				if i%2 == 0 {
					send.Call(hwnd, wmMouseLeave, 0, 0)
				}
			}
		}()
		go func() {
			defer wg.Done()
			for i := range 200 {
				g.Show(at.Add(image.Pt(i, i)))
				if i%10 == 0 {
					g.Hide()
				}
			}
			g.Show(image.Rect(-4000, -4000, -3986, -3989))
		}()
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the grip's thread and its caller wait for each other")
	}
	if after := drawings(); after > before+10 {
		t.Errorf("%d drawing objects, %d before: its pictures are not given back", after, before)
	}
	if r, _ := WindowRect(hwnd); r.Dx() != 14 || r.Dy() != 11 {
		t.Errorf("%dx%d on a screen of another scale", r.Dx(), r.Dy())
	}

	send.Call(hwnd, wmLButtonDown, 0, 0)
	select {
	case <-pressed:
	case <-time.After(2 * time.Second):
		t.Error("pressed, and nobody told")
	}
	g.Hide()
	if g.Shown() || WindowVisible(hwnd) {
		t.Error("still on the screen")
	}
}
