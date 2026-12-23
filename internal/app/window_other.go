//go:build !linux

package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"poe2filter/internal/overlay"
)

// overlayKeepsOpenOnFocusChange keeps the Windows behaviour: the price check
// hides when it loses focus.
const overlayKeepsOpenOnFocusChange = false

// overlayTakesFocusOnOpen keeps the Windows behaviour: the game keeps the
// keyboard while the price check is open over it.
const overlayTakesFocusOnOpen = false

// overlayOnLeave keeps the Windows behaviour: the price check hides when the
// player leaves the game.
func overlayOnLeave() onLeave { return hides }

// pageLoadedEvent is the window event fired when a page has finished loading.
func pageLoadedEvent() events.WindowEventType { return events.Windows.WebViewNavigationCompleted }

// onWindowFresh is a no-op away from Linux.
func onWindowFresh(application.Window) {}

// registerLinuxWindow is a no-op away from Linux.
func registerLinuxWindow(application.Window) {}

// windowFocused tells whether the app's window w currently has keyboard focus.
func windowFocused(w *page) bool {
	return w != nil && w.IsFocused()
}

// waitShortcutReleased is a no-op away from Linux.
func waitShortcutReleased(string) {}

// focusOverlayWindow focuses the price check window.
func focusOverlayWindow(w *page) {
	if w != nil {
		w.Focus()
	}
}

// setupLinuxGrips is a no-op away from Linux; grips are native there.
func (s *AppService) setupLinuxGrips(map[string]*overlay.Grip) {}
