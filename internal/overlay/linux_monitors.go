//go:build linux

package overlay

import (
	"image"
	"sync"
	"time"
)

// monitorMap ties an X11 output rectangle (what X11 window geometry and
// pointer coordinates use) to the Hyprland monitor rectangle (what grim,
// Hyprland's cursor and dispatchers use). Hyprland lays XWayland's outputs
// out itself, so with stacked monitors the two coordinate spaces can differ
// by more than a translation.
type monitorMap struct {
	name    string
	x11     image.Rectangle
	wayland image.Rectangle
}

var xLayout struct {
	mu   sync.Mutex
	at   time.Time
	list []monitorMap
}

// monitorLayout returns the X11 to Hyprland monitor mapping, refreshing it
// every few seconds so a monitor rearrangement is picked up.
func monitorLayout() []monitorMap {
	xLayout.mu.Lock()
	defer xLayout.mu.Unlock()
	if len(xLayout.list) > 0 && time.Since(xLayout.at) < 3*time.Second {
		return xLayout.list
	}
	xm := x11Monitors()
	hm := hyprMonitorList()
	list := make([]monitorMap, 0, len(xm))
	for i, x := range xm {
		w := x.rect // fall back to the X11 rectangle when Hyprland is unreachable
		for _, h := range hm {
			if h.name == x.name || (len(x.name) == 0 && i < len(hm)) {
				w = image.Rect(h.x, h.y, h.x+h.width, h.y+h.height)
				break
			}
		}
		if w.Empty() {
			continue
		}
		list = append(list, monitorMap{name: x.name, x11: x.rect, wayland: w})
	}
	xLayout.list = list
	xLayout.at = time.Now()
	return list
}

func mapPointInRect(m monitorMap, x, y int) (int, int) {
	sx := m.x11.Dx()
	sy := m.x11.Dy()
	if sx <= 0 || sy <= 0 {
		return x, y
	}
	wx := m.wayland.Min.X + (x-m.x11.Min.X)*m.wayland.Dx()/sx
	wy := m.wayland.Min.Y + (y-m.x11.Min.Y)*m.wayland.Dy()/sy
	return wx, wy
}

func unmapPointInRect(m monitorMap, x, y int) (int, int) {
	wx := m.wayland.Dx()
	wy := m.wayland.Dy()
	if wx <= 0 || wy <= 0 {
		return x, y
	}
	xx := m.x11.Min.X + (x-m.wayland.Min.X)*m.x11.Dx()/wx
	yy := m.x11.Min.Y + (y-m.wayland.Min.Y)*m.x11.Dy()/wy
	return xx, yy
}

func monitorForX11(x, y int) (monitorMap, bool) {
	for _, m := range monitorLayout() {
		if x >= m.x11.Min.X && x <= m.x11.Max.X && y >= m.x11.Min.Y && y <= m.x11.Max.Y {
			return m, true
		}
	}
	return monitorMap{}, false
}

func monitorForWayland(x, y int) (monitorMap, bool) {
	for _, m := range monitorLayout() {
		if x >= m.wayland.Min.X && x <= m.wayland.Max.X && y >= m.wayland.Min.Y && y <= m.wayland.Max.Y {
			return m, true
		}
	}
	return monitorMap{}, false
}

// x11ToWaylandPoint converts X11 root coordinates to Hyprland logical ones.
func x11ToWaylandPoint(x, y int) (int, int) {
	if m, ok := monitorForX11(x, y); ok {
		return mapPointInRect(m, x, y)
	}
	return x, y
}

// waylandToX11Point converts Hyprland logical coordinates to X11 root ones.
func waylandToX11Point(x, y int) (int, int) {
	if m, ok := monitorForWayland(x, y); ok {
		return unmapPointInRect(m, x, y)
	}
	return x, y
}

// x11ToWaylandRect converts an X11 screen rectangle (for example the game's
// client area) to the Hyprland/grim rectangle for the monitor holding it.
func x11ToWaylandRect(r image.Rectangle) image.Rectangle {
	if r.Empty() {
		return r
	}
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	m, ok := monitorForX11(cx, cy)
	if !ok {
		return r
	}
	x0, y0 := mapPointInRect(m, r.Min.X, r.Min.Y)
	x1, y1 := mapPointInRect(m, r.Max.X, r.Max.Y)
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	return image.Rect(x0, y0, x1, y1)
}

// waylandToX11Rect converts a Hyprland logical rectangle to X11 root ones.
func waylandToX11Rect(r image.Rectangle) image.Rectangle {
	if r.Empty() {
		return r
	}
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	m, ok := monitorForWayland(cx, cy)
	if !ok {
		return r
	}
	x0, y0 := unmapPointInRect(m, r.Min.X, r.Min.Y)
	x1, y1 := unmapPointInRect(m, r.Max.X, r.Max.Y)
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	return image.Rect(x0, y0, x1, y1)
}

// x11MonitorAt returns the X11 rectangle of the monitor holding point x,y.
func x11MonitorAt(x, y int) (image.Rectangle, bool) {
	if m, ok := monitorForX11(x, y); ok {
		return m.x11, true
	}
	return image.Rectangle{}, false
}
