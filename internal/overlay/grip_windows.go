//go:build windows

package overlay

import (
	"errors"
	"image"
	"log"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procLoadCursorW         = user32.NewProc("LoadCursorW")
	procTrackMouseEvent     = user32.NewProc("TrackMouseEvent")
	procUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	procCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
)

const (
	wmMouseActivate = 0x0021
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmMouseLeave    = 0x02A3

	wsExTopmost, wsExToolWindow, wsExNoActivate = 0x8, 0x80, 0x08000000
)

// Grip is the handle a box over the game is dragged by. The box is a web page
// that lets clicks through to the game; the grip takes them, and has nothing
// to show but its picture, so it is a plain window: a few kilobytes, where a
// page is a process of its own.
type Grip struct {
	down func()

	// order lets one caller place the grip at a time. It is held while
	// Windows is called, which then waits for the window's own thread; so
	// that thread never takes it.
	order sync.Mutex
	made  bool

	// mu guards the rest and is never held while Windows is called.
	mu    sync.Mutex
	hwnd  uintptr
	at    image.Rectangle
	shown bool
	hover bool
}

// NewGrip is a grip that calls down when the mouse button is pressed on it.
// Its window is made when it is first shown.
func NewGrip(down func()) *Grip { return &Grip{down: down} }

// Handle is the grip's window, 0 before it was first shown.
func (g *Grip) Handle() uintptr {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.hwnd
}

// Shown tells whether the grip is on the screen.
func (g *Grip) Shown() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.shown
}

// Show puts the grip at the screen rectangle r (physical pixels), above the
// game and without taking the keyboard from it. A grip already shown is only
// moved: raised again it would cover a price check opened over it.
func (g *Grip) Show(r image.Rectangle) {
	if r.Empty() {
		return
	}
	g.order.Lock()
	defer g.order.Unlock()
	if !g.made {
		g.made = true
		made := make(chan uintptr)
		go g.run(made)
		hwnd := <-made
		g.mu.Lock()
		g.hwnd = hwnd
		g.mu.Unlock()
	}
	g.mu.Lock()
	hwnd, resized, shown := g.hwnd, g.at.Size() != r.Size(), g.shown
	g.at = r
	g.shown = hwnd != 0
	g.mu.Unlock()
	if hwnd == 0 {
		return
	}
	if resized {
		g.draw()
	}
	if shown {
		MoveTo(hwnd, r)
	} else {
		ShowOver(hwnd, r)
	}
}

// Hide takes the grip off the screen.
func (g *Grip) Hide() {
	g.order.Lock()
	defer g.order.Unlock()
	g.mu.Lock()
	hwnd, shown := g.hwnd, g.shown
	g.shown = false
	g.mu.Unlock()
	if shown {
		procShowWindow.Call(hwnd, swHide)
	}
}

// draw gives the window its picture as it should be now: the grip may be
// placed on one thread while the pointer comes over it on another.
func (g *Grip) draw() {
	for {
		g.mu.Lock()
		hwnd, size, hover := g.hwnd, g.at.Size(), g.hover
		g.mu.Unlock()
		if hwnd == 0 || size.X <= 0 || size.Y <= 0 {
			return
		}
		if err := setPicture(hwnd, gripPicture(size.X, size.Y, hover)); err != nil {
			log.Printf("grip: %v", err)
			return
		}
		g.mu.Lock()
		same := size == g.at.Size() && hover == g.hover
		g.mu.Unlock()
		if same {
			return
		}
	}
}

// point notes whether the pointer is over the grip.
func (g *Grip) point(over bool) {
	g.mu.Lock()
	changed := g.hover != over
	g.hover = over
	g.mu.Unlock()
	if changed {
		g.draw()
	}
}

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	iconSm                             uintptr
}

var gripClass = sync.OnceValue(func() *uint16 {
	name, _ := syscall.UTF16PtrFromString("MrWOverlayGrip")
	const sizeAll = 32646 // IDC_SIZEALL, the four arrows
	cursor, _, _ := procLoadCursorW.Call(0, sizeAll)
	c := wndClass{proc: syscall.NewCallback(gripProc), cursor: cursor, name: name}
	c.size = uint32(unsafe.Sizeof(c))
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&c))); atom == 0 {
		log.Printf("grip: window class: %v", err)
	}
	return name
})

// grips are the grips by their window, for its messages.
var grips sync.Map

// run makes the grip's window and handles its messages, on a thread of their
// own as Windows wants it, for as long as the app runs.
func (g *Grip) run(made chan<- uintptr) {
	runtime.LockOSThread()
	title, _ := syscall.UTF16PtrFromString("MrW Overlay · Grip")
	hwnd, _, err := procCreateWindowExW.Call(wsExTopmost|wsExToolWindow|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(gripClass())), uintptr(unsafe.Pointer(title)), wsPopup, 0, 0, GripWidth, GripHeight, 0, 0, 0, 0)
	if hwnd == 0 {
		log.Printf("grip: window: %v", err)
		made <- 0
		return
	}
	grips.Store(hwnd, g)
	made <- hwnd
	var msg [48]byte // MSG
	for {
		if r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func gripProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if v, ok := grips.Load(hwnd); ok {
		g := v.(*Grip)
		switch msg {
		case wmMouseActivate:
			return 3 // MA_NOACTIVATE: the game keeps the keyboard
		case wmLButtonDown:
			go g.down()
			return 0
		case wmMouseMove:
			g.point(true)
			track := struct {
				size, flags uint32
				hwnd        uintptr
				hover       uint32
			}{flags: 2 /* TME_LEAVE */, hwnd: hwnd}
			track.size = uint32(unsafe.Sizeof(track))
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&track)))
			return 0
		case wmMouseLeave:
			g.point(false)
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

// setPicture gives the layered window hwnd pic to show, with its
// transparency, and its size.
func setPicture(hwnd uintptr, pic *image.RGBA) error {
	w, h := pic.Rect.Dx(), pic.Rect.Dy()
	info := struct {
		size             uint32
		w, h             int32
		planes, bits     uint16
		compression, len uint32
		perX, perY       int32
		used, important  uint32
	}{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return errors.New("no device context")
	}
	defer procDeleteDC.Call(dc)
	var bits unsafe.Pointer
	bitmap, _, err := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		return err
	}
	defer procDeleteObject.Call(bitmap)
	old, _, _ := procSelectObject.Call(dc, bitmap)
	defer procSelectObject.Call(dc, old)
	px := unsafe.Slice((*[4]byte)(bits), w*h)
	for i := range px {
		p := pic.Pix[i*4 : i*4+4]
		px[i] = [4]byte{p[2], p[1], p[0], p[3]} // blue first
	}
	size, from := [2]int32{int32(w), int32(h)}, [2]int32{}
	blend := uint32(0x01FF0000) // AC_SRC_OVER, opaque but for the picture's own alpha
	const ulwAlpha = 2
	if ok, _, err := procUpdateLayeredWindow.Call(hwnd, 0, 0, uintptr(unsafe.Pointer(&size)), dc, uintptr(unsafe.Pointer(&from)), 0, uintptr(unsafe.Pointer(&blend)), ulwAlpha); ok == 0 {
		return err
	}
	return nil
}
