//go:build !linux

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// overlayKeepsOpenOnFocusChange keeps the Windows behaviour: the price check
// hides when it loses focus.
const overlayKeepsOpenOnFocusChange = false

// overlayTakesFocusOnOpen keeps the Windows behaviour: the game keeps the
// keyboard while the price check is open over it.
const overlayTakesFocusOnOpen = false

// startLinuxWindows is a no-op away from Linux.
func startLinuxWindows(*AppService) {}

// windowFocused tells whether the app's window w currently has keyboard focus.
func windowFocused(w application.Window) bool {
	return w != nil && w.IsFocused()
}

// waitShortcutReleased is a no-op away from Linux.
func waitShortcutReleased(string) {}

// focusOverlayWindow focuses the price check window.
func focusOverlayWindow(w application.Window) {
	if w != nil {
		w.Focus()
	}
}
