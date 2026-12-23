//go:build linux

package overlay

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type hyprClient struct {
	Address    string `json:"address"`
	Mapped     bool   `json:"mapped"`
	Hidden     bool   `json:"hidden"`
	Visible    bool   `json:"visible"`
	XWayland   bool   `json:"xwayland"`
	Class      string `json:"class"`
	Title      string `json:"title"`
	Pid        int    `json:"pid"`
	At         [2]int `json:"at"`
	Size       [2]int `json:"size"`
	Fullscreen int    `json:"fullscreen"`
	Pinned     bool   `json:"pinned"`
	Workspace  struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"workspace"`
}

var errNoHyprland = errors.New("hyprland socket not found")

func hyprSocketPath() string {
	sig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if sig == "" {
		return ""
	}
	var candidates []string
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		candidates = append(candidates, filepath.Join(dir, "hypr", sig, ".socket.sock"))
	} else if uid := os.Getuid(); uid >= 0 {
		candidates = append(candidates, filepath.Join("/run/user", itoa(uid), "hypr", sig, ".socket.sock"))
	}
	candidates = append(candidates, filepath.Join("/tmp", "hypr", sig, ".socket.sock"))
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// hyprRequest sends one command to Hyprland's request socket and returns its
// reply.
func hyprRequest(cmd string) ([]byte, error) {
	path := hyprSocketPath()
	if path == "" {
		return nil, errNoHyprland
	}
	conn, err := net.DialTimeout("unix", path, 300*time.Millisecond)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(cmd)); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(conn, 8<<20))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// hyprActiveWindow returns Hyprland's active client. ok is false when the
// request failed; a reachable Hyprland with no active window returns the zero
// client and ok true.
func hyprActiveWindow() (hyprClient, bool) {
	data, err := hyprRequest("j/activewindow")
	if err != nil {
		return hyprClient{}, false
	}
	var c hyprClient
	if err := json.Unmarshal(data, &c); err != nil {
		return hyprClient{}, false
	}
	if c.Address == "0x0" {
		c.Address = ""
	}
	return c, true
}

func hyprClients() ([]hyprClient, error) {
	data, err := hyprRequest("j/clients")
	if err != nil {
		return nil, err
	}
	var out []hyprClient
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// xidForHyprClient maps a Hyprland client (XWayland) back to its X11 window.
func xidForHyprClient(c hyprClient) uintptr {
	if c.Pid == 0 {
		return 0
	}
	for _, w := range xWindowList() {
		if int(xWindowPID(w)) != c.Pid {
			continue
		}
		x, y, wd, ht, _, ok := xGeometry(w)
		if !ok {
			continue
		}
		if x == c.At[0] && y == c.At[1] && wd == c.Size[0] && ht == c.Size[1] {
			if c.Title == "" || xTextProp(w, "_NET_WM_NAME") == c.Title || xTextProp(w, "WM_NAME") == c.Title {
				return w
			}
		}
	}
	// The geometry may have changed in the same instant; match pid and title.
	for _, w := range xWindowList() {
		if int(xWindowPID(w)) != c.Pid {
			continue
		}
		if c.Title != "" && (xTextProp(w, "_NET_WM_NAME") == c.Title || xTextProp(w, "WM_NAME") == c.Title) {
			return w
		}
	}
	return 0
}

// hyprFocusXID asks Hyprland to focus the XWayland window xid.
func hyprFocusXID(xid uintptr) bool {
	pid := xWindowPID(xid)
	if pid == 0 {
		return false
	}
	x, y, w, h, _, ok := xGeometry(xid)
	if !ok {
		return false
	}
	clients, err := hyprClients()
	if err != nil {
		return false
	}
	addr := ""
	for _, c := range clients {
		if !c.XWayland || uint32(c.Pid) != pid {
			continue
		}
		if c.At[0] == x && c.At[1] == y && c.Size[0] == w && c.Size[1] == h {
			addr = c.Address
			break
		}
		if addr == "" && c.Title != "" && (c.Title == xTextProp(xid, "_NET_WM_NAME") || c.Title == xTextProp(xid, "WM_NAME")) {
			addr = c.Address
		}
	}
	if addr == "" {
		return false
	}
	reply, err := hyprRequest(`dispatch hl.dsp.focus({ window = "address:` + addr + `" })`)
	if err != nil {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(string(reply)), "ok")
}

// hyprCursorPos reads the compositor's pointer position. Under Hyprland the
// X11 pointer seen by XQueryPointer does not follow the real cursor moved by
// the compositor (and XTest motion does not move the real cursor), so the
// compositor is asked.
func hyprCursorPos() (int, int, bool) {
	data, err := hyprRequest("j/cursorpos")
	if err != nil {
		return 0, 0, false
	}
	var p struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return 0, 0, false
	}
	return p.X, p.Y, true
}

// hyprMoveCursor moves the compositor's pointer to screen pixel (x, y).
func hyprMoveCursor(x, y int) bool {
	reply, err := hyprRequest(fmt.Sprintf(`dispatch hl.dsp.cursor.move({x=%d,y=%d})`, x, y))
	if err != nil {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(string(reply)), "ok")
}

type hyprMonitor struct {
	name   string
	x      int
	y      int
	width  int
	height int
}

// hyprMonitorList reads Hyprland's monitor layout in logical Wayland pixels.
func hyprMonitorList() []hyprMonitor {
	data, err := hyprRequest("j/monitors")
	if err != nil {
		return nil
	}
	var mons []struct {
		Name   string `json:"name"`
		X      int    `json:"x"`
		Y      int    `json:"y"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if err := json.Unmarshal(data, &mons); err != nil {
		return nil
	}
	out := make([]hyprMonitor, 0, len(mons))
	for _, m := range mons {
		out = append(out, hyprMonitor{name: m.Name, x: m.X, y: m.Y, width: m.Width, height: m.Height})
	}
	return out
}

// parseCursorPos parses the "x, y" reply of hyprctl cursorpos.
func parseCursorPos(text string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(text), ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	x, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	y, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return x, y, true
}
