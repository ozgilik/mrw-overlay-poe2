package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"poe2filter/internal/appupdate"
	"poe2filter/internal/assets"
	"poe2filter/internal/engine"
	"poe2filter/internal/filter"
	"poe2filter/internal/gamedata"
	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/platform"
	"poe2filter/internal/storeupdate"
	"poe2filter/internal/trade"
	"poe2filter/internal/useragent"
)

func init() {
	application.RegisterEvent[engine.State]("state")
	application.RegisterEvent[appupdate.State]("app-update")
	application.RegisterEvent[overlay.Snapshot]("overlay-item")
	application.RegisterEvent[trade.EvaluateRequest]("overlay-query")
	application.RegisterEvent[CraftImport]("craft-import")
}

func DefaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "PoE2Filtre")
	}
	return "."
}

// Options contains the executable's startup parameters. Assets and version
// are supplied by main so embedding and release linker flags stay at the root.
type Options struct {
	Version       string
	Frontend      fs.FS
	DataDir       string
	OutPath       string
	Headless      bool
	Show          bool
	ShowCraft     bool
	DebugPort     int
	ApplyUpdate   string
	WaitPID       int
	CleanupUpdate string
	// GameDataDir, for testing, is a folder laid out like a game-data pack
	// (craft/data/…, campaign/guide.json) used instead of the download.
	GameDataDir string
}

// Run starts the desktop application, or runs the requested headless/update mode.
func Run(opt Options) {
	if opt.ApplyUpdate != "" {
		if err := appupdate.Apply(opt.ApplyUpdate, opt.DataDir, opt.OutPath, opt.WaitPID); err != nil {
			fmt.Fprintln(os.Stderr, "update failed:", err)
			os.Exit(1)
		}
		return
	}
	if opt.CleanupUpdate != "" {
		if exe, err := os.Executable(); err == nil {
			go appupdate.CleanupAfterStart(opt.CleanupUpdate, exe)
		}
	}
	if !opt.Headless {
		keepCrashLog(opt.DataDir, opt.Version)
	}

	// The interface language must be known before any text is built: the tray
	// menu and the window title are created once, at start.
	i18n.Set(i18n.Resolve(filter.LoadConfig(filepath.Join(opt.DataDir, "config.json")).Language))

	if opt.Headless {
		eng := engine.New(engine.Options{Dir: opt.DataDir, OutPath: opt.OutPath})
		if err := eng.RunOnce(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "HATA:", err)
			os.Exit(1)
		}
		return
	}

	useragent.Set("MrW-Overlay", opt.Version)
	svc := newAppService(Meta{
		Version:  opt.Version,
		DataDir:  opt.DataDir,
		GameDir:  filter.GetPoE2GameDir(),
		TestMode: opt.OutPath != "",
	})
	svc.frontendFS = opt.Frontend
	svc.overlayCatalog.FetchAgainFor(opt.Version)
	svc.gamedata = gamedata.New(filepath.Join(opt.DataDir, "gamedata"), opt.Version, builtInCraftTime(opt.Frontend))
	svc.gamedata.OnChange = useGameDataTables
	if opt.GameDataDir != "" {
		if err := svc.gamedata.UseDir(opt.GameDataDir); err != nil {
			log.Printf("gamedata: %s: %v", opt.GameDataDir, err)
		}
	} else {
		svc.gamedata.Open()
	}
	// Lists older than the pack asks for are fetched by their first load.
	svc.overlayCatalog.Renew(context.Background(), svc.gamedata.TradeLists())
	notifier := notifications.New()
	svc.updater = appupdate.New(appupdate.Options{
		CurrentVersion: opt.Version,
		DataDir:        opt.DataDir,
		Disabled:       opt.OutPath != "" || platform.StoreBuild,
		OnChange:       svc.appUpdateChanged,
	})
	aumid := platform.PackageAUMID()
	toasts := newToastQueue(func(opt notifications.NotificationOptions) {
		var err error
		if aumid != "" {
			err = platform.PushPackagedToast(aumid, opt.Title, opt.Body)
		} else {
			err = notifier.SendNotification(opt)
		}
		if err != nil {
			log.Printf("toast %s: %v", opt.ID, err)
		}
	})
	svc.notify = func(id, title, body string) {
		toasts.Push(notifications.NotificationOptions{ID: id, Title: title, Body: body})
	}
	svc.notifyAppUpdate = func(version string) {
		toasts.Push(notifications.NotificationOptions{
			ID: "application-update", Title: i18n.T("notify.appUpdateTitle"), Body: i18n.T("notify.appUpdateBody", version),
		})
	}

	if platform.StoreBuild && opt.OutPath == "" && platform.PackageAUMID() != "" {
		svc.storeUpdate = storeupdate.New(storeupdate.Options{
			CurrentVersion: opt.Version,
			DataDir:        opt.DataDir,
			Source:         storeupdate.Store{OnUI: application.InvokeSync},
			OnChange:       svc.appUpdateChanged,
		})
		svc.notifyStoreUpdate = func() {
			toasts.Push(notifications.NotificationOptions{
				ID: "application-update", Title: i18n.T("notify.appUpdateTitle"), Body: i18n.T("notify.storeUpdateBody"),
			})
		}
	}

	var browserArgs []string
	if opt.DebugPort > 0 {
		browserArgs = append(browserArgs, fmt.Sprintf("--remote-debugging-port=%d", opt.DebugPort))
	}

	var tray *application.SystemTray
	app := application.New(application.Options{
		Windows: application.WindowsOptions{
			AdditionalBrowserArgs: browserArgs,
			// With every window closed the app stays in the tray.
			DisableQuitOnLastWindowClosed: true,
			WndProcInterceptor:            logQuitMessages,
		},
		Name:         "MrW Overlay for POE 2",
		Description:  i18n.T("app.description"),
		ErrorHandler: logAppError,
		ShouldQuit:   logQuitRequest,
		OnShutdown:   func() { log.Printf("shutdown: services stopping") },
		Services: []application.Service{
			application.NewService(svc),
			application.NewService(notifier),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(opt.Frontend), Middleware: func(next http.Handler) http.Handler {
			return sameOriginRuntime(svc.gamedata.Middleware(next))
		}},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.kadir.poe2filter",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if tray != nil {
					svc.showPanel()
				}
			},
		},
	})

	// Every window below is made when it is first wanted, and may be taken
	// out of memory again when it has been closed for a while (pages).
	var brush uintptr // of the window made last (pages makes one at a time)
	svc.pages.make = func(w application.Window) {
		app.Window.Add(w)
		w.Run()
		registerLinuxWindow(w)
		// A window is made again and again as the app runs, so nothing of
		// it may stay behind (Theme in pages.add).
		hwnd := uintptr(w.NativeWindow())
		overlay.FreeWindowBrush(hwnd, brush)
		brush = overlay.WindowBrush(hwnd)
		overlay.FollowSystemTheme(hwnd)
	}
	svc.pages.unmake = func(w application.Window) {
		closingWindows.Store(uintptr(w.NativeWindow()), true)
		w.Close()
	}
	svc.pages.ask = func(name string) { app.Event.Emit("page-leave", name) }
	svc.pages.background = svc.uiThemeBackground
	svc.pages.light = func() bool { return svc.GetOverlaySettings().LightVersion }
	svc.pages.onScreen = func(r application.Rect) bool {
		for _, screen := range app.Screen.GetAll() {
			a := screen.WorkArea
			if min(r.X+r.Width, a.X+a.Width)-max(r.X, a.X) >= 100 && r.Y >= a.Y-10 && r.Y < a.Y+a.Height-40 {
				return true // enough of its title bar to take hold of
			}
		}
		return false
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		svc.pages.start()
		go svc.pages.keepClean()
	})

	panel := svc.pages.add(application.WebviewWindowOptions{
		Name:             "panel",
		Title:            "MrW Overlay",
		Width:            panelWidth,
		Height:           panelHeight,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		DisableResize:    true,
		HideOnEscape:     true,
		HideOnFocusLost:  !opt.Show,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
		URL:              "/?view=panel",
	}, stays, nil, func(w application.Window) {
		w.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { svc.panelLeft.Store(time.Now().UnixMilli()) })
	})

	overlayWindow := svc.pages.add(application.WebviewWindowOptions{
		Name:             "overlay",
		Title:            "MrW Overlay",
		Width:            520,
		Height:           760,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		DisableResize:    true,
		HideOnEscape:     true,
		HideOnFocusLost:  !opt.Show && !overlayKeepsOpenOnFocusChange, // -show and Linux keep it up
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
		URL:              "/?view=overlay",
	}, overlayOnLeave(), nil)

	marketWindow := svc.pages.add(application.WebviewWindowOptions{
		Name:             "market",
		Title:            "MrW Overlay · Market",
		Width:            680,
		Height:           840,
		MinWidth:         560,
		MinHeight:        650,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		HideOnEscape:     true,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
		URL:              "/?view=market",
	}, hides, nil)
	marketWindow.sized = false // it gets its place at every opening

	craftWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "craft", Title: "MrW Overlay · Craft", Width: 1120, Height: 820,
		MinWidth: 760, MinHeight: 560, Frameless: true, AlwaysOnTop: true,
		Hidden: !opt.ShowCraft, HideOnEscape: true,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true}, URL: "/?view=craft",
	}, hides, nil)

	// Expedition's price labels: a transparent window laid over the game that
	// lets clicks through and never takes focus (WS_EX_NOACTIVATE on top of
	// what Wails sets for a click-through window), so the game keeps the keys.
	const expeditionExStyle = 0x08000000 | 0x00080000 | 0x00010000 | 0x80 | 0x20 | 0x8 // NOACTIVATE, LAYERED, CONTROLPARENT, TOOLWINDOW, TRANSPARENT, TOPMOST
	expeditionWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "expedition", Title: "MrW Overlay · Expedition", Width: 800, Height: 600,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=expedition",
	}, hides, nil)

	// The earnings overlay: like the Expedition labels, a see-through window
	// over the game that lets clicks through and never takes focus.
	earningsWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "earnings", Title: "MrW Overlay · Earnings", Width: earningsWidth, Height: earningsHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=earnings",
	}, stays, nil)
	earningsWindow.box = func() bool { _, on, _ := svc.tradeHistoryOn(); return on }

	// The Expedition reward chosen in the current map, in a box of its own.
	expeditionStripWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "expstrip", Title: "MrW Overlay · Expedition", Width: expeditionStripNameWidth, Height: expeditionStripMaxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=expstrip",
	}, stays, nil)
	expeditionStripWindow.box = svc.expeditionStripOn

	// The inventory's currency worth: like the Expedition labels, a
	// see-through window over the game that lets clicks through.
	invScanWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "invscan", Title: "MrW Overlay · Inventory", Width: 800, Height: 600,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=invscan",
	}, hides, nil)

	// The inventory scan's state (the next map's base, the last map's
	// gain), in a box of its own.
	lootBoxWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "lootbox", Title: "MrW Overlay · Map loot", Width: lootBoxWidth, Height: lootBoxMaxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=lootbox",
	}, stays, nil)
	lootBoxWindow.box = svc.lootBoxOn

	// What to watch for in the campaign area the player is in.
	campaignBoxWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "campaignbox", Title: "MrW Overlay · Campaign", Width: campaignBoxWidth, Height: campaignBoxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=campaignbox",
	}, stays, nil)
	campaignBoxWindow.box = svc.campaignBoxOn

	// The campaign's run clock and splits.
	speedrunBoxWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "speedrunbox", Title: "MrW Overlay · Speedrun", Width: speedrunBoxWidth, Height: speedrunBoxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=speedrunbox",
	}, stays, nil)
	speedrunBoxWindow.box = svc.speedrunBoxOn

	// Each box's grip: a small window by its top-right corner that, unlike
	// the box, takes the mouse (still never the focus), to drag it.
	grips := map[string]*overlay.Grip{}
	for _, box := range boxNames {
		grips[box] = overlay.NewGrip(func() { svc.DragBox(box) })
	}
	svc.setupLinuxGrips(grips)

	// The build comparison (Alt+B): the player's Path of Building build and
	// what a pasted item would change in it.
	buildWindow := svc.pages.add(application.WebviewWindowOptions{
		Name: "build", Title: "MrW Overlay · Build", Width: buildWidth, Height: 820,
		MinWidth: 520, MinHeight: 480, Frameless: true, AlwaysOnTop: true,
		Hidden: true, HideOnEscape: true,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true}, URL: "/?view=build",
	}, hides, nil)

	// The tracker: an ordinary window meant to stay open beside the game
	// (another monitor), its tabs filled by the logs and the trade site.
	trackerWindow := svc.pages.add(application.WebviewWindowOptions{
		Name:             "tracker",
		Title:            "MrW Overlay · Tracker",
		Width:            1080,
		Height:           760,
		MinWidth:         720,
		MinHeight:        480,
		Frameless:        true,
		Hidden:           true,
		BackgroundColour: svc.uiThemeBackground(),
		URL:              "/?view=tracker",
	}, stays, nil)

	// Settings live in a window of their own: an ordinary one that stays open
	// beside the game, so a colour can be changed and tried with Reload
	// without the panel vanishing on every click in between.
	settingsWindow := svc.pages.add(application.WebviewWindowOptions{
		Name:             "settings",
		Title:            "MrW Overlay",
		Width:            980,
		Height:           700,
		MinWidth:         760,
		MinHeight:        520,
		Frameless:        true,
		Hidden:           true,
		BackgroundColour: svc.uiThemeBackground(),
		URL:              "/?view=settings",
	}, stays, func() { _ = svc.SetHotkeyCapture(false) })

	trayMenu := func() *application.Menu {
		m := app.NewMenu()
		m.Add(i18n.T("tray.open")).OnClick(func(*application.Context) { svc.showPanel() })
		m.Add(i18n.T("tray.settings")).OnClick(func(*application.Context) { svc.ShowSettings("") })
		m.Add(i18n.T("tray.tracker")).OnClick(func(*application.Context) { svc.ShowTracker() })
		m.Add(i18n.T("tray.update")).OnClick(func(*application.Context) { _ = svc.UpdateNow() })
		if !platform.StoreBuild || svc.storeUpdate != nil {
			m.Add(i18n.T("tray.appUpdate")).OnClick(func(*application.Context) {
				svc.showPanel()
				go func() { _, _ = svc.CheckForAppUpdate() }()
			})
		}
		m.AddSeparator()
		m.Add(i18n.T("tray.openFolder")).OnClick(func(*application.Context) { _ = svc.OpenGameFolder() })
		m.AddSeparator()
		m.Add(i18n.T("tray.quit")).OnClick(func(*application.Context) { app.Quit() })
		return m
	}

	tray = app.SystemTray.New()
	tray.SetIcon(assets.Tray)
	tray.SetTooltip("MrW Overlay for POE 2")
	tray.SetMenu(trayMenu())
	svc.relabel = func() { tray.SetMenu(trayMenu()) }
	tray.OnClick(svc.togglePanel)

	svc.app, svc.tray, svc.panel = app, tray, panel
	svc.overlayWindow, svc.marketWindow, svc.settingsWindow = overlayWindow, marketWindow, settingsWindow
	svc.craftWindow = craftWindow
	svc.expeditionWindow = expeditionWindow
	svc.trackerWindow, svc.earningsWindow = trackerWindow, earningsWindow
	svc.expeditionStripWindow = expeditionStripWindow
	svc.invScanWindow, svc.lootBoxWindow = invScanWindow, lootBoxWindow
	svc.campaignBoxWindow = campaignBoxWindow
	svc.speedrunBoxWindow = speedrunBoxWindow
	svc.buildWindow = buildWindow
	svc.grips = grips
	svc.pages.keepInGame(overlayWindow, marketWindow, craftWindow, expeditionWindow)
	if opt.Show {
		svc.pages.with(panel, func() { panel.Show() })
	}
	if opt.ShowCraft {
		svc.pages.with(craftWindow, func() {})
	}
	// The shortcuts exist only while the overlay is switched on, and each
	// only while it has a key.
	shortcuts := func(s overlay.Settings) [][2]any {
		if !s.Enabled {
			return nil
		}
		var list [][2]any
		if s.Hotkey != "" {
			list = append(list, [2]any{s.Hotkey, svc.captureOverlay})
		}
		if s.MarketHotkey != "" {
			list = append(list, [2]any{s.MarketHotkey, svc.toggleMarketFromHotkey})
		}
		if s.CraftHotkey != "" {
			list = append(list, [2]any{s.CraftHotkey, svc.toggleCraftFromHotkey})
		}
		if s.HideHotkey != "" {
			list = append(list, [2]any{s.HideHotkey, svc.captureHide})
		}
		if s.ExpeditionHotkey != "" {
			list = append(list, [2]any{s.ExpeditionHotkey, svc.captureExpedition})
		}
		if s.TrackerHotkey != "" {
			list = append(list, [2]any{s.TrackerHotkey, svc.toggleTracker})
		}
		if s.ExpeditionUndoHotkey != "" {
			list = append(list, [2]any{s.ExpeditionUndoHotkey, func() {
				// With the list of a Ritual's favours up, the key clears it.
				if !svc.clearRitual() {
					svc.UndoExpeditionChoice()
				}
			}})
		}
		if s.ExpeditionResetHotkey != "" {
			list = append(list, [2]any{s.ExpeditionResetHotkey, func() { svc.ResetExpeditionMap() }})
		}
		if s.SpeedrunBox && s.SpeedrunHotkey != "" {
			list = append(list, [2]any{s.SpeedrunHotkey, func() { go svc.ToggleSpeedrunExpanded() }})
		}
		if s.InventoryScan != overlay.ScanOff && s.InventoryScanHotkey != "" {
			list = append(list, [2]any{s.InventoryScanHotkey, func() { go svc.captureInventory() }})
		}
		if s.StashScan && s.StashScanHotkey != "" {
			list = append(list, [2]any{s.StashScanHotkey, func() { go svc.captureStash() }})
		}
		if s.BuildHotkey != "" {
			list = append(list, [2]any{s.BuildHotkey, svc.toggleBuildFromHotkey})
		}
		return list
	}
	register := func(list [][2]any) error {
		var done []string
		for _, sc := range list {
			key := sc[0].(string)
			if err := app.GlobalShortcut.Register(key, sc[1].(func())); err != nil {
				for _, k := range done {
					_ = app.GlobalShortcut.Unregister(k)
				}
				return fmt.Errorf("%s: %w", key, err)
			}
			done = append(done, key)
		}
		return nil
	}
	svc.rebindOverlay = func(old, next overlay.Settings) error {
		if err := next.DistinctHotkeys(); next.Enabled && err != nil {
			return err
		}
		for _, sc := range shortcuts(old) {
			if key := sc[0].(string); app.GlobalShortcut.IsRegistered(key) {
				_ = app.GlobalShortcut.Unregister(key)
			}
		}
		svc.overlayHotkey = ""
		if err := register(shortcuts(next)); err != nil {
			if register(shortcuts(old)) == nil && old.Enabled {
				svc.overlayHotkey = old.Hotkey
			}
			return err
		}
		if next.Enabled {
			svc.overlayHotkey = next.Hotkey
		}
		return nil
	}
	if initial := svc.GetOverlaySettings(); initial.Enabled {
		if err := svc.rebindOverlay(overlay.Settings{}, initial); err != nil {
			// A taken market shortcut must not cost the price check.
			log.Printf("overlay shortcuts: %v", err)
			if initial.Hotkey != "" && app.GlobalShortcut.Register(initial.Hotkey, svc.captureOverlay) == nil {
				svc.overlayHotkey = initial.Hotkey
			}
		}
	}
	if opt.GameDataDir == "" {
		go svc.gamedata.Run(context.Background())
	}
	go svc.keepTradeLists(context.Background())
	svc.eng = engine.New(engine.Options{
		Dir:      opt.DataDir,
		OutPath:  opt.OutPath,
		OnChange: svc.changed,
		OnConfig: svc.configChanged,
		Written:  svc.filterWritten,
		Notify: func(title, body string) {
			toasts.Push(notifications.NotificationOptions{
				ID: "filter-updated", Title: title, Body: body,
			})
		},
	})

	err := app.Run()
	log.Printf("app.Run returned: %v", err)
	if err != nil {
		log.Fatal(err)
	}
}

// builtInCraftTime is when the craft tables and rules built into the app
// were made; a game-data pack's craft part is used only when newer.
func builtInCraftTime(frontend fs.FS) time.Time {
	if frontend == nil {
		return time.Time{}
	}
	for _, dir := range []string{"frontend/dist/craft/data", "craft/data"} {
		t, err := gamedata.CraftTime(func(name string) ([]byte, error) { return fs.ReadFile(frontend, dir+"/"+name) })
		if err == nil {
			return t
		}
	}
	return time.Time{}
}
