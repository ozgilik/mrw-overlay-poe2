package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/overlay"
)

// winHandle turns a Wails window into the handle the overlay package works
// with: the native window on Windows, and the X11 window id on Linux (Wails
// hands out a GtkWidget* there, which overlay.WindowHandle maps).
func winHandle(w application.Window) uintptr {
	if w == nil {
		return 0
	}
	return overlay.WindowHandle(uintptr(w.NativeWindow()))
}
