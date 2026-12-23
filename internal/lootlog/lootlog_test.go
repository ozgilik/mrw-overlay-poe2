package lootlog

import (
	"testing"
	"time"
)

var (
	hideout = Area{ID: "HideoutShrine", Seed: "1", Rest: true}
	isle    = Area{ID: "MapWaywardIsle", Level: 79, Seed: "817"}
	arena   = Area{ID: "MapWaywardIsle_Boss", Level: 79, Seed: "55"}
	crypt   = Area{ID: "MapCrypt", Level: 80, Seed: "9"}
)

func worth(name string) float64 {
	return map[string]float64{"Divine Orb": 700, "Exalted Orb": 1, "Chaos Orb": 70}[name]
}

type clock struct{ t time.Time }

func (c *clock) next() time.Time { c.t = c.t.Add(time.Minute); return c.t }

func scan(at time.Time, items map[string]int) Scan { return Scan{At: at, Items: items} }

func TestARunIsTheGainBetweenTheReadsAroundIt(t *testing.T) {
	s := New(t.TempDir())
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	s.Place(hideout)
	if _, _, err := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 20, "Chaos Orb": 3}), worth); err != nil {
		t.Fatal(err)
	}
	_ = s.Entered("L", isle, c.next())
	_ = s.Entered("L", arena, c.next()) // the boss arena is part of the map
	_ = s.Entered("L", hideout, c.next())
	if id, at, ok := s.Waiting("L"); !ok || id != isle.ID || at.IsZero() {
		t.Fatalf("waiting %q %v", id, ok)
	}
	// Two more Exalted, a Divine, one Chaos used: the gain is 2 + 700.
	m, r, err := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 22, "Divine Orb": 1, "Chaos Orb": 2}), worth)
	if err != nil || m == nil || r == nil {
		t.Fatalf("no run closed: %v", err)
	}
	if !r.Fresh || r.NoBase || r.Unread || r.ValueEx != 702 || len(r.Items) != 2 || m.AreaID != isle.ID {
		t.Errorf("run %+v of %s", r, m.AreaID)
	}
	if _, _, ok := s.Waiting("L"); ok {
		t.Error("still waiting after the read")
	}
}

func TestBackIntoTheSameMapGoesOnWithIt(t *testing.T) {
	s := New(t.TempDir())
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	s.Place(hideout)
	s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 1}), worth)
	s.Entered("L", isle, c.next())
	s.Entered("L", hideout, c.next())
	s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 5}), worth) // +4, then stash it all
	s.Scanned("L", scan(c.next(), map[string]int{}), worth)
	s.Entered("L", isle, c.next()) // through the same portal
	s.Entered("L", hideout, c.next())
	s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 3}), worth)
	list := s.Maps("L")
	if len(list) != 1 || len(list[0].Runs) != 2 || list[0].ValueEx != 7 {
		t.Fatalf("maps %+v", list)
	}
	// Another instance of the same map is another map.
	s.Entered("L", Area{ID: isle.ID, Level: 79, Seed: "999"}, c.next())
	s.Entered("L", hideout, c.next())
	s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 4}), worth)
	if list = s.Maps("L"); len(list) != 2 || list[0].Seed != "999" || list[0].ValueEx != 1 {
		t.Fatalf("new instance: %+v", list)
	}
}

func TestUnreadBaselessAndStaleRuns(t *testing.T) {
	s := New(t.TempDir())
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	s.Place(hideout)
	// No read before the first map: its gain is not known.
	s.Entered("L", isle, c.next())
	s.Entered("L", hideout, c.next())
	if _, r, _ := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 5}), worth); r == nil || !r.NoBase || r.ValueEx != 0 {
		t.Fatalf("baseless run %+v", r)
	}
	// Home from the next map and straight into a third: no read after.
	s.Entered("L", crypt, c.next())
	s.Entered("L", hideout, c.next())
	s.Entered("L", isle, c.next())
	list := s.Maps("L")
	if len(list) != 2 || !list[0].Runs[0].Unread || list[0].AreaID != crypt.ID {
		t.Fatalf("unread run: %+v", list)
	}
	// That third map's base was read on an earlier visit home: stale.
	s.Entered("L", hideout, c.next())
	if _, r, _ := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 9}), worth); r == nil || r.Fresh || r.ValueEx != 4 {
		t.Fatalf("stale run %+v", r)
	}
}

func TestReadsInAMapKeepNothing(t *testing.T) {
	s := New(t.TempDir())
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	// Unknown place: nothing kept either.
	if m, r, _ := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 1}), worth); m != nil || r != nil {
		t.Fatal("kept a read made nowhere known")
	}
	s.Place(hideout)
	s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 1}), worth)
	s.Entered("L", isle, c.next())
	if m, _, _ := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 50}), worth); m != nil {
		t.Fatal("a read in the map closed a run")
	}
	s.Entered("L", hideout, c.next())
	if _, r, _ := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 3}), worth); r == nil || r.ValueEx != 2 {
		t.Fatalf("run %+v: the read in the map must not be the base", r)
	}
}

func TestTheLogSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	s.Place(hideout)
	s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 1}), worth)
	s.Entered("L", isle, c.next())
	// The app restarts while the player is in the map.
	s = New(dir)
	s.Place(isle)
	s.Entered("L", hideout, c.next())
	if _, r, _ := s.Scanned("L", scan(c.next(), map[string]int{"Exalted Orb": 2}), worth); r == nil || r.ValueEx != 1 {
		t.Fatalf("run across a restart: %+v", r)
	}
	if list := New(dir).Maps("L"); len(list) != 1 {
		t.Fatalf("maps after reopening: %+v", list)
	}
	now := time.Date(2026, 10, 19, 20, 3, 0, 0, time.UTC)
	if tot := Sum(s.Maps("L"), now); tot.Maps != 0 {
		t.Errorf("sum since after the map: %+v", tot)
	}
	if err := s.Delete("L", s.Maps("L")[0].At); err != nil || len(s.Maps("L")) != 0 {
		t.Errorf("delete: %v %+v", err, s.Maps("L"))
	}
}

func TestGainCountsOnlyWhatWentUp(t *testing.T) {
	got := Gain(map[string]int{"A": 5, "B": 2}, map[string]int{"A": 3, "B": 4, "C": 1})
	if len(got) != 2 || got[0] != (Item{Name: "B", Count: 2}) || got[1] != (Item{Name: "C", Count: 1}) {
		t.Errorf("gain %+v", got)
	}
}

func TestStateFollowsTheTrip(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	if st := s.State("L"); st.Known || st.Last != nil {
		t.Fatalf("fresh store %+v", st)
	}
	s.Place(hideout)
	read := c.next()
	s.Scanned("L", scan(read, map[string]int{"Exalted Orb": 3}), worth)
	if st := s.State("L"); !st.InRest || st.Last == nil || !st.Last.At.Equal(read) || !st.Fresh || st.TripArea != "" {
		t.Fatalf("in the hideout %+v", st)
	}
	in := c.next()
	s.Entered("L", isle, in)
	st := s.State("L")
	if st.InRest || st.TripArea != isle.ID || !st.Entered.Equal(in) || st.Base == nil || st.Base.Items["Exalted Orb"] != 3 || !st.TripFresh || st.Back {
		t.Fatalf("in the map %+v", st)
	}
	s.Entered("L", hideout, c.next())
	if st := s.State("L"); !st.Back || st.Fresh {
		t.Fatalf("back %+v", st)
	}
	if st := New(dir).State("L"); !st.Back || st.TripArea != isle.ID {
		t.Errorf("trip not kept: %+v", st)
	}
}

func TestARunKeepsTheDoubtsOfBothReads(t *testing.T) {
	s := New(t.TempDir())
	c := &clock{time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)}
	s.Place(hideout)
	before := scan(c.next(), map[string]int{"Exalted Orb": 3})
	before.Unsure, before.Doubts = 1, []Doubt{{Row: 2, Col: 7, Name: "Exalted Orb", Count: 3, Why: "count"}}
	s.Scanned("L", before, worth)
	s.Entered("L", isle, c.next())
	s.Entered("L", hideout, c.next())
	after := scan(c.next(), map[string]int{"Exalted Orb": 5})
	after.Unsure, after.Doubts = 1, []Doubt{{Row: 1, Col: 1, Name: "Uncut Skill Gem", Count: 1, Why: "item"}}
	_, r, _ := s.Scanned("L", after, worth)
	if r == nil || r.Unsure != 2 || len(r.Doubts) != 2 || r.Doubts[0].After || !r.Doubts[1].After || r.Doubts[1].Why != "item" {
		t.Fatalf("run %+v", r)
	}
}

func i64(n int64) *int64 { return &n }

func TestRunKeepsExperienceAndGold(t *testing.T) {
	s := New(t.TempDir())
	const lg = "L"
	now := time.Now()
	worth := func(string) float64 { return 0 }
	hideout := Area{ID: "Hideout", Rest: true}
	mapA := Area{ID: "MapA", Seed: "1"}
	mapB := Area{ID: "MapB", Seed: "2"}
	scan := func(exp, gold *int64) (*Run, *Map) {
		m, r, err := s.Scanned(lg, Scan{At: now, Items: map[string]int{}, Exp: exp, Gold: gold}, worth)
		if err != nil {
			t.Fatal(err)
		}
		return r, m
	}
	if err := s.Entered(lg, hideout, now); err != nil {
		t.Fatal(err)
	}
	if !s.NeedExp(lg) {
		t.Fatal("no read yet: experience is needed")
	}
	scan(i64(1000), i64(500))
	if s.NeedExp(lg) {
		t.Fatal("experience known: no need to read it again")
	}
	// A later read without them keeps them for the next map.
	scan(nil, nil)

	s.Entered(lg, mapA, now)
	s.Entered(lg, hideout, now)
	if !s.NeedExp(lg) {
		t.Fatal("back from a map: experience is needed")
	}
	// Gold went down: some was spent, so what the map brought is not known.
	r, m := scan(i64(1600), i64(450))
	if r.Exp == nil || *r.Exp != 600 || r.Gold != nil {
		t.Fatalf("run: %v %v", r.Exp, r.Gold)
	}
	if *m.Exp != 600 || m.Gold != nil {
		t.Fatalf("map: %v %v", m.Exp, m.Gold)
	}
	// Loot sold at home is no part of the next map.
	if err := s.SetReadout(lg, nil, nil, i64(700)); err != nil {
		t.Fatal(err)
	}

	// Back into the same map: its second run adds up.
	s.Entered(lg, mapA, now)
	s.Entered(lg, hideout, now)
	r, m = scan(i64(1700), i64(710))
	if *r.Exp != 100 || *m.Exp != 700 || *m.Gold != 10 {
		t.Fatalf("second run: %v, map %v %v", *r.Exp, *m.Exp, *m.Gold)
	}

	// Home and out again without a read: the next difference would span two
	// maps, so neither is known.
	s.Entered(lg, mapB, now)
	s.Entered(lg, hideout, now)
	s.Entered(lg, Area{ID: "MapC", Seed: "3"}, now)
	s.Entered(lg, hideout, now)
	if r, _ := scan(i64(2500), i64(600)); r.Exp != nil || r.Gold != nil {
		t.Fatalf("across an unread map: %v %v", r.Exp, r.Gold)
	}
	total := Sum(s.Maps(lg), time.Time{})
	if total.Exp != 700 || total.ExpMaps != 1 || total.Gold != 10 || total.GoldMaps != 1 {
		t.Fatalf("total: %+v", total)
	}
}

func TestDropSpentTakesOutGoldThatWentDown(t *testing.T) {
	maps := []Map{
		{Gold: i64(70), Runs: []Run{{Gold: i64(100)}, {Gold: i64(-30)}}},
		{Gold: i64(-5), Runs: []Run{{Gold: i64(-5)}, {Unread: true}}},
		{Gold: i64(8), Runs: []Run{{Gold: i64(8)}}},
	}
	dropSpent(maps)
	if maps[0].Gold == nil || *maps[0].Gold != 100 || maps[0].Runs[1].Gold != nil {
		t.Errorf("a map with one run spent: %v", maps[0].Gold)
	}
	if maps[1].Gold != nil {
		t.Errorf("a map with no gold known: %v", *maps[1].Gold)
	}
	if maps[2].Gold == nil || *maps[2].Gold != 8 {
		t.Errorf("an untouched map: %v", maps[2].Gold)
	}
}

func TestExperienceFromBeforeTheAppStartedIsNotABase(t *testing.T) {
	dir := t.TempDir()
	const lg = "L"
	now := time.Now()
	worth := func(string) float64 { return 0 }
	hideout := Area{ID: "Hideout", Rest: true}
	s := New(dir)
	s.Entered(lg, hideout, now)
	s.Scanned(lg, Scan{At: now, Items: map[string]int{}, Exp: i64(1000), Gold: i64(5)}, worth)

	// The app starts again: maps may have been played meanwhile.
	s = New(dir)
	s.Place(hideout)
	if !s.NeedExp(lg) {
		t.Fatal("the saved experience may be old")
	}
	s.Entered(lg, Area{ID: "MapA", Seed: "1"}, now)
	s.Entered(lg, hideout, now)
	_, r, err := s.Scanned(lg, Scan{At: now, Items: map[string]int{}, Exp: i64(9000), Gold: i64(50)}, worth)
	if err != nil {
		t.Fatal(err)
	}
	if r.Exp != nil || r.Gold != nil {
		t.Fatalf("run from an old base: %v %v", r.Exp, r.Gold)
	}

	// Read again on arrival, the same saved read does serve.
	s = New(dir)
	s.Place(hideout)
	if err := s.SetReadout(lg, i64(9500), i64(12000), nil); err != nil {
		t.Fatal(err)
	}
	if s.NeedExp(lg) {
		t.Fatal("experience read since the app started")
	}
	if left := s.ExpLeft(lg); left == nil || *left != 2500 {
		t.Fatalf("left to the next level: %v", left)
	}
	s.Entered(lg, Area{ID: "MapB", Seed: "2"}, now)
	s.Entered(lg, hideout, now)
	_, r, _ = s.Scanned(lg, Scan{At: now, Items: map[string]int{}, Exp: i64(9700)}, worth)
	if r.Exp == nil || *r.Exp != 200 {
		t.Fatalf("run from a read on arrival: %v", r.Exp)
	}
}

// An average by map is over the maps the loot was counted in: read ones, and
// ones left unread before a read, which that read's gain takes in.
func TestSumCountsTheMapsItsLootIsFrom(t *testing.T) {
	at := func(min int) time.Time { return time.Date(2026, 12, 22, 7, min, 0, 0, time.UTC) }
	run := func(from, to int) Run { return Run{From: at(from), To: at(to), Fresh: true} }
	unread := func(from, to int) Run { return Run{From: at(from), To: at(to), Unread: true} }
	stale := run(20, 40) // its base is from before the map at 21
	stale.Fresh = false
	list := []Map{ // newest first
		{Runs: []Run{unread(55, 60)}}, // nothing was read after it
		{ValueEx: 4, Runs: []Run{unread(41, 45), run(45, 50)}},
		{ValueEx: 30, Runs: []Run{stale}},
		{Runs: []Run{unread(21, 30)}}, // in the gain of the one above
		{Runs: []Run{run(10, 20)}},    // read, and brought nothing
		{Runs: []Run{{From: at(5), To: at(9), NoBase: true}}},
		{},
	}
	if got := Sum(list, time.Time{}); got.Maps != 7 || got.Read != 4 || got.ValueEx != 34 {
		t.Errorf("%+v", got)
	}
}

// The same through the log itself: home and out again without a read.
func TestAMapLeftUnreadIsInTheNextGain(t *testing.T) {
	s := New(t.TempDir())
	const lg = "L"
	now := time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC)
	step := func() time.Time { now = now.Add(time.Minute); return now }
	home, read := Area{ID: "HideoutX", Rest: true}, func(n int) {
		t.Helper()
		if _, _, err := s.Scanned(lg, Scan{At: step(), Items: map[string]int{"Orb": n}}, func(string) float64 { return 1 }); err != nil {
			t.Fatal(err)
		}
	}
	enter := func(a Area) {
		t.Helper()
		if err := s.Entered(lg, a, step()); err != nil {
			t.Fatal(err)
		}
	}
	enter(home)
	read(0)
	for i, readAfter := range []bool{true, false, true, false} {
		enter(Area{ID: "MapA", Seed: string(rune('a' + i))})
		enter(home)
		if readAfter {
			read(10 * (i + 1)) // 10 after the first, 30 after the third
		}
	}
	enter(Area{ID: "MapB", Seed: "z"}) // closes the fourth's run unread
	got := Sum(s.Maps(lg), time.Time{})
	// 10 from the first, 20 from the second and third together.
	if got.Maps != 4 || got.Read != 3 || got.ValueEx != 30 {
		t.Errorf("%+v", got)
	}
}
