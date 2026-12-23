package app

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// stubWindow stands for a framework window whose making and loading the test
// plays.
type stubWindow struct {
	application.Window
	mu        sync.Mutex
	visible   bool
	maximised bool
	bounds    application.Rect
}

func (w *stubWindow) IsVisible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.visible
}

func (w *stubWindow) show(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.visible = on
}

func (w *stubWindow) IsMaximised() bool            { return w.maximised }
func (w *stubWindow) Maximise() application.Window { w.maximised = true; return w }
func (w *stubWindow) Bounds() application.Rect     { return w.bounds }
func (w *stubWindow) SetBounds(r application.Rect) { w.bounds = r }

// stubPages plays the framework: it notes which windows are made and closed
// for good, and which pages are asked to leave.
type stubPages struct {
	pages
	note   sync.Mutex
	made   []application.Window
	closed []application.Window
	asked  []string
}

func newStubPages() *stubPages {
	p := &stubPages{}
	p.make = func(w application.Window) {
		p.note.Lock()
		defer p.note.Unlock()
		p.made = append(p.made, w)
	}
	p.unmake = func(w application.Window) {
		p.note.Lock()
		defer p.note.Unlock()
		p.closed = append(p.closed, w)
	}
	p.ask = func(name string) {
		p.note.Lock()
		defer p.note.Unlock()
		p.asked = append(p.asked, name)
	}
	return p
}

func (p *stubPages) page(name string, leave onLeave) *page {
	return p.track(&page{name: name, leave: leave, fresh: func() application.Window { return &stubWindow{} }})
}

func (p *stubPages) madeFor(w application.Window) int {
	p.note.Lock()
	defer p.note.Unlock()
	return len(slices.DeleteFunc(slices.Clone(p.made), func(m application.Window) bool { return m != w }))
}

// up makes pg and has its page come up.
func (p *stubPages) loaded(t *testing.T, pg *page) *stubWindow {
	t.Helper()
	w := pg.window()
	p.with(pg, func() {})
	eventually(t, pg.name+" not made", func() bool { return p.stepped(pg, pageMade) })
	p.pass(pg, w, pageRuntime|pageLoaded)
	if !p.isReady(pg) {
		t.Fatalf("%s is not ready once its page is up", pg.name)
	}
	return w.(*stubWindow)
}

func (p *stubPages) stepped(pg *page, step pageStep) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return pg.steps&step != 0
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal(what)
}

func TestPageIsMadeWhenFirstWanted(t *testing.T) {
	p := newStubPages()
	pg, other := p.page("market", hides), p.page("craft", hides)
	w := pg.window()
	p.start()

	var did []string
	p.with(pg, func() { did = append(did, "first") })
	p.with(pg, func() { did = append(did, "second") })
	eventually(t, "not made", func() bool { return p.madeFor(w) == 1 })
	if p.isReady(pg) || len(did) != 0 {
		t.Fatalf("used before its page is up: ready %v, did %v", p.isReady(pg), did)
	}

	// In whatever order the page comes up, only the last step makes it ready,
	// and only what was asked last is done.
	eventually(t, "made step missing", func() bool { return p.stepped(pg, pageMade) })
	p.pass(pg, w, pageLoaded)
	if p.isReady(pg) {
		t.Fatal("ready before the page's script runs")
	}
	p.pass(pg, w, pageRuntime)
	if !p.isReady(pg) || len(did) != 1 || did[0] != "second" {
		t.Fatalf("after loading: ready %v, did %v", p.isReady(pg), did)
	}

	// From then on it is used at once, and a page loading again changes nothing.
	p.with(pg, func() { did = append(did, "third") })
	p.pass(pg, w, pageRuntime)
	p.pass(pg, w, pageLoaded)
	if len(did) != 2 || did[1] != "third" || p.madeFor(w) != 1 {
		t.Fatalf("later: did %v, made %d times", did, p.madeFor(w))
	}
	if p.madeFor(other.window()) != 0 {
		t.Fatal("a window nobody asked for was made")
	}
}

// Asked for before the app runs, a window is made once it does.
func TestPageWantedBeforeTheAppRuns(t *testing.T) {
	p := newStubPages()
	pg := p.page("lootbox", stays)
	w := pg.window()
	done := false
	if p.open(pg, func() { done = true }) {
		t.Fatal("ready before it is made")
	}
	time.Sleep(20 * time.Millisecond)
	if p.madeFor(w) != 0 {
		t.Fatal("made before the app runs")
	}
	p.start()
	eventually(t, "not made at start", func() bool { return p.madeFor(w) == 1 })
	eventually(t, "made step missing", func() bool { return p.stepped(pg, pageMade) })
	p.pass(pg, w, pageRuntime|pageLoaded)
	if !done {
		t.Fatal("what was asked before the start is lost")
	}
}

// Leaving the game hides the windows that say so and are on screen; one not
// made yet is not asked.
func TestPagesHiddenOnLeave(t *testing.T) {
	p := newStubPages()
	p.start()
	build, box, unmade := p.page("build", hides), p.page("lootbox", stays), p.page("craft", hides)
	p.loaded(t, build).show(true)
	p.loaded(t, p.page("invscan", hides))
	p.loaded(t, box).show(true)
	unmade.window().(*stubWindow).show(true)
	if got := p.hiding(); len(got) != 1 || got[0] != build {
		t.Fatalf("%d windows hidden on leaving, want the build window only", len(got))
	}
}

// A window closed for its rest is taken out of memory, and made again, with
// what its page left and where the player had it, when it is next wanted.
func TestClosedPageLeavesMemoryAndComesBack(t *testing.T) {
	p := newStubPages()
	p.start()
	pg := p.page("tracker", stays)
	pg.sized = true
	w := p.loaded(t, pg)
	w.bounds = application.Rect{X: 40, Y: 50, Width: 900, Height: 700}

	// On screen it stays, however long; closed, it stays for its rest.
	start := time.Now()
	w.show(true)
	p.sweep(start.Add(time.Hour))
	w.show(false)
	p.sweep(start.Add(time.Hour + pageRest - time.Second))
	if len(p.asked) != 0 || !p.isReady(pg) {
		t.Fatalf("asked to leave too early: %v", p.asked)
	}

	p.sweep(start.Add(time.Hour + pageRest))
	p.sweep(start.Add(time.Hour + pageRest + time.Second))
	if len(p.asked) != 1 || p.asked[0] != "tracker" || len(p.closed) != 0 {
		t.Fatalf("asked %v, closed %d: it must be asked once, before it is closed", p.asked, len(p.closed))
	}
	p.answer("tracker", `{"tab":"loot"}`, false)
	if len(p.closed) != 1 || p.closed[0] != application.Window(w) {
		t.Fatalf("closed %d windows", len(p.closed))
	}
	if p.isReady(pg) || pg.IsVisible() || pg.window() == application.Window(w) {
		t.Fatal("it does not answer like a window that is not there")
	}
	p.answer("tracker", "late", false)
	p.pass(pg, w, pageDone) // the old window's last events
	if p.isReady(pg) || len(p.closed) != 1 {
		t.Fatal("the closed window is taken for the new one")
	}

	next := p.loaded(t, pg)
	if next == w || p.madeFor(next) != 1 {
		t.Fatal("no new window")
	}
	if next.bounds != w.bounds || next.maximised {
		t.Fatalf("the new window is at %v, maximised %v", next.bounds, next.maximised)
	}
	if kept := p.takeKept("tracker"); kept != `{"tab":"loot"}` {
		t.Fatalf("its page is handed %q", kept)
	}
	if kept := p.takeKept("tracker"); kept != "" {
		t.Fatalf("handed out twice: %q", kept)
	}
}

func TestMaximisedPageComesBackMaximised(t *testing.T) {
	p := newStubPages()
	p.start()
	pg := p.page("craft", hides)
	pg.sized = true
	p.loaded(t, pg).maximised = true
	p.sweep(time.Now().Add(pageRest))
	p.answer("craft", "", false)
	if next := p.loaded(t, pg); !next.maximised || next.bounds != (application.Rect{}) {
		t.Fatalf("maximised %v, bounds %v", next.maximised, next.bounds)
	}
}

// Opened again between being asked and leaving, the window stays.
func TestPageOpenedWhileItLeavesStays(t *testing.T) {
	p := newStubPages()
	p.start()
	pg := p.page("market", hides)
	w := p.loaded(t, pg)
	p.sweep(time.Now().Add(pageRest))
	did := false
	p.with(pg, func() { did = true; w.show(true) })
	p.answer("market", "state", false)
	if !did || !p.isReady(pg) || len(p.closed) != 0 || pg.window() != application.Window(w) {
		t.Fatalf("opened %v, ready %v, closed %d", did, p.isReady(pg), len(p.closed))
	}
	// Closed again, it is asked again after another rest.
	w.show(false)
	p.sweep(time.Now().Add(pageRest))
	p.answer("market", "later state", false)
	if len(p.asked) != 2 || len(p.closed) != 1 || p.takeKept("market") != "later state" {
		t.Fatalf("asked %v, closed %d", p.asked, len(p.closed))
	}
}

// A page with a search running stays, and is asked again after another rest.
func TestBusyPageStays(t *testing.T) {
	p := newStubPages()
	p.start()
	pg := p.page("market", hides)
	p.loaded(t, pg)
	now := time.Now().Add(pageRest)
	p.sweep(now)
	p.answer("market", "", true)
	if !p.isReady(pg) || len(p.closed) != 0 {
		t.Fatal("a busy page was closed")
	}
	p.sweep(time.Now().Add(pageRest - time.Second))
	if len(p.asked) != 1 {
		t.Fatal("asked again at once")
	}
	p.sweep(time.Now().Add(pageRest))
	p.answer("market", "", false)
	if len(p.asked) != 2 || len(p.closed) != 1 {
		t.Fatalf("asked %d times, closed %d", len(p.asked), len(p.closed))
	}
}

// A box over the game has a longer rest than a window, while it is switched
// on.
func TestBoxRestsLonger(t *testing.T) {
	p := newStubPages()
	p.start()
	pg := p.page("lootbox", stays)
	on := true
	pg.box = func() bool { return on }
	p.loaded(t, pg)
	start := time.Now()
	p.sweep(start.Add(pageRest))
	if len(p.asked) != 0 {
		t.Fatal("asked after a window's rest")
	}
	p.sweep(start.Add(boxRest + time.Second))
	if len(p.asked) != 1 {
		t.Fatal("not asked after its rest")
	}
	p.answer("lootbox", "", true) // still there

	on = false
	p.sweep(time.Now().Add(pageRest))
	if len(p.asked) != 2 {
		t.Fatal("switched off, it still has a box's rest")
	}
}

// Windows are opened, swept and answered for from several goroutines at once:
// each made window is closed once at most, and the last one is there.
func TestPagesUsedWhileTheyLeave(t *testing.T) {
	p := newStubPages()
	p.start()
	pg := p.page("overlay", hides)
	stop := time.Now().Add(200 * time.Millisecond)
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(stop) {
				f()
			}
		}()
	}
	opened := 0
	run(func() {
		w := pg.window()
		if p.open(pg, func() {}) {
			opened++
			return
		}
		if p.stepped(pg, pageMade) {
			p.pass(pg, w, pageRuntime|pageLoaded)
		}
	})
	run(func() { p.sweep(time.Now().Add(pageRest)) })
	run(func() { p.answer("overlay", "x", false) })
	run(func() { pg.IsVisible() })
	wg.Wait()
	if opened == 0 || len(p.closed) == 0 {
		t.Fatalf("opened %d times, closed %d", opened, len(p.closed))
	}
	seen := map[application.Window]bool{}
	for _, w := range p.closed {
		if seen[w] || p.madeFor(w) != 1 {
			t.Fatal("a window closed twice, or one that was never made")
		}
		seen[w] = true
	}
	if seen[pg.window()] {
		t.Fatal("the page stands for a closed window")
	}
}
