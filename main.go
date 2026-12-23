package main

import (
	"embed"
	"flag"
	"os"
	"runtime"

	"poe2filter/internal/app"
	"poe2filter/internal/pob"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "2.33.0"

//go:embed all:frontend/dist
var frontend embed.FS

func main() {
	if runtime.GOOS == "linux" {
		// The overlay drives X11 directly (window placement, synthesized keys,
		// cursor and clipboard): run under XWayland and let Wails pick its X11
		// global-shortcut backend. WAYLAND_DISPLAY stays set for grim.
		_ = os.Setenv("GDK_BACKEND", "x11")
		_ = os.Setenv("XDG_SESSION_TYPE", "x11")
	}
	dataDir := flag.String("data", app.DefaultDataDir(), "settings and data folder")
	outPath := flag.String("out", "", "write the filter here instead of the game folder (testing)")
	headless := flag.Bool("headless", false, "update once without a window and exit")
	show := flag.Bool("show", false, "show the panel on start")
	showCraft := flag.Bool("craft", false, "show theoretical craft on start")
	debugPort := flag.Int("debug-port", 0, "WebView2 remote debugging port (development)")
	applyUpdate := flag.String("apply-update", "", "replace this executable after it exits (internal)")
	waitPID := flag.Int("wait-pid", 0, "wait for this process before applying an update (internal)")
	cleanupUpdate := flag.String("cleanup-update", "", "remove staged updater after a successful start (internal)")
	gameData := flag.String("gamedata", "", "read craft data and the campaign guide from this folder instead of downloading them (testing)")
	pobEngine := flag.String("pob-engine", "", "run Path of Building from this folder for the build comparison (internal)")
	flag.Parse()
	if *pobEngine != "" {
		os.Exit(pob.RunEngine(*pobEngine))
	}
	app.Run(app.Options{
		Version: version, Frontend: frontend,
		DataDir: *dataDir, OutPath: *outPath,
		Headless: *headless, Show: *show, ShowCraft: *showCraft,
		DebugPort: *debugPort, ApplyUpdate: *applyUpdate,
		WaitPID: *waitPID, CleanupUpdate: *cleanupUpdate, GameDataDir: *gameData,
	})
}
