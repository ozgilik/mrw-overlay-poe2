package wellofsouls

import (
	"os"
	"sync"
	"testing"
	"testing/fstest"
)

var (
	tableOnce sync.Once
	table     *Table
	tableErr  error
)

// craftTable loads the craft page's own tables, as the app ships them.
func craftTable(t *testing.T) *Table {
	t.Helper()
	tableOnce.Do(func() { table, tableErr = Load(os.DirFS("../../frontend/public/craft"), "data") })
	if tableErr != nil {
		t.Fatal(tableErr)
	}
	return table
}

func TestTemplateAndReading(t *testing.T) {
	key, ranges := template("+(5–8) to Strength")
	if key != "#tostrength" || len(ranges) != 1 || ranges[0] != [2]float64{5, 8} {
		t.Fatalf("template = %q %v", key, ranges)
	}
	key, ranges = template("(6–13)% increased Evasion Rating\n+(7–10) to maximum Life")
	if key != "#increasedevasionrating#tomaximumlife" || len(ranges) != 2 {
		t.Fatalf("hybrid template = %q %v", key, ranges)
	}
	key, ranges = template("+1 to Level of all Spell Skills")
	if key != "#tolevelofallspellskills" || ranges[0] != [2]float64{1, 1} {
		t.Fatalf("fixed template = %q %v", key, ranges)
	}
	key, values := reading("31% INCREASED TOTEM PLACEMENT SPEED")
	if key != "#increasedtotemplacementspeed" || len(values) != 1 || values[0] != 31 {
		t.Fatalf("reading = %q %v", key, values)
	}
}

// The three options of a Talisman read in the game (0.5 league): the totem
// modifier fits only Ulaman's on Talismans and Two Hand Maces, which leaves
// those two kinds for the attributes, the lowest of their eight tiers.
func TestTalismanOptions(t *testing.T) {
	got := craftTable(t).Options([]string{"+7 TO STRENGTH", "+6 TO INTELLIGENCE", "31% INCREASED TOTEM PLACEMENT SPEED"}, Item{})
	for i, want := range []Option{
		{Found: true, TierLo: 8, TierHi: 8, OfLo: 8, OfHi: 8, Min: 5, Max: 8},
		{Found: true, TierLo: 8, TierHi: 8, OfLo: 8, OfHi: 8, Min: 5, Max: 8},
		{Found: true, Lord: "Ulaman", TierLo: 1, TierHi: 1, OfLo: 1, OfHi: 1, Min: 25, Max: 31},
	} {
		want.Text = got[i].Text
		if got[i] != want {
			t.Errorf("option %d = %+v, want %+v", i, got[i], want)
		}
	}
}

// A wand's options read in the game: a wrapped lord modifier, and a fixed
// +1 whose tiers skip numbers (T8, T6, T4, T3, T1): its worst is T8, not
// the five tiers it has.
func TestWandOptions(t *testing.T) {
	got := craftTable(t).Options([]string{
		"GAIN 42 LIFE PER ENEMY KILLED",
		"ENEMIES HINDERED BY YOU TAKE 6% INCREASED CHAOS\nDAMAGE",
		"+1 TO LEVEL OF ALL LIGHTNING SPELL SKILLS",
	}, Item{})
	if o := got[0]; o.TierLo != 3 || o.TierHi != 3 || o.OfLo != 8 || o.Min != 41 || o.Max != 53 {
		t.Errorf("life per kill = %+v, want T3 of 8 (41–53)", o)
	}
	if o := got[1]; o.Lord != "Kurgal" || o.Min != 4 || o.Max != 7 {
		t.Errorf("hindered = %+v, want Kurgal 4–7", o)
	}
	// The worst tier is the highest number shown, not the number of tiers
	// (0.5: T8 of tiers T8, T6, T4, T3, T1).
	if o := got[2]; o.TierLo != o.TierHi || o.TierLo != o.OfLo {
		t.Errorf("+1 lightning = %+v, want the worst tier", o)
	}
}

// +110 to maximum Life is a different tier on every kind; the copied item
// settles it, a copied item it cannot roll on is ignored.
func TestLifeNeedsTheItem(t *testing.T) {
	tab := craftTable(t)
	life := []string{"+110 TO MAXIMUM LIFE"}
	if o := tab.Options(life, Item{})[0]; o.TierLo == o.TierHi {
		t.Fatalf("without the item = %+v, want a span", o)
	}
	if o := tab.Options(life, Item{Class: "Rings"})[0]; o.TierLo != o.TierHi || o.Min > 110 || o.Max < 110 {
		t.Fatalf("on a ring = %+v, want the one ring tier holding 110", o)
	}
	if o := tab.Options(life, Item{Class: "Wands"})[0]; o.TierLo == o.TierHi {
		t.Fatalf("with a wand that cannot roll life = %+v, want the span", o)
	}
}

func TestMisreadAndUnknown(t *testing.T) {
	tab := craftTable(t)
	if o := tab.Options([]string{"31% INCREASED TOTEM PLACMENT SPEED"}, Item{Class: "Talismans"})[0]; o.Lord != "Ulaman" {
		t.Fatalf("one letter misread = %+v", o)
	}
	if o := tab.Options([]string{"NOTHING LIKE A MODIFIER"}, Item{})[0]; o.Found {
		t.Fatalf("unknown line = %+v", o)
	}
	if o := tab.Options([]string{"+99 TO STRENGTH"}, Item{Class: "Talismans"})[0]; !o.Found || o.TierLo != 0 {
		t.Fatalf("value out of every tier = %+v", o)
	}
}

// A socketed rune's modifiers are offered too. Gloves with Kolr's Hunt: the
// first option is on no item without the rune.
func TestRuneOptions(t *testing.T) {
	tab := craftTable(t)
	offered := []string{"+40% SURPASSING CHANCE TO FIRE AN ADDITIONAL PROJECTILE", "+110 TO MAXIMUM LIFE", "+38% TO FIRE RESISTANCE"}
	want := Option{Text: offered[0], Found: true, TierLo: 2, TierHi: 2, OfLo: 3, OfHi: 3, Min: 37, Max: 50}
	hunt := Item{Class: "Gloves", Text: "Item Class: Gloves\nRarity: Rare\n--------\nCan roll Marksman modifiers (rune)\n"}
	for _, item := range []Item{{}, {Class: "Gloves"}, hunt} {
		got := tab.Options(offered, item)
		if got[0] != want {
			t.Errorf("%+v: %+v, want %+v", item, got[0], want)
		}
		if got[1].TierLo != 3 || got[1].TierHi != 3 || got[2].TierLo != 2 || got[2].TierHi != 2 {
			t.Errorf("%+v: the others = %+v, %+v, want the gloves' T3 and T2", item, got[1], got[2])
		}
	}
	// "+2 to Level of all Projectile Skills" is a normal modifier elsewhere:
	// the rune in the copied item makes it the gloves'.
	level := []string{"+2 TO LEVEL OF ALL PROJECTILE SKILLS"}
	if o := tab.Options(level, hunt)[0]; o.TierLo != 1 || o.TierHi != 1 || o.OfHi != 2 {
		t.Errorf("on gloves with the rune = %+v", o)
	}
	// What the base pool rolls stays read as the base pool's.
	for _, item := range []Item{{Class: "Gloves"}, hunt} {
		if o := tab.Options([]string{"17% INCREASED CRITICAL HIT CHANCE"}, item)[0]; o.TierLo != 4 || o.OfHi != 5 {
			t.Errorf("%+v: a value both pools have = %+v, want the normal T4 of 5", item, o)
		}
	}
}

// The craft's rules say which pools the Well draws from.
func TestPoolsFromTheRules(t *testing.T) {
	folder := func(rules string) fstest.MapFS {
		fsys := fstest.MapFS{
			"data/classes.json":            {Data: []byte(`{"classes":[{"itemClass":"Gloves","variants":[{"page":"Gloves_str"}]}]}`)},
			"data/special-currencies.json": {Data: []byte(`{"runes":{"a":{"kind":"pool","pool":"marksman","text":"Can roll Marksman modifiers"},"b":{"kind":"suffix"}}}`)},
			"data/Gloves_str.mods.json": {Data: []byte(`{"page":"Gloves_str","mods":[` +
				`{"pool":"normal","affix":"Prefix","tier":1,"text":"+(1—9) to Strength","families":["A"],"ranges":[{"min":1,"max":9}]},` +
				`{"pool":"marksman","affix":"Prefix","tier":1,"text":"(1—9)% increased Projectile Speed","families":["B"],"ranges":[{"min":1,"max":9}]},` +
				`{"pool":"league","affix":"Prefix","tier":1,"text":"(1—9)% increased Rage Cost","families":["C"],"ranges":[{"min":1,"max":9}]}]}`)},
		}
		if rules != "" {
			fsys["data/craft-rules.json"] = &fstest.MapFile{Data: []byte(rules)}
		}
		return fsys
	}
	for _, c := range []struct {
		rules        string
		rune, league bool
	}{
		{"", true, false}, // the defaults
		{`{"draws":{}}`, true, false},
		{`{"draws":{"desecrate":["normal","desecrated"]}}`, false, false},
		{`{"draws":{"desecrate":["normal","rune"],"desecrateLord":["league"]}}`, true, true},
	} {
		tab, err := Load(folder(c.rules), "data")
		if err != nil {
			t.Fatalf("%s: %v", c.rules, err)
		}
		got := tab.Options([]string{"5% INCREASED PROJECTILE SPEED", "5% INCREASED RAGE COST"}, Item{})
		if got[0].Found != c.rune || got[1].Found != c.league {
			t.Errorf("%s: found rune %v, league %v; want %v, %v", c.rules, got[0].Found, got[1].Found, c.rune, c.league)
		}
	}
	if _, err := Load(folder(`{`), "data"); err == nil {
		t.Error("broken rules were read")
	}
}
