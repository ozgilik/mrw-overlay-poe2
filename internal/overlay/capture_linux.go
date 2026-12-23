//go:build linux

package overlay

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// EscapeDown reports whether Escape is held down now.
func EscapeDown() bool { return xKeyDownSymbol("Escape") }

// AltDown reports whether Alt is down, the player's or one pressed here.
func AltDown() bool { return xKeyDownSymbol("Alt_L") || xKeyDownSymbol("Alt_R") }

func shiftDown() bool { return xKeyDownSymbol("Shift_L") || xKeyDownSymbol("Shift_R") }
func ctrlDown() bool  { return xKeyDownSymbol("Control_L") || xKeyDownSymbol("Control_R") }

// altSettle is how long the game is given between an Alt pressed here and
// the copy keys: it draws the item's advanced text first. altGone is the same
// for an Alt that has come up, and altRelease how long the player is given to
// let the shortcut go before its Alt is lifted here.
const (
	altSettle  = 90 * time.Millisecond
	altGone    = 60 * time.Millisecond
	altRelease = 250 * time.Millisecond
	altJoin    = 25 * time.Millisecond
)

// CopyUnderAlt asks for the hovered item's advanced text under the Alt the
// player is holding for the shortcut, so the game sees no second Alt and its
// tooltip does not flicker. It reports whether the keys were sent: not once
// that Alt is up.
func CopyUnderAlt() bool {
	if !AltDown() || ctrlDown() || shiftDown() {
		return false
	}
	time.Sleep(altJoin)
	if !AltDown() || ctrlDown() || shiftDown() {
		return false
	}
	pressCopy()
	return true
}

// CopyItem asks the game for the hovered item's plain text (Ctrl+C). Any
// modifier the shortcut is holding has to be up first: the X11 passive grab
// belongs to the shortcut while its keys are down and would swallow the
// synthetic Ctrl+C (so a Ctrl+D shortcut saw no item), and the game copies no
// currency while Alt is down.
func CopyItem() error {
	held := AltDown() || shiftDown() || ctrlDown()
	if held {
		deadline := time.Now().Add(altRelease)
		for (AltDown() || shiftDown() || ctrlDown()) && time.Now().Before(deadline) {
			time.Sleep(4 * time.Millisecond)
		}
		if AltDown() {
			xFakeKeySymbol("Alt_L", false)
		}
		if ctrlDown() {
			xFakeKeySymbol("Control_L", false)
		}
		time.Sleep(altGone)
	}
	pressCopy()
	return nil
}

// CopyAdvancedItem asks the game for the hovered item's text with its
// modifiers' tiers and ranges (Ctrl+Alt+C); only items with modifiers have
// one.
func CopyAdvancedItem() (release func(), err error) {
	if CopyUnderAlt() {
		return func() {}, nil
	}
	// The game needs Alt held as Ctrl+C goes out to copy the advanced text
	// (modifier tiers and ranges). Lift our Alt again once the text arrived.
	xFakeKeySymbol("Alt_L", true)
	time.Sleep(altSettle)
	pressCopy()
	return func() { xFakeKeySymbol("Alt_L", false) }, nil
}

// WaitShortcutReleased waits until every key of hotkey is up before the copy
// keys are sent. The global shortcut's X11 passive grab stays active while
// its keys are held and would route the synthesized Ctrl+C to the grabbing
// client instead of the game; that happened when Ctrl came up before D. If a
// key is still held after the wait, it is released here to end the grab.
func WaitShortcutReleased(hotkey string) {
	names := shortcutKeyNames(hotkey)
	if len(names) == 0 {
		return
	}
	deadline := time.Now().Add(altRelease + 250*time.Millisecond)
	for time.Now().Before(deadline) {
		down := false
		for _, n := range names {
			if xKeyDownSymbol(n) {
				down = true
				break
			}
		}
		if !down {
			return
		}
		time.Sleep(4 * time.Millisecond)
	}
	for _, n := range names {
		if xKeyDownSymbol(n) {
			xFakeKeySymbol(n, false)
		}
	}
	time.Sleep(altGone)
}

func shortcutKeyNames(hotkey string) []string {
	parts := strings.Split(hotkey, "+")
	var names []string
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		switch strings.ToLower(p) {
		case "alt":
			names = append(names, "Alt_L", "Alt_R")
		case "ctrl", "control":
			names = append(names, "Control_L", "Control_R")
		case "shift":
			names = append(names, "Shift_L", "Shift_R")
		case "super", "meta", "win":
			names = append(names, "Super_L", "Super_R")
		case "space":
			names = append(names, "space")
		case "enter", "return":
			names = append(names, "Return")
		case "esc", "escape":
			names = append(names, "Escape")
		case "tab":
			names = append(names, "Tab")
		default:
			if len(p) == 1 {
				names = append(names, strings.ToLower(p))
			} else {
				names = append(names, p)
			}
		}
	}
	return names
}

func pressCopy() {
	xFakeKeySymbol("Control_L", true)
	xFakeKeySymbol("c", true)
	time.Sleep(20 * time.Millisecond)
	xFakeKeySymbol("c", false)
	xFakeKeySymbol("Control_L", false)
}

// ClipboardSequence changes whenever the clipboard does.
func ClipboardSequence() uint32 {
	return clipboardSequence()
}

// PasteChatLine sends the clipboard as one chat line, the way trade tools do:
// Enter opens the chat, Ctrl+A and Ctrl+V replace whatever was typed there,
// Enter sends it. The player's own modifiers are let go first, or Enter
// would arrive as Ctrl+Enter.
func PasteChatLine() {
	deadline := time.Now().Add(300 * time.Millisecond)
	for (AltDown() || ctrlDown() || shiftDown()) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	xFakeKeySymbol("Return", true)
	xFakeKeySymbol("Return", false)
	xFakeKeySymbol("Control_L", true)
	xFakeKeySymbol("a", true)
	xFakeKeySymbol("a", false)
	xFakeKeySymbol("v", true)
	xFakeKeySymbol("v", false)
	xFakeKeySymbol("Control_L", false)
	xFakeKeySymbol("Return", true)
	xFakeKeySymbol("Return", false)
}

// CursorPosition returns the pointer's place on the screen in X11
// coordinates, the same space as WindowRect and GameClient. Under Hyprland
// the compositor reports logical Wayland coordinates, translated here.
func CursorPosition() (int, int, bool) {
	if x, y, ok := hyprCursorPos(); ok {
		x, y = waylandToX11Point(x, y)
		return x, y, true
	}
	x, y, _, ok := xPointer()
	return x, y, ok
}

// ClickOrEscape reports whether a mouse button or Escape is held down now,
// anywhere.
func ClickOrEscape() bool {
	return LeftButtonDown() || MouseButtonDown() || EscapeDown()
}

// LeftButtonDown reports whether the left mouse button is held down now.
func LeftButtonDown() bool { return xButtonDown(1) }

// MouseButtonDown reports whether a mouse button is held down now.
func MouseButtonDown() bool {
	return xButtonDown(1) || xButtonDown(2) || xButtonDown(3)
}

// MoveCursor puts the mouse pointer at X11 screen pixel (x, y) (the space of
// WindowRect and GameClient). Under Hyprland the request is translated to
// logical Wayland coordinates; XTest motion is the fallback elsewhere.
func MoveCursor(x, y int) bool {
	wx, wy := x11ToWaylandPoint(x, y)
	if hyprMoveCursor(wx, wy) {
		return true
	}
	return xMovePointer(x, y)
}

// ExcludeFromCapture is a Windows display-affinity feature; on Wayland the
// compositor owns capture and can put nothing in or out of a screen read.
func ExcludeFromCapture(uintptr, bool) bool { return false }

// captureScreen copies the screen area as top-down BGRA with opaque alpha.
func captureScreen(area image.Rectangle) ([]byte, error) {
	if area.Empty() {
		return nil, errors.New("empty area")
	}
	// Callers pass X11 rectangles; grim works in Hyprland's logical output
	// coordinates, which differ when the monitors are stacked.
	grimArea := x11ToWaylandRect(area)
	geom := strconv.Itoa(grimArea.Min.X) + "," + strconv.Itoa(grimArea.Min.Y) + " " +
		strconv.Itoa(grimArea.Dx()) + "x" + strconv.Itoa(grimArea.Dy())
	cmd := exec.Command("grim", "-g", geom, "-t", "png", "-")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := errBuf.String()
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New("grim: " + msg)
	}
	img, err := png.Decode(&out)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pixels := make([]byte, w*h*4)
	switch src := img.(type) {
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			row := src.Pix[y*src.Stride : y*src.Stride+w*4]
			dst := pixels[y*w*4:]
			for x := 0; x < w; x++ {
				i := x * 4
				dst[i], dst[i+1], dst[i+2], dst[i+3] = row[i+2], row[i+1], row[i], 255
			}
		}
	case *image.RGBA:
		for y := 0; y < h; y++ {
			row := src.Pix[y*src.Stride : y*src.Stride+w*4]
			dst := pixels[y*w*4:]
			for x := 0; x < w; x++ {
				i := x * 4
				dst[i], dst[i+1], dst[i+2], dst[i+3] = row[i+2], row[i+1], row[i], 255
			}
		}
	default:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				i := (y*w + x) * 4
				pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = byte(bl>>8), byte(g>>8), byte(r>>8), 255
			}
		}
	}
	return pixels, nil
}

func bgraToRGBA(pixels []byte, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i+3 < len(pixels) && i+3 < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], 255
	}
	return img
}

// CaptureGameClient copies the game's client area off the screen, and
// tells where it is (physical pixels).
func CaptureGameClient() (*image.RGBA, image.Rectangle, error) {
	area, ok := GameClient()
	if !ok {
		return nil, image.Rectangle{}, errors.New("game window not found")
	}
	if area.Empty() {
		return nil, image.Rectangle{}, errors.New("game window has no area")
	}
	pixels, err := captureScreen(area)
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	return bgraToRGBA(pixels, area.Dx(), area.Dy()), area, nil
}

// CaptureScreenRect copies screen rectangle r (physical pixels) as RGBA.
func CaptureScreenRect(r image.Rectangle) (*image.RGBA, error) {
	if r.Empty() {
		return nil, errors.New("empty area")
	}
	pixels, err := captureScreen(r)
	if err != nil {
		return nil, err
	}
	return bgraToRGBA(pixels, r.Dx(), r.Dy()), nil
}
