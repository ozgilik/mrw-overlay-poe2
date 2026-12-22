//go:build windows

package overlay

// WindowHandle returns the Windows HWND already used by the overlay.
func WindowHandle(h uintptr) uintptr { return h }
