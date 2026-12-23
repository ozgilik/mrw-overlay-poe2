package app

import (
	"context"
	"fmt"
	"image"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/collector"
	"poe2filter/internal/filter"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// expeditionShowFor is how long the price labels stay over the game. The
// panel's closing cannot be seen without watching the screen, which the
// feature never does; a click anywhere, Escape or a second press of the
// shortcut hides them sooner.
const expeditionShowFor = 30 * time.Second

// expeditionNoticeFor is how long "no panel found" stays up.
const expeditionNoticeFor = 2 * time.Second

// expeditionClearFor is how long the emptied label window stays up before it
// is hidden. A hidden window keeps the last frame it drew and shows it again
// for an instant when it comes back, so the labels are cleared first and the
// window hidden once that has been drawn.
const expeditionClearFor = 80 * time.Millisecond

// ExpeditionPrice is one reward of the Runeshape panel as the labels show
// it. Y and H are the reward text's line in the game's client area, in
// physical pixels. ValueEx is the reward's worth (the unit's when the count
// is unknown), 0 when it has no price; Below marks a worth under the loot
// filter's threshold. Pending marks an uncut gem whose price is still being
// fetched. Bg, Color and Border are the loot filter's colours for an item of
// this worth (see valueStyle), as CSS; empty when no value group takes it.
type ExpeditionPrice struct {
	Name string `json:"name"`
	// Display is Name as the game's language writes it ("" in English).
	Display    string  `json:"display,omitempty"`
	Text       string  `json:"text"`
	Count      int     `json:"count"`
	CountKnown bool    `json:"countKnown"`
	ValueEx    float64 `json:"valueEx"`
	Below      bool    `json:"below"`
	Pending    bool    `json:"pending"`
	Bg         string  `json:"bg"`
	Color      string  `json:"color"`
	Border     string  `json:"border"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	W          float64 `json:"w"`
	H          float64 `json:"h"`
}

// ExpeditionView is what the label window shows: the rows, where the panel
// ends on the right (physical pixels of the game's client area) and the
// Divine rate for the amounts. Message is "notFound" when no panel was read,
// "error" when the screen could not be read. Seq changes with every read.
// GameW and GameH are the size of the game's client area in physical pixels:
// the game draws its panels to that size, and the labels are sized by it.
//
// The same read may find the Well of Souls window instead: Well are then its
// tier labels, PanelRight where its options' panel ends, WellSpan set when a
// tier depends on an item kind not known, and Message "wellReveal" before the
// options are revealed. With neither on screen it may find the stash: Stash
// are then the price labels of its slots, and Message "stashLoading" while
// the item pictures they are told by are still being fetched.
type ExpeditionView struct {
	Rows       []ExpeditionPrice `json:"rows"`
	PanelRight float64           `json:"panelRight"`
	DivineEx   float64           `json:"divineEx"`
	Message    string            `json:"message"`
	Seq        int               `json:"seq"`
	Well       []WellLabel       `json:"well"`
	WellSpan   bool              `json:"wellSpan"`
	Stash      []StashLabel      `json:"stash"`
	// Ritual is set when the read found a Ritual's Favours window instead:
	// the list of the favours looked at (see RitualView).
	Ritual *RitualView `json:"ritual"`
	GameW  float64     `json:"gameW"`
	GameH  float64     `json:"gameH"`
}

type expeditionState struct {
	mu   sync.Mutex
	view ExpeditionView
	// up is set while the labels of view are meant to be on screen. Hiding
	// clears it at once; the window itself goes a moment later.
	up    bool
	timer *time.Timer
	// press counts the presses that read: what an earlier one read is not
	// shown once a later one is under way.
	press int
	// gems are poe2scout's uncut gem prices by name (the shared price list
	// has none), fetched at gemsAt and reused a while.
	gems   map[string]float64
	gemsAt time.Time
	// threshold is the loot filter's value threshold at the last read.
	threshold float64
	// client is the game's client area on the screen at the last read and
	// area the map it was read in: a click on a row is the reward chosen.
	client image.Rectangle
	area   overlay.Area
}

// uncutGemsFor is how long poe2scout's uncut gem prices are reused.
const uncutGemsFor = 30 * time.Minute

// GetExpeditionView returns the labels on screen, for a window that opens
// after the read; once they are hidden it returns no rows.
func (s *AppService) GetExpeditionView() ExpeditionView {
	s.expedition.mu.Lock()
	defer s.expedition.mu.Unlock()
	if !s.expedition.up {
		return ExpeditionView{Seq: s.expedition.view.Seq}
	}
	return s.expedition.view
}

// expeditionShowing reports whether the labels are up: not cleared, and their
// window on screen.
func (s *AppService) expeditionShowing() bool {
	s.expedition.mu.Lock()
	up := s.expedition.up
	s.expedition.mu.Unlock()
	return up && s.expeditionWindow != nil && s.expeditionWindow.IsVisible()
}

// expeditionPressReads tells whether a press while view is on screen reads
// again rather than hides it. A stash is read again: another tab may be open,
// or more of an item in it. So is a Ritual, for the next favour, and after a
// notice there is nothing to hide.
func expeditionPressReads(view ExpeditionView) bool {
	return view.Ritual != nil || len(view.Stash) > 0 || view.Message != ""
}

// clickWatch notes whether pressed was true at some time from now until the
// returned function is called, which tells. What is held down now counts only
// once it was let go.
func clickWatch(pressed func() bool) (seen func() bool) {
	stop, done := make(chan struct{}), make(chan bool, 1)
	held := pressed()
	go func() {
		tick := time.NewTicker(15 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				done <- pressed() && !held
				return
			case <-tick.C:
				down := pressed()
				if down && !held {
					<-stop
					done <- true
					return
				}
				held = down
			}
		}
	}()
	return func() bool {
		close(stop)
		return <-done
	}
}

// captureExpedition reads the Runeshape panel, or the Well of Souls window,
// or the stash once and lays the prices or tiers over the game; pressed again
// while they show, it hides them, or reads again (expeditionPressReads). The
// last press counts: what an earlier one is still reading is dropped, and so
// is a read during which the player clicked, since what it saw may be gone
// (another stash tab).
func (s *AppService) captureExpedition() {
	s.overlayMu.RLock()
	enabled := s.overlaySettings.Enabled
	s.overlayMu.RUnlock()
	if !enabled || s.expeditionWindow == nil {
		return
	}
	if s.expeditionShowing() {
		s.expedition.mu.Lock()
		shown := s.expedition.view
		s.expedition.mu.Unlock()
		if !expeditionPressReads(shown) {
			s.hideExpedition()
			return
		}
		if shown.Ritual == nil {
			// Labels left on the slots would be read as part of them.
			s.hideExpedition()
			time.Sleep(expeditionClearFor + invScanSettle)
		}
	}
	s.expedition.mu.Lock()
	s.expedition.press++
	press := s.expedition.press
	s.expedition.mu.Unlock()
	last := func() bool {
		s.expedition.mu.Lock()
		defer s.expedition.mu.Unlock()
		return s.expedition.press == press
	}
	clicked := clickWatch(overlay.ClickOrEscape)
	view, client, gems := s.readExpedition(last)
	// A Ritual's favour is in its list by now, whatever came after.
	if gone := clicked(); (gone || !last()) && view.Ritual == nil {
		return
	}
	view.GameW, view.GameH = float64(client.Dx()), float64(client.Dy())
	var area overlay.Area
	if path, _ := s.gameLog.Load().(string); path != "" {
		area = overlay.LastMap(path)
	}
	s.expedition.mu.Lock()
	view.Seq = s.expedition.view.Seq + 1
	s.expedition.view = view
	s.expedition.up = true
	s.expedition.client, s.expedition.area = client, area
	if s.expedition.timer != nil {
		s.expedition.timer.Stop()
	}
	showFor := expeditionShowFor
	if view.Message != "" {
		showFor = expeditionNoticeFor
	} else if view.Ritual != nil {
		showFor = ritualShowFor
	}
	s.expedition.timer = time.AfterFunc(showFor, s.hideExpedition)
	s.expedition.mu.Unlock()
	tell("expedition-view", view, s.expeditionWindow)
	if len(gems) > 0 {
		go s.priceExpeditionGems(view.Seq, gems)
	}

	if client.Empty() {
		return
	}
	s.pages.with(s.expeditionWindow, func() {
		s.expedition.mu.Lock()
		current := s.expedition.up && s.expedition.view.Seq == view.Seq
		s.expedition.mu.Unlock()
		if !current {
			return // hidden, or read again, while the window was being made
		}
		showOver(s.expeditionWindow, client)
		giveFocusBack(s.expeditionWindow)
		go s.hideExpeditionOnClick(view.Seq)
	})
}

// hideExpeditionOnClick hides the labels of read seq at the next click or
// Escape (choosing a reward changes the panel). The window lets clicks
// through, so the buttons are polled while it shows; a button already down
// when the labels appear counts only once released. A left click on a row
// is that reward chosen (expeditionClicked).
func (s *AppService) hideExpeditionOnClick(seq int) {
	// A Ritual's list stays through clicks (a favour is bought with one):
	// only Escape takes it away.
	pressed := overlay.ClickOrEscape
	if s.ritualShowing() {
		pressed = overlay.EscapeDown
	}
	held := pressed()
	shown, start := false, time.Now()
	for range time.Tick(30 * time.Millisecond) {
		s.expedition.mu.Lock()
		current := s.expedition.view.Seq == seq
		s.expedition.mu.Unlock()
		visible := s.expeditionShowing()
		shown = shown || visible
		// Showing the window may take a moment; once shown, hidden is done.
		if !current || !visible && (shown || time.Since(start) > time.Second) {
			return
		}
		down := pressed()
		if down && !held {
			if overlay.LeftButtonDown() {
				if x, y, ok := overlay.CursorPosition(); ok {
					s.expeditionClicked(seq, x, y)
				}
			}
			s.hideExpedition()
			return
		}
		held = down
	}
}

// hideExpedition takes the labels off the screen: the page drops them at
// once, and the window is hidden after expeditionClearFor unless a newer read
// has come up by then.
func (s *AppService) hideExpedition() {
	s.expedition.mu.Lock()
	if !s.expedition.up {
		s.expedition.mu.Unlock()
		return
	}
	s.expedition.up = false
	seq := s.expedition.view.Seq
	s.expedition.mu.Unlock()
	if s.app != nil {
		tell("expedition-clear", seq, s.expeditionWindow)
	}
	time.AfterFunc(expeditionClearFor, func() {
		s.expedition.mu.Lock()
		superseded := s.expedition.up
		s.expedition.mu.Unlock()
		if !superseded && s.expeditionWindow != nil && s.expeditionWindow.IsVisible() {
			s.expeditionWindow.Hide()
		}
	})
}

// readExpedition reads the panel and prices its rewards; client is the
// game's client area on the screen (empty when the game is not found). gems
// are the uncut gem rows (row index to gem name) left to price once
// poe2scout's prices arrive.
func (s *AppService) readExpedition(last func() bool) (view ExpeditionView, client image.Rectangle, gems map[int]string) {
	catalog, err := s.overlayCatalog.Load(context.Background())
	if err != nil {
		log.Printf("expedition: catalog: %v", err)
		view.Message = "error"
		return view, client, nil
	}
	var names []string
	for _, group := range catalog.Items {
		if group.ID == "currency" {
			for _, entry := range group.Entries {
				names = append(names, entry.Type)
			}
		}
	}
	loc := screenLocale()
	if loc != nil {
		// Local names, and the English ones the game shows while Alt is held.
		names = append(loc.NamesFor(names), names...)
	}
	restore := s.clearStash()
	// Where the player may be at a stash, it is looked for before any text is
	// read, which takes most of the time.
	var stash ExpeditionView
	var isStash, looked bool
	first := func(shot *image.RGBA, height int) bool {
		if !s.stashMayBeOpen() {
			return false
		}
		looked = true
		stash, isStash = s.stashView(shot, height)
		return !last() || isStash && len(stash.Stash) >= stashLikely
	}
	panels, client, err := overlay.ReadGamePanels(names, restore, first)
	restore()
	if err == nil && (!last() || isStash && len(stash.Stash) >= stashLikely) {
		return stash, client, nil
	}
	if err == nil && !panels.IsWell {
		if favours, ok := s.ritualView(panels.Lines, client.Size()); ok {
			return favours, client, nil
		}
	}
	if err == nil && panels.IsWell {
		return s.wellView(panels.Well, loc), client, nil
	}
	if err == nil && len(panels.Runes) == 0 && panels.Shot != nil {
		if !looked {
			stash, isStash = s.stashView(panels.Shot, client.Dy())
		}
		if isStash {
			return stash, client, nil
		}
	}
	rows := panels.Runes
	// Prices and recipes go by the English names; the label keeps the
	// name the game shows.
	display := make([]string, len(rows))
	if loc != nil {
		for i := range rows {
			if en, ok := loc.EnglishName(rows[i].Name); ok {
				display[i] = rows[i].Name
				rows[i].Name = en
			}
		}
	}
	if err != nil {
		log.Printf("expedition: screen text: %v", err)
		view.Message = "error"
		return view, client, nil
	}
	if len(rows) == 0 {
		view.Message = "notFound"
		return view, client, nil
	}
	areaLevel := 0
	if path, _ := s.gameLog.Load().(string); path != "" {
		areaLevel, _ = overlay.LastArea(path)
	}
	overlay.ResolveRuneCounts(rows, areaLevel)
	threshold := 0.0
	if last := s.eng.State().Last; last != nil {
		threshold = last.ThresholdEx
	}
	s.expedition.mu.Lock()
	s.expedition.threshold = threshold
	s.expedition.mu.Unlock()
	snap := s.eng.Prices()
	view.DivineEx = overlay.QuoteCurrency(snap, "Divine Orb").DivineEx
	style := s.expeditionStyler(snap)
	gems = map[int]string{}
	s.expedition.mu.Lock()
	gemPrices := s.expedition.gems
	if time.Since(s.expedition.gemsAt) > uncutGemsFor {
		gemPrices = nil
	}
	s.expedition.mu.Unlock()
	var rights []float64
	for i, row := range rows {
		price := ExpeditionPrice{Name: row.Name, Display: display[i], Text: row.Text, Count: row.Count, CountKnown: row.CountRead,
			X: row.X, Y: row.Y, W: row.W, H: row.H}
		if row.Name != "" {
			if q := overlay.QuoteCurrency(snap, row.Name); q.Found {
				price.ValueEx = q.ValueEx
				if row.CountRead {
					price.ValueEx *= float64(row.Count)
				}
				price.Below = threshold > 0 && price.ValueEx < threshold
				style(&price)
			}
		} else if name, ok := overlay.UncutGem(row.Text); ok {
			price.Name = name
			// The shared price list carries skill and spirit gems by level
			// once the scan servers collect them; poe2scout fills in until
			// then, and for support gems.
			if q := overlay.QuoteCurrency(snap, name); q.Found {
				price.ValueEx = q.ValueEx * float64(max(1, row.Count))
				price.Below = threshold > 0 && price.ValueEx < threshold
				style(&price)
			} else if gemPrices != nil {
				price.ValueEx = gemPrices[name] * float64(max(1, row.Count))
				price.Below = price.ValueEx > 0 && threshold > 0 && price.ValueEx < threshold
				style(&price)
			} else {
				price.Pending = true
				gems[i] = name
			}
		}
		view.Rows = append(view.Rows, price)
		rights = append(rights, row.Right)
	}
	slices.Sort(rights)
	view.PanelRight = rights[len(rights)/2]
	return view, client, gems
}

// priceExpeditionGems fetches poe2scout's uncut gem prices for the gem rows
// of read seq and puts them on their labels.
func (s *AppService) priceExpeditionGems(seq int, gems map[int]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	prices, err := collector.FetchScoutUncutGems(ctx, &http.Client{Timeout: 30 * time.Second}, s.eng.Config().LeagueName)
	if err != nil {
		log.Printf("expedition: uncut gem prices: %v", err)
	}
	style := s.expeditionStyler(s.eng.Prices())
	s.expedition.mu.Lock()
	if err == nil {
		s.expedition.gems, s.expedition.gemsAt = prices, time.Now()
	}
	if s.expedition.view.Seq != seq {
		s.expedition.mu.Unlock()
		return
	}
	for i, name := range gems {
		if i >= len(s.expedition.view.Rows) {
			continue
		}
		row := &s.expedition.view.Rows[i]
		row.Pending = false
		row.ValueEx = prices[name] * float64(max(1, row.Count))
		row.Below = row.ValueEx > 0 && s.expedition.threshold > 0 && row.ValueEx < s.expedition.threshold
		style(row)
	}
	view := s.expedition.view
	view.Rows = slices.Clone(view.Rows)
	up := s.expedition.up
	s.expedition.mu.Unlock()
	if up {
		tell("expedition-view", view, s.expeditionWindow)
	}
}

// expeditionStyler colours a priced label as the loot filter would show an
// item of that worth.
func (s *AppService) expeditionStyler(snap *prices.Snapshot) func(*ExpeditionPrice) {
	cfg, ns := s.eng.Config(), s.eng.NeverSinkStyles()
	var rates prices.Rates
	if snap != nil {
		rates = snap.Rates
	}
	return func(p *ExpeditionPrice) {
		if t, ok := valueStyle(cfg, ns, rates, p.Name, p.ValueEx); ok {
			p.Bg, p.Color, p.Border = cssColor(t.BgColor), cssColor(t.TextColor), cssColor(t.Border)
		}
	}
}

// valueStyle is the look the loot filter gives an item worth valueEx: that
// of the highest value group whose threshold it reaches (the filter writes
// them highest first, and the first match wins). Divine Orb keeps its own
// group's look, as in the filter.
func valueStyle(cfg filter.Config, ns map[string]filter.Theme, rates prices.Rates, name string, valueEx float64) (filter.Theme, bool) {
	if name == "Divine Orb" {
		t, _ := cfg.Palette(filter.GroupDivine, ns)
		return t, true
	}
	if valueEx <= 0 {
		return filter.Theme{}, false
	}
	best, bestEx := -1, -1.0
	for i, g := range cfg.ItemGroups {
		if g.GroupMode() != filter.ItemGroupModeValue {
			continue
		}
		if ex := g.ThresholdEx(rates); ex > 0 && valueEx >= ex && ex > bestEx {
			best, bestEx = i, ex
		}
	}
	if best < 0 {
		return filter.Theme{}, false
	}
	t, _ := cfg.Palette(cfg.ItemGroups[best].StyleKey(), ns)
	return t, true
}

// cssColor turns a filter colour ("255 215 0 255") into CSS; "" when unset.
func cssColor(rgba string) string {
	f := strings.Fields(rgba)
	if len(f) < 3 {
		return ""
	}
	alpha := 1.0
	if len(f) > 3 {
		if a, err := strconv.Atoi(f[3]); err == nil {
			alpha = float64(a) / 255
		}
	}
	return fmt.Sprintf("rgba(%s,%s,%s,%.2f)", f[0], f[1], f[2], alpha)
}
