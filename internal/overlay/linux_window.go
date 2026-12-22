//go:build linux

package overlay

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// nativeWindowToken stands for a foreground window that has no X11 window:
// a native Wayland window or an empty workspace. It is nonzero so callers
// see that focus is not on the game, and is never a real X11 id.
const nativeWindowToken = ^uintptr(0)

var (
	winMu      sync.Mutex
	widgetXIDs = map[uintptr]uintptr{} // GtkWidget* -> X11 window
	xidWidgets = map[uintptr]uintptr{} // X11 window -> GtkWidget*
	gamePIDs   = map[uint32]bool{}
	gamePIDsMu sync.Mutex
)

// RegisterWindow records a Wails window's X11 id before it is first shown,
// gives it its own WM_CLASS and title (so Hyprland rules can tell the many
// windows of this one process apart) and makes it click-through when asked.
// It must be called on the GTK main thread.
func RegisterWindow(widget uintptr, class, title string, clickThrough bool) uintptr {
	if widget == 0 {
		return 0
	}
	xid := widgetRealizeXID(widget)
	if xid == 0 {
		return 0
	}
	// Wails' DisableResize maps to gtk_window_set_resizable(FALSE), which
	// fixes the window at GTK's default 200x200 so the compositor ignores
	// the sizes the app places boxes and grips at. Frameless windows have no
	// compositor border to drag anyway, so allow programmatic resizes.
	gtkSetResizable(widget, true)
	winMu.Lock()
	widgetXIDs[widget] = xid
	xidWidgets[xid] = widget
	winMu.Unlock()
	// Do these through GDK while on the GTK main thread: the overlay's own
	// X11 connection is serviced by its worker goroutine, and blocking the
	// GTK main loop on it while XWayland is still delivering startup events
	// can deadlock the X server.
	if class != "" {
		gdkSetClassTitle(widget, class, title)
	}
	if clickThrough {
		gdkSetClickThrough(widget, true)
	}
	return xid
}

// EnableWindowResize lets the app resize a Wails window: Wails' DisableResize
// calls gtk_window_set_resizable(FALSE), which pins the window to the size it
// had when the page's runtime became ready. Must run on the GTK main thread.
func EnableWindowResize(widget uintptr) {
	if widget != 0 {
		gtkSetResizable(widget, true)
	}
}

// WindowHandle converts a window handle from the framework (a GtkWidget* on
// Linux, an HWND on Windows) into the X11 window id overlay functions use.
func WindowHandle(h uintptr) uintptr { return resolveXID(h) }

func resolveXID(h uintptr) uintptr {
	if h == 0 || h == nativeWindowToken {
		return 0
	}
	winMu.Lock()
	if x, ok := widgetXIDs[h]; ok {
		winMu.Unlock()
		return x
	}
	if _, ok := xidWidgets[h]; ok {
		winMu.Unlock()
		return h
	}
	winMu.Unlock()
	if _, _, _, _, _, ok := xGeometry(h); ok {
		return h
	}
	return 0
}

// SetClickThrough makes a window pass all pointer input through (on) or
// receive it again (off).
func SetClickThrough(h uintptr, on bool) {
	if xid := resolveXID(h); xid != 0 {
		xSetClickThrough(xid, on)
	}
}

func xWindowPID(xid uintptr) uint32 {
	if xid == 0 || xid == nativeWindowToken {
		return 0
	}
	return uint32(xCardinal(xid, "_NET_WM_PID"))
}

func isGamePID(pid uint32) bool {
	if pid == 0 {
		return false
	}
	gamePIDsMu.Lock()
	if v, ok := gamePIDs[pid]; ok {
		gamePIDsMu.Unlock()
		return v
	}
	gamePIDsMu.Unlock()
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	v := err == nil && strings.Contains(strings.ToLower(string(raw)), "pathofexile")
	gamePIDsMu.Lock()
	gamePIDs[pid] = v
	gamePIDsMu.Unlock()
	return v
}

// ForegroundWindow returns the X11 id of the window that currently receives
// keyboard input. A native Wayland window (or an empty workspace) is reported
// as nativeWindowToken.
func ForegroundWindow() uintptr {
	if w := xActiveWindow(); w != 0 {
		return w
	}
	if c, ok := hyprActiveWindow(); ok {
		if c.Address != "" {
			if c.XWayland {
				if x := xidForHyprClient(c); x != 0 {
					return x
				}
			}
			return nativeWindowToken
		}
		return nativeWindowToken
	}
	return 0
}

// WindowPID returns the process that owns hwnd, or 0.
func WindowPID(hwnd uintptr) uint32 {
	return xWindowPID(resolveXID(hwnd))
}

// IsGameWindow reports whether hwnd belongs to a Path of Exile client.
func IsGameWindow(hwnd uintptr) bool {
	xid := resolveXID(hwnd)
	if xid == 0 {
		return false
	}
	return isGamePID(xWindowPID(xid))
}

func isGameXID(xid uintptr) bool {
	return xid != 0 && xid != nativeWindowToken && isGamePID(xWindowPID(xid))
}

// gameWindow returns the largest mapped window of the game process. The
// client can open small helper windows with the same class (popups, IME);
// preferring the foreground window could pick one of those and place or
// capture relative to it instead of the game.
func gameWindow() uintptr {
	var best uintptr
	var bestArea int64
	for _, w := range xWindowList() {
		if !isGameXID(w) {
			continue
		}
		_, _, wd, ht, mapped, ok := xGeometry(w)
		if !ok || !mapped || wd <= 0 || ht <= 0 {
			continue
		}
		if a := int64(wd) * int64(ht); a > bestArea {
			best, bestArea = w, a
		}
	}
	return best
}

// GameLogPath is the game's Client.txt for the game window hwnd: the client
// writes it in a logs folder beside its executable, wherever it is installed.
// Under Proton that directory is the process's working directory.
func GameLogPath(hwnd uintptr) string {
	pid := WindowPID(hwnd)
	if pid == 0 {
		return ""
	}
	cwd, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
	if err != nil || cwd == "" {
		return ""
	}
	return filepath.Join(cwd, "logs", "Client.txt")
}

// GameClient returns the game's client area on the screen, in physical
// pixels.
func GameClient() (image.Rectangle, bool) {
	g := gameWindow()
	if g == 0 {
		return image.Rectangle{}, false
	}
	x, y, w, h, mapped, ok := xGeometry(g)
	if !ok || !mapped || w <= 0 || h <= 0 {
		return image.Rectangle{}, false
	}
	return image.Rect(x, y, x+w, y+h), true
}

// GameSize returns the physical size of the game window's client area.
func GameSize() (int, int, bool) {
	r, ok := GameClient()
	if !ok {
		return 0, 0, false
	}
	return r.Dx(), r.Dy(), true
}

// GameCenter returns the physical centre of the game window.
func GameCenter() (int, int, bool) {
	r, ok := GameClient()
	if !ok {
		return 0, 0, false
	}
	return r.Min.X + r.Dx()/2, r.Min.Y + r.Dy()/2, true
}

// WindowRect returns a window's place on the screen, in physical pixels.
func WindowRect(hwnd uintptr) (image.Rectangle, bool) {
	xid := resolveXID(hwnd)
	if xid == 0 {
		return image.Rectangle{}, false
	}
	x, y, w, h, _, ok := xGeometry(xid)
	if !ok || w <= 0 || h <= 0 {
		return image.Rectangle{}, false
	}
	return image.Rect(x, y, x+w, y+h), true
}

func placementBounds(xid uintptr) image.Rectangle {
	if r, ok := GameClient(); ok {
		return r
	}
	if r, ok := xScreenRect(); ok {
		// Use the monitor the window is on when Hyprland tells us; otherwise
		// the whole X screen.
		if x, y, w, h, _, ok := xGeometry(xid); ok && w > 0 && h > 0 {
			cx, cy := x+w/2, y+h/2
			if mon, ok := hyprMonitorAt(cx, cy); ok {
				return image.Rect(mon[0], mon[1], mon[0]+mon[2], mon[1]+mon[3])
			}
		}
		return r
	}
	return image.Rectangle{}
}

func hyprMonitorAt(x, y int) ([4]int, bool) {
	data, err := hyprRequest("j/monitors")
	if err != nil {
		return [4]int{}, false
	}
	var mons []struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	if err := json.Unmarshal(data, &mons); err != nil {
		return [4]int{}, false
	}
	for _, m := range mons {
		if x >= m.X && x < m.X+m.Width && y >= m.Y && y < m.Y+m.Height {
			return [4]int{m.X, m.Y, m.Width, m.Height}, true
		}
	}
	return [4]int{}, false
}

func shiftBox(r *image.Rectangle, b image.Rectangle) {
	w, h := r.Dx(), r.Dy()
	switch {
	case w > b.Dx() || r.Min.X < b.Min.X:
		r.Min.X = b.Min.X
	case r.Max.X > b.Max.X:
		r.Min.X = b.Max.X - w
	}
	switch {
	case h > b.Dy() || r.Min.Y < b.Min.Y:
		r.Min.Y = b.Min.Y
	case r.Max.Y > b.Max.Y:
		r.Min.Y = b.Max.Y - h
	}
	r.Max.X, r.Max.Y = r.Min.X+w, r.Min.Y+h
}

// PlaceInGame moves hwnd inside the game window (centred when center is set)
// and shrinks it when the game window is smaller than it.
func PlaceInGame(hwnd uintptr, center bool) {
	xid := resolveXID(hwnd)
	if xid == 0 {
		return
	}
	r, ok := WindowRect(xid)
	if !ok {
		return
	}
	b := placementBounds(xid)
	if b.Empty() {
		return
	}
	w, h := min(r.Dx(), b.Dx()), min(r.Dy(), b.Dy())
	if center {
		r.Min.X, r.Min.Y = b.Min.X+(b.Dx()-w)/2, b.Min.Y+(b.Dy()-h)/2
	}
	r.Max.X, r.Max.Y = r.Min.X+w, r.Min.Y+h
	shiftBox(&r, b)
	xMoveResize(xid, r.Min.X, r.Min.Y, w, h)
}

// Confine is not needed on Wayland: the compositor keeps floating windows
// where they are put.
func Confine(uintptr) {}

// FocusGame gives keyboard focus back to the game so the synthesized copy
// shortcut reaches it and not our own window. switched reports that focus had
// to be moved; ok that the game is the foreground window afterwards.
func FocusGame() (switched, ok bool) {
	g := gameWindow()
	if g == 0 {
		return false, false
	}
	if ForegroundWindow() == g {
		return false, true
	}
	if hyprFocusXID(g) && waitForeground(g, 250*time.Millisecond) {
		time.Sleep(80 * time.Millisecond)
		return true, true
	}
	xActivate(g)
	if waitForeground(g, 250*time.Millisecond) {
		time.Sleep(80 * time.Millisecond)
		return true, true
	}
	xSetFocus(g)
	if waitForeground(g, 200*time.Millisecond) {
		time.Sleep(80 * time.Millisecond)
		return true, true
	}
	return true, false
}

// FocusWindow gives keyboard focus to the X11 window hwnd.
func FocusWindow(hwnd uintptr) bool {
	xid := resolveXID(hwnd)
	if xid == 0 {
		return false
	}
	if ForegroundWindow() == xid {
		return true
	}
	if hyprFocusXID(xid) && waitForeground(xid, 250*time.Millisecond) {
		return true
	}
	xActivate(xid)
	if waitForeground(xid, 250*time.Millisecond) {
		return true
	}
	xSetFocus(xid)
	return waitForeground(xid, 200*time.Millisecond)
}

func waitForeground(g uintptr, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ForegroundWindow() == g {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ForegroundWindow() == g
}

// MoveTo puts hwnd at the screen rectangle r (physical pixels) without
// showing it or changing its order.
func MoveTo(hwnd uintptr, r image.Rectangle) {
	xid := resolveXID(hwnd)
	if xid == 0 || r.Empty() {
		return
	}
	xMoveResize(xid, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
}

// ShowOver lays hwnd over the screen rectangle r (physical pixels) and shows
// it without taking keyboard focus from the game.
func ShowOver(hwnd uintptr, r image.Rectangle) {
	xid := resolveXID(hwnd)
	if xid == 0 || r.Empty() {
		return
	}
	xMoveResize(xid, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	xMapRaised(xid)
}

// ShowQuietly shows hwnd where it is, above other windows, and leaves the
// keyboard with the game: mapped before Wails shows it, the window is not
// treated as newly mapped and Hyprland does not give it the focus (its
// no_initial_focus rule backs that up for the boxes too).
func ShowQuietly(hwnd uintptr) {
	xid := resolveXID(hwnd)
	if xid != 0 {
		xMapRaised(xid)
	}
}

// WindowVisible reports whether hwnd is shown.
func WindowVisible(hwnd uintptr) bool {
	xid := resolveXID(hwnd)
	return xid != 0 && xVisible(xid)
}

// KeepSeeThrough is a Windows-only workaround for layered window attributes.
func KeepSeeThrough(uintptr) bool { return false }

// Popup is a Windows-only frame style tweak; the GTK windows are frameless.
func Popup(uintptr) {}
