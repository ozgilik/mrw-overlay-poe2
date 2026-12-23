package app

import (
	"reflect"
	"unsafe"

	"poe2filter/internal/overlay"
)

// winHandle turns a Wails window (or a page) into the handle the overlay
// package works with: the native window on Windows, and the X11 window id on
// Linux (Wails hands out a GtkWidget* there, which overlay.WindowHandle maps).
func winHandle(w any) uintptr {
	if w == nil {
		return 0
	}
	rv := reflect.ValueOf(w)
	if rv.Kind() == reflect.Ptr && rv.IsNil() {
		return 0
	}
	if nw, ok := w.(interface{ NativeWindow() unsafe.Pointer }); ok {
		if p := nw.NativeWindow(); p != nil {
			return overlay.WindowHandle(uintptr(p))
		}
	}
	return 0
}
