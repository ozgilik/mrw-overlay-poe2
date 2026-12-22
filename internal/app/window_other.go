//go:build !linux

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// overlayKeepsOpenOnFocusChange keeps the Windows behaviour: the price check
// hides when it loses focus.
const overlayKeepsOpenOnFocusChange = false

// startLinuxWindows is a no-op away from Linux.
func startLinuxWindows(*AppService) {}

// windowFocused tells whether the app's window w currently has keyboard focus.
func windowFocused(w application.Window) bool {
	return w != nil && w.IsFocused()
}
