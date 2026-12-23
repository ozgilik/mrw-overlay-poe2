//go:build linux

package app

import (
	"image"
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

// overlayOnLeave keeps the price check open when the player leaves the game.
func overlayOnLeave() onLeave { return stays }

// pageLoadedEvent is the window event fired when a page has finished loading.
func pageLoadedEvent() events.WindowEventType { return events.Linux.WindowLoadFinished }

// linuxWindowMeta maps a page name to the X11 WM_CLASS and title it is
// registered under: Hyprland rules tell the many windows of this one process
// apart by their class.
func linuxWindowMeta(name string) (class, title string, clickThrough, ok bool) {
	switch name {
	case "panel":
		return "mrw-panel", "MrW Overlay", false, true
	case "overlay":
		return "mrw-overlay", "MrW Overlay · Price Check", false, true
	case "market":
		return "mrw-market", "MrW Overlay · Market", false, true
	case "craft":
		return "mrw-craft", "MrW Overlay · Craft", false, true
	case "expedition":
		return "mrw-expedition", "MrW Overlay · Expedition", true, true
	case "earnings":
		return "mrw-earnings", "MrW Overlay · Earnings", true, true
	case "expstrip":
		return "mrw-expstrip", "MrW Overlay · Expedition Reward", true, true
	case "invscan":
		return "mrw-invscan", "MrW Overlay · Inventory", true, true
	case "lootbox":
		return "mrw-lootbox", "MrW Overlay · Map loot", true, true
	case "campaignbox":
		return "mrw-campaignbox", "MrW Overlay · Campaign", true, true
	case "speedrunbox":
		return "mrw-speedrunbox", "MrW Overlay · Speedrun", true, true
	case "build":
		return "mrw-build", "MrW Overlay · Build", false, true
	case "tracker":
		return "mrw-tracker", "MrW Overlay · Tracker", false, true
	case "settings":
		return "mrw-settings", "MrW Overlay · Settings", false, true
	}
	if len(name) > 5 && name[:5] == "grip-" {
		return "mrw-grip", "MrW Overlay · Grip", false, true
	}
	return "", "", false, false
}

// onWindowFresh runs when a Wails window is created for a page, before it is
// made. Here it adds the hook that puts the window back to resizable after
// Wails applies DisableResize when the page's runtime becomes ready.
func onWindowFresh(w application.Window) {
	if w == nil {
		return
	}
	w.RegisterHook(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		for i := 0; i < 4; i++ {
			time.AfterFunc(120*time.Millisecond+time.Duration(i)*120*time.Millisecond, func() {
				application.InvokeSync(func() {
					if widget := uintptr(w.NativeWindow()); widget != 0 {
						overlay.EnableWindowResize(widget)
					}
				})
			})
		}
	})
}

// registerLinuxWindow runs right after a page's Wails window was made, before
// it is first mapped. It records its X11 id and gives it its own WM_CLASS and
// click-through shape so the Hyprland rules apply.
func registerLinuxWindow(w application.Window) {
	if w == nil {
		return
	}
	class, title, clickThrough, ok := linuxWindowMeta(w.Name())
	if !ok {
		return
	}
	application.InvokeSync(func() {
		widget := uintptr(w.NativeWindow())
		if widget == 0 {
			log.Printf("register window %s: could not get its X11 id", class)
			return
		}
		if overlay.RegisterWindow(widget, class, title, clickThrough) == 0 {
			log.Printf("register window %s: could not get its X11 id", class)
		}
	})
}

// windowFocused tells whether the app's window w currently has keyboard focus.
// Under XWayland GTK's toplevel-focus flag can lag behind Hyprland, so the
// compositor's active window is compared with w's X11 id instead.
func windowFocused(w *page) bool {
	if w == nil {
		return false
	}
	return overlay.ForegroundWindow() == winHandle(w)
}

// waitShortcutReleased waits until the global shortcut's keys are up so its
// X11 grab no longer swallows the synthesized copy keys.
func waitShortcutReleased(hotkey string) {
	overlay.WaitShortcutReleased(hotkey)
}

// focusOverlayWindow brings the price check window to the front and puts the
// pointer onto it, so Hyprland's focus-follows-mouse and the keyboard focus
// both land on the overlay.
func focusOverlayWindow(w *page) {
	if w == nil {
		return
	}
	hwnd := winHandle(w)
	for i := 0; i < 10; i++ {
		if r, ok := overlay.WindowRect(hwnd); ok && !r.Empty() && overlay.WindowVisible(hwnd) {
			overlay.MoveCursor((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
			overlay.FocusWindow(hwnd)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.Focus()
}

// setupLinuxGrips makes a small lazy page for each box grip and binds the
// native Grip object the app uses to it. The page's frontend grip starts the
// drag with DragBox; here the window only has to stay placed over the game.
func (s *AppService) setupLinuxGrips(grips map[string]*overlay.Grip) {
	for _, box := range boxNames {
		box := box
		g := grips[box]
		if g == nil {
			continue
		}
		pg := s.pages.add(application.WebviewWindowOptions{
			Name: "grip-" + box, Title: "MrW Overlay · Grip", Width: overlay.GripWidth, Height: overlay.GripHeight,
			Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
			BackgroundType:   application.BackgroundTypeTransparent,
			BackgroundColour: application.NewRGBA(0, 0, 0, 0),
			Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
			URL:              "/?view=grip&box=" + box,
		}, stays, nil)
		overlay.BindGrip(g,
			func(r image.Rectangle) { s.showLinuxGrip(pg, r) },
			func() {
				s.pages.with(pg, func() {
					if pg.IsVisible() {
						pg.Hide()
					}
				})
			},
			func() uintptr { return winHandle(pg) },
		)
	}
}

func (s *AppService) showLinuxGrip(pg *page, r image.Rectangle) {
	s.pages.with(pg, func() {
		hwnd := winHandle(pg)
		if hwnd == 0 {
			return
		}
		if pg.IsVisible() {
			overlay.MoveTo(hwnd, r)
			return
		}
		overlay.MoveTo(hwnd, r)
		overlay.ShowQuietly(hwnd)
		pg.Show()
		overlay.ShowOver(hwnd, r)
		if overlay.ForegroundWindow() == hwnd {
			overlay.FocusGame()
		}
	})
}
