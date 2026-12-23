//go:build linux

package app

import (
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"poe2filter/internal/overlay"
)

// overlayKeepsOpenOnFocusChange keeps the price check on screen until the
// player closes it (Escape, its close button or a new price check). Under
// Hyprland clicking a modifier or switching to another window must not
// dismiss it.
const overlayKeepsOpenOnFocusChange = true

// overlayTakesFocusOnOpen makes the price check come to the front with the
// focus and the pointer on it, so Escape closes it.
const overlayTakesFocusOnOpen = true

// linuxWindow is one of the app's windows with the X11 WM_CLASS and title it
// is registered under: Hyprland rules tell the many windows of this one
// process apart by their class.
type linuxWindow struct {
	window       application.Window
	class        string
	title        string
	clickThrough bool
}

// linuxWindows lists every window in the order they are created.
func linuxWindows(svc *AppService) []linuxWindow {
	list := []linuxWindow{
		{svc.panel, "mrw-panel", "MrW Overlay", false},
		{svc.overlayWindow, "mrw-overlay", "MrW Overlay · Price Check", false},
		{svc.marketWindow, "mrw-market", "MrW Overlay · Market", false},
		{svc.craftWindow, "mrw-craft", "MrW Overlay · Craft", false},
		{svc.expeditionWindow, "mrw-expedition", "MrW Overlay · Expedition", true},
		{svc.earningsWindow, "mrw-earnings", "MrW Overlay · Earnings", true},
		{svc.expeditionStripWindow, "mrw-expstrip", "MrW Overlay · Expedition Reward", true},
		{svc.invScanWindow, "mrw-invscan", "MrW Overlay · Inventory", true},
		{svc.lootBoxWindow, "mrw-lootbox", "MrW Overlay · Map loot", true},
		{svc.campaignBoxWindow, "mrw-campaignbox", "MrW Overlay · Campaign", true},
		{svc.speedrunBoxWindow, "mrw-speedrunbox", "MrW Overlay · Speedrun", true},
		{svc.buildWindow, "mrw-build", "MrW Overlay · Build", false},
		{svc.trackerWindow, "mrw-tracker", "MrW Overlay · Tracker", false},
		{svc.settingsWindow, "mrw-settings", "MrW Overlay · Settings", false},
	}
	for _, box := range boxNames {
		if g := svc.grips[box]; g != nil {
			list = append(list, linuxWindow{g, "mrw-grip", "MrW Overlay · Grip", false})
		}
	}
	return list
}

// startLinuxWindows is called once the application is running.
func startLinuxWindows(svc *AppService) {
	registerLinuxWindows(svc)
}

// registerLinuxWindows waits for Wails to create each window, then records
// its X11 id and gives it its own WM_CLASS before it is first mapped. It
// runs for the life of the app, retrying a window a few times in case it is
// not created yet.
func registerLinuxWindows(svc *AppService) {
	pending := linuxWindows(svc)
	attempts := 0
	for len(pending) > 0 && attempts < 400 {
		attempts++
		time.Sleep(15 * time.Millisecond)
		application.InvokeSync(func() {
			keep := pending[:0]
			for _, item := range pending {
				if item.window == nil {
					continue
				}
				widget := uintptr(item.window.NativeWindow())
				if widget == 0 {
					keep = append(keep, item)
					continue
				}
				if overlay.RegisterWindow(widget, item.class, item.title, item.clickThrough) == 0 {
					keep = append(keep, item)
					continue
				}
				// When the page's runtime becomes ready Wails re-applies
				// DisableResize, pinning the window's min and max size to
				// its current size. Put it back to resizable afterwards.
				item.window.RegisterHook(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
					time.AfterFunc(120*time.Millisecond, func() {
						application.InvokeSync(func() { overlay.EnableWindowResize(widget) })
					})
				})
			}
			pending = keep
		})
	}
	if len(pending) > 0 {
		for _, item := range pending {
			log.Printf("register window %s: could not get its X11 id", item.class)
		}
	}
}

// windowFocused tells whether the app's window w currently has keyboard focus.
// Under XWayland GTK's toplevel-focus flag can lag behind Hyprland, so the
// compositor's active window is compared with w's X11 id instead.
func windowFocused(w application.Window) bool {
	if w == nil {
		return false
	}
	return overlay.ForegroundWindow() == winHandle(w)
}

// focusOverlayWindow brings the price check window to the front and puts the
// pointer onto it, so Hyprland's focus-follows-mouse and the keyboard focus
// both land on the overlay.
// waitShortcutReleased waits until the global shortcut's keys are up so its
// X11 grab no longer swallows the synthesized copy keys.
func waitShortcutReleased(hotkey string) {
	overlay.WaitShortcutReleased(hotkey)
}

func focusOverlayWindow(w application.Window) {
	if w == nil {
		return
	}
	hwnd := winHandle(w)
	for i := 0; i < 10; i++ {
		if r, ok := overlay.WindowRect(hwnd); ok && !r.Empty() && overlay.WindowVisible(hwnd) {
			overlay.MoveCursor((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
			if overlay.FocusWindow(hwnd) {
				return
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.Focus()
}
