//go:build windows

package overlay

import "github.com/wailsapp/wails/v3/pkg/w32"

var procGetClassLongPtrW = user32.NewProc("GetClassLongPtrW")

const gclpBackground = ^uintptr(9) // GCLP_HBRBACKGROUND, -10

// WindowBrush is the brush the windows of hwnd's class are cleared with. All
// of the framework's windows are of one class, and each opaque one that is
// made gives the class a new brush and leaves the one before to nobody.
func WindowBrush(hwnd uintptr) uintptr {
	brush, _, _ := procGetClassLongPtrW.Call(hwnd, gclpBackground)
	return brush
}

// FreeWindowBrush gives brush, had from WindowBrush, back to Windows once
// hwnd's class has another one.
func FreeWindowBrush(hwnd, brush uintptr) {
	// Up to 31 it stands for a system colour and is no brush.
	if hwnd != 0 && brush > 31 && WindowBrush(hwnd) != brush {
		w32.DeleteObject(w32.HGDIOBJ(brush))
	}
}

// FollowSystemTheme gives hwnd a dark frame while Windows is set to dark
// apps. The framework does so too, but makes the brushes of a dark menu bar
// for every such window, menu or not, and never gives them back.
func FollowSystemTheme(hwnd uintptr) {
	if hwnd != 0 && w32.SupportsThemes() && !w32.IsCurrentlyHighContrastMode() {
		w32.SetTheme(hwnd, w32.IsCurrentlyDarkMode())
	}
}
