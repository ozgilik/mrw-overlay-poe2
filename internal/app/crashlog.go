package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

// Keep the original standard-output/error files reachable for the life of
// the process. Overwriting os.Stdout and os.Stderr in keepCrashLog drops the
// last references to the original *os.File values, and Go's finalizer then
// closes file descriptors 1 and 2. A later socket can take fd 2, and any C
// library writing to stderr (or assuming fd 2 is stderr) corrupts it: an X11
// connection that landed on fd 2 used to hang at its first round trip.
var keepStandardFiles = []*os.File{os.Stdout, os.Stderr}

// keepCrashLog sends everything that would otherwise vanish into
// <data>\crash.log. The app has no console, so without this:
//
//   - Go's crash report (an unrecovered panic, a fatal error such as a
//     concurrent map write, an access violation in Windows code) is lost,
//     and Windows does not record Go crashes either;
//   - Wails and its WebView2 bridge print an error and then call os.Exit(1)
//     in several places, which is not a crash and leaves nothing behind.
//
// Standard output, standard error and the log package all go to the file.
func keepCrashLog(dataDir, version string) {
	path := filepath.Join(dataDir, "crash.log")
	flag := os.O_APPEND | os.O_CREATE | os.O_WRONLY
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		flag = os.O_TRUNC | os.O_CREATE | os.O_WRONLY
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "\r\n=== start %s, version %s, pid %d\r\n", time.Now().Format("2006-01-02 15:04:05"), version, os.Getpid())
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	os.Stdout = f
	os.Stderr = f
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
}

// logQuitRequest is Wails' ShouldQuit: every path that ends the app through
// App.Quit passes here. The stack says who asked.
func logQuitRequest() bool {
	log.Printf("quit requested by:\n%s", debug.Stack())
	return true
}

// closingWindows are the handles of the windows being taken out of memory
// (pages): their closing is no quitting.
var closingWindows sync.Map

// logQuitMessages records the window messages that make Wails quit (sent to
// its hidden main-thread window) or that Windows sends at logoff/shutdown.
func logQuitMessages(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	switch msg {
	case 0x0010, 0x0002, 0x0011, 0x0016: // WM_CLOSE, WM_DESTROY, WM_QUERYENDSESSION, WM_ENDSESSION
		if _, ours := closingWindows.Load(hwnd); ours {
			if msg == 0x0002 {
				closingWindows.Delete(hwnd)
			}
			return 0, false
		}
		log.Printf("window message 0x%04x to hwnd 0x%x (wParam %d)", msg, hwnd, wParam)
	}
	return 0, false
}

// logAppError is Wails' ErrorHandler: it is called before Wails exits on a
// fatal error, and for every WebView2 error.
func logAppError(err error) {
	log.Printf("wails error: %v", err)
}
