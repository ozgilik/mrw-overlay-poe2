package app

import (
	"log"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"poe2filter/internal/overlay"
)

// The app's windows are web pages, and every loaded page is a process of its
// own that keeps tens of megabytes. None is loaded when the app starts: a
// window is made the first time it is wanted, and hidden when it is closed.
// With the light version switched on it is taken out of memory once it has
// been closed for a while (pageRest). Until it is made, and again once it is
// gone, it answers like a hidden window: it is not visible, has no native
// handle and hears no events.
//
// A window is made hidden and shown only once its page is up, so it never
// shows blank, and what was asked of it meanwhile is done then (open, with).

const (
	// pageWait is how long a page may take before its window is used anyway,
	// and how long one may take to say what it wants kept (LeavePage).
	pageWait = 5 * time.Second
	// pageRest is how long a window stays in memory once it is closed.
	pageRest = time.Minute
	// boxRest is the same for a box over the game that is switched on: it
	// goes with every switch to another program and comes back with the game.
	boxRest = 10 * time.Minute
	// pagePace is how often the windows are looked at for it.
	pagePace = 5 * time.Second
)

// pageStep is one of the things a new window has to get through before it
// can be shown.
type pageStep uint8

const (
	pageMade    pageStep = 1 << iota // the native window is there and placed
	pageRuntime                      // the page's script runs and hears events
	pageLoaded                       // the page has loaded
	pageDone    = pageMade | pageRuntime | pageLoaded
)

// onLeave is what becomes of a window when the player leaves the game for
// another program. Every window says so when it is added: one that was
// forgotten would stay on top of the browser.
type onLeave uint8

const (
	// stays: an ordinary window, or a box, which its own sync hides.
	stays onLeave = iota
	// hides: a window over the game that is opened by a key and closed.
	hides
)

// page is one of the app's windows, there or not: the framework's window it
// stands for comes and goes, and what is asked of the page is asked of that
// one.
type page struct {
	name  string
	leave onLeave
	// box, set for a box over the game, tells whether it is switched on: it
	// then rests longer than a window that was closed.
	box func() bool
	// sized: the player can move and size it, and finds it again as it was.
	sized bool
	// fresh is a new framework window for it, not made yet.
	fresh func() application.Window
	now   atomic.Pointer[application.Window]

	// The rest belongs to pages.mu.
	asked   bool     // being made, or made
	steps   pageStep // passed so far
	ready   bool     // to be used like any window
	confine bool     // kept inside the game window while it is dragged
	then    func()   // what was last asked of it while it was not ready
	used    time.Time
	uses    int // counts what sets used
	// leaving is since when its page has been asked what to keep, and idle
	// what uses was then: still the same, nobody has wanted it since.
	leaving   time.Time
	idle      int
	kept      string // what the page before left for the next one
	place     application.Rect
	maximised bool
}

// use notes that pg is in use at now; pages.mu is held.
func (pg *page) use(now time.Time) {
	pg.used = now
	pg.uses++
}

func (pg *page) window() application.Window     { return *pg.now.Load() }
func (pg *page) setWindow(w application.Window) { pg.now.Store(&w) }

func (pg *page) Name() string                 { return pg.name }
func (pg *page) NativeWindow() unsafe.Pointer { return pg.window().NativeWindow() }
func (pg *page) IsVisible() bool              { return pg.window().IsVisible() }
func (pg *page) IsFocused() bool              { return pg.window().IsFocused() }
func (pg *page) IsMaximised() bool            { return pg.window().IsMaximised() }
func (pg *page) IsMinimised() bool            { return pg.window().IsMinimised() }
func (pg *page) Show() application.Window     { return pg.window().Show() }
func (pg *page) Hide() application.Window     { return pg.window().Hide() }
func (pg *page) Focus()                       { pg.window().Focus() }
func (pg *page) Maximise() application.Window { return pg.window().Maximise() }
func (pg *page) UnMaximise()                  { pg.window().UnMaximise() }
func (pg *page) UnMinimise()                  { pg.window().UnMinimise() }
func (pg *page) SetBounds(r application.Rect) { pg.window().SetBounds(r) }
func (pg *page) Bounds() application.Rect     { return pg.window().Bounds() }
func (pg *page) SetScreen(s *application.Screen) application.Window {
	return pg.window().SetScreen(s)
}
func (pg *page) SetSize(w, h int) application.Window  { return pg.window().SetSize(w, h) }
func (pg *page) SetZoom(z float64) application.Window { return pg.window().SetZoom(z) }
func (pg *page) SetIgnoreMouseEvents(ignore bool) application.Window {
	return pg.window().SetIgnoreMouseEvents(ignore)
}
func (pg *page) SetBackgroundColour(c application.RGBA) application.Window {
	return pg.window().SetBackgroundColour(c)
}

// tell sends an event to pg's page alone.
func (pg *page) tell(name string, data any) { tell(name, data, pg) }

// tell sends an event to the pages that listen for it. Emitted by the app it
// reaches every window, and each loaded page takes all of it in: the map log,
// sent every few seconds while the tracker is open, swelled pages that never
// look at it to four times their size.
func tell(name string, data any, to ...*page) {
	event := &application.CustomEvent{Name: name, Data: data}
	for _, pg := range to {
		if pg != nil {
			pg.window().DispatchWailsEvent(event)
		}
	}
}

type pages struct {
	mu      sync.Mutex
	all     []*page
	running bool // the app runs, so windows can be made
	// making lets one window be made at a time.
	making sync.Mutex
	// make makes the native window and starts loading its page, unmake
	// closes it for good, ask asks its page what to keep (replaced in tests).
	make   func(application.Window)
	unmake func(application.Window)
	ask    func(name string)
	// light tells whether closed windows leave the memory (LightVersion).
	light func() bool
	// onScreen tells whether a window put there could be reached.
	onScreen func(application.Rect) bool
	// background is the colour an opaque window has before its page draws,
	// as the theme is by the time it is made.
	background func() application.RGBA
}

// add takes a window to be made when it is first wanted. Closing it only
// hides it; closed, when set, is called first. each is called with every
// framework window made for it, to listen to its events.
func (p *pages) add(opt application.WebviewWindowOptions, leave onLeave, closed func(), each ...func(application.Window)) *page {
	// The frame follows the system's theme all the same (FollowSystemTheme).
	opt.Windows.Theme = application.Light
	pg := &page{name: opt.Name, leave: leave, sized: !opt.DisableResize}
	pg.fresh = func() application.Window {
		if opt.BackgroundType == application.BackgroundTypeSolid && p.background != nil {
			opt.BackgroundColour = p.background()
		}
		w := application.NewWindow(opt)
		onWindowFresh(w)
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			if pg.window() != application.Window(w) {
				return // taken out of memory: this closes it for good
			}
			if closed != nil {
				closed()
			}
			w.Hide()
			e.Cancel()
		})
		w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { p.pass(pg, w, pageRuntime) })
		w.OnWindowEvent(pageLoadedEvent(), func(*application.WindowEvent) { p.pass(pg, w, pageLoaded) })
		for _, f := range each {
			f(w)
		}
		return w
	}
	return p.track(pg)
}

func (p *pages) track(pg *page) *page {
	pg.setWindow(pg.fresh())
	p.mu.Lock()
	defer p.mu.Unlock()
	p.all = append(p.all, pg)
	return pg
}

// hiding are the windows on screen that go when the player leaves the game.
func (p *pages) hiding() []*page {
	var out []*page
	for _, pg := range p.up() {
		if pg.leave == hides && pg.IsVisible() {
			out = append(out, pg)
		}
	}
	return out
}

// up are the windows that are made and loaded.
func (p *pages) up() []*page {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []*page
	for _, pg := range p.all {
		if pg.ready {
			out = append(out, pg)
		}
	}
	return out
}

// keepInGame has the windows kept inside the game window while the player
// drags or sizes them.
func (p *pages) keepInGame(windows ...*page) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pg := range windows {
		pg.confine = true
	}
}

// start is called once the app runs: windows wanted before that are made now.
func (p *pages) start() {
	p.mu.Lock()
	p.running = true
	var due []*page
	for _, pg := range p.all {
		if pg.then != nil && !pg.asked {
			pg.asked = true
			due = append(due, pg)
		}
	}
	p.mu.Unlock()
	for _, pg := range due {
		go p.build(pg)
	}
}

// isReady tells whether pg can be used now: its page is up.
func (p *pages) isReady(pg *page) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return pg.ready
}

// open tells whether pg can be used now. If not, it is made, and then is
// called once it can be; asked again before that, only the last then is.
// It never waits, so it may be called with locks held.
func (p *pages) open(pg *page, then func()) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	pg.use(time.Now())
	if pg.ready {
		return true
	}
	pg.then = then
	if p.running && !pg.asked {
		pg.asked = true
		go p.build(pg)
	}
	return false
}

// with does what is asked of pg: at once when it can be used, otherwise as
// soon as it can (open).
func (p *pages) with(pg *page, do func()) {
	if p.open(pg, do) {
		do()
	}
}

func (p *pages) build(pg *page) {
	w := pg.window()
	p.making.Lock()
	p.make(w)
	p.making.Unlock()
	time.AfterFunc(pageWait, func() {
		if pg.window() == w && !p.isReady(pg) {
			log.Printf("window %s: its page is not up after %s", pg.name, pageWait)
			p.pass(pg, w, pageDone)
		}
	})
	p.pass(pg, w, pageMade)
}

// pass notes that w, pg's window, got through steps; with the last of them
// it can be used, and does what was asked of it meanwhile.
func (p *pages) pass(pg *page, w application.Window, steps pageStep) {
	p.mu.Lock()
	if pg.window() != w {
		p.mu.Unlock()
		return
	}
	had := pg.steps
	pg.steps |= steps
	done := had != pageDone && pg.steps == pageDone
	confine, place, maximised := pg.confine, pg.place, pg.maximised
	p.mu.Unlock()
	if !done {
		return
	}
	if confine {
		// The window procedure must be replaced on the UI thread.
		application.InvokeSync(func() { overlay.Confine(uintptr(w.NativeWindow())) })
	}
	if place != (application.Rect{}) && (p.onScreen == nil || p.onScreen(place)) {
		w.SetBounds(place)
	}
	if maximised {
		w.Maximise()
	}
	p.mu.Lock()
	pg.ready = true
	pg.use(time.Now())
	then := pg.then
	pg.then = nil
	p.mu.Unlock()
	if then != nil {
		then()
	}
}

// keepClean takes the windows that are not used out of memory while the
// light version is on, as long as the app runs.
func (p *pages) keepClean() {
	for range time.Tick(pagePace) {
		if p.light() {
			p.sweep(time.Now())
		}
	}
}

// sweep has the pages that have not been used for their rest leave.
func (p *pages) sweep(now time.Time) {
	for _, pg := range p.up() {
		on, rest := pg.IsVisible(), pageRest
		if pg.box != nil && pg.box() {
			rest = boxRest
		}
		p.mu.Lock()
		if on {
			pg.use(now)
		}
		due := !on && pg.ready && pg.leaving.IsZero() && now.Sub(pg.used) >= rest
		if due {
			pg.leaving, pg.idle = now, pg.uses
		}
		p.mu.Unlock()
		if !due {
			continue
		}
		time.AfterFunc(pageWait, func() { p.left(pg, now, "", false) })
		p.ask(pg.name)
	}
}

// answer is what page name wants kept for the one made in its place; busy,
// it has something to finish first and is asked again later.
func (p *pages) answer(name, state string, busy bool) {
	p.mu.Lock()
	var pg *page
	for _, one := range p.all {
		if one.name == name {
			pg = one
		}
	}
	var since time.Time
	if pg != nil {
		since = pg.leaving
	}
	p.mu.Unlock()
	if !since.IsZero() {
		p.left(pg, since, state, busy)
	}
}

// left takes pg, asked at since, out of memory: its window is closed and one
// that is not made yet put in its place. Used again meanwhile, it stays.
func (p *pages) left(pg *page, since time.Time, state string, busy bool) {
	p.mu.Lock()
	if pg.leaving != since {
		p.mu.Unlock()
		return // answered already
	}
	pg.leaving = time.Time{}
	if busy {
		pg.use(time.Now())
	}
	idle := pg.idle
	stay := !pg.ready || pg.uses != idle
	p.mu.Unlock()
	if stay {
		return
	}

	next := pg.fresh()
	var place application.Rect
	maximised := false
	if pg.sized {
		if maximised = pg.IsMaximised(); !maximised {
			place = pg.Bounds()
		}
	}
	p.mu.Lock()
	if !pg.ready || pg.uses != idle {
		p.mu.Unlock()
		return
	}
	old := pg.window()
	pg.setWindow(next)
	pg.asked, pg.steps, pg.ready, pg.then = false, 0, false, nil
	pg.kept, pg.place, pg.maximised = state, place, maximised
	p.mu.Unlock()
	p.unmake(old)
}

// takeKept is what the page before left for page name, handed out once.
func (p *pages) takeKept(name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pg := range p.all {
		if pg.name == name {
			kept := pg.kept
			pg.kept = ""
			return kept
		}
	}
	return ""
}

// LeavePage is a page's answer to "page-leave": its window has been closed
// for a while and is about to be taken out of memory. state is handed to the
// page made in its place (TakePage); a busy page is asked again later.
func (s *AppService) LeavePage(name, state string, busy bool) { s.pages.answer(name, state, busy) }

// TakePage is what the page before this one left for it, "" for nothing.
func (s *AppService) TakePage(name string) string { return s.pages.takeKept(name) }
