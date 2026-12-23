package app

import (
	"fmt"
	"strings"
	"testing"

	"poe2filter/internal/lootlog"
	"poe2filter/internal/overlay"
	"poe2filter/internal/publicfarm"
	"poe2filter/internal/trade"
)

func tabletCatalog() overlay.Catalog {
	return overlay.Catalog{
		Items: []overlay.ItemGroup{{ID: "map", Entries: []overlay.ItemEntry{
			{Type: "Ritual Tablet"}, {Type: "Breach Tablet"}, {Type: "Ritual Tablet", Name: "Freedom of Faith"}, {Type: "Waystone (Tier 2)"}, {Type: "Waystone (Tier 15)"}, {Type: "Waystone (Tier 16)"}}}},
		Stats: []overlay.StatGroup{
			{ID: "explicit", Entries: []overlay.StatEntry{
				{ID: "explicit.stat_1", Text: "#% increased Pack Size in Map", Type: "explicit"},
				{ID: "explicit.stat_2", Text: "Deferring Favours at Ritual Altars in Map costs #% increased Tribute", Type: "explicit"},
				{ID: "explicit.stat_3", Text: "Map contains an additional Shrine", Type: "explicit"}}},
			{ID: "pseudo", Entries: []overlay.StatEntry{{ID: "pseudo.pseudo_number_of_uses_remaining", Text: "# uses remaining (Tablets)", Type: "pseudo"}}}},
	}
}

func TestFarmTabletsWithWhatTheyRoll(t *testing.T) {
	tiers := &overlay.TierData{
		Tables: []overlay.TierTable{
			{Stat: "explicit.stat_1", Affix: "prefix", Tiers: []overlay.Tier{{Min: 6, Max: 7}, {Min: 4, Max: 5}}},
			{Stat: "explicit.stat_3", Affix: "prefix"},
			{Stat: "explicit.stat_3", Affix: "suffix", Tiers: []overlay.Tier{{Min: 1, Max: 2}}},
			{Stat: "explicit.stat_9", Affix: "suffix"}, // no wording: not offered
		},
		Bases: map[string][]int{"Ritual Tablet": {0, 1, 2, 3}},
	}
	list := farmItems(tabletCatalog(), tiers)
	if len(list) != 5 || list[0].Base != "Breach Tablet" || len(list[0].Affixes) != 0 || strings.Join(list[1].Uniques, "") != "Freedom of Faith" {
		t.Fatalf("%+v", list)
	}
	a := list[1].Affixes
	if len(a) != 2 || a[0].Min != 4 || a[0].Max != 7 || a[1].Side != "prefix" || a[1].Min != 1 || a[1].Max != 2 {
		t.Errorf("%+v", a)
	}
}

// The highest tier first, and what it adds up to before what it rolls.
func TestFarmWaystonesWithTheirTotals(t *testing.T) {
	list := farmItems(tabletCatalog(), &overlay.TierData{
		Tables: []overlay.TierTable{{Stat: "explicit.stat_3", Affix: "suffix"}}, Bases: map[string][]int{"Waystone (Tier 16)": {0}}})
	var bases []string
	for _, it := range list[2:] {
		bases = append(bases, it.Base)
	}
	if strings.Join(bases, ",") != "Waystone (Tier 16),Waystone (Tier 15),Waystone (Tier 2)" {
		t.Fatal(bases)
	}
	a := list[2].Affixes
	if len(a) != len(waystoneTotals)+1 || a[1].Stat != "filter.map_packsize" || a[1].Text != "Pack Size" || a[len(a)-1].Stat != "explicit.stat_3" {
		t.Errorf("%+v", a)
	}
}

func TestCopiedWaystoneKeepsItsTotals(t *testing.T) {
	catalog := tabletCatalog()
	item, err := overlay.ParseItemWith(withHeaders("Item Class: Waystones\r\nRarity: Rare\r\nForsaken Path\r\nWaystone (Tier 15)\r\n--------\r\nWaystone Tier: 15\r\n"+
		"Revives Available: 2\r\nItem Rarity: +26% (augmented)\r\nPack Size: +9% (augmented)\r\nWaystone Drop Chance: +90% (augmented)\r\n--------\r\nItem Level: 81\r\n--------\r\n"+
		"Map contains an additional Shrine\r\n--------\r\nCorrupted\r\n"), catalog, overlay.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := farmItemOf(item, statTexts(catalog))
	var have []string
	for _, m := range got.Item.Mods {
		have = append(have, fmt.Sprintf("%s=%v", got.Texts[m.Stat], *m.Min))
	}
	if got.Item.Base != "Waystone (Tier 15)" || got.Item.Name != "" || strings.Join(have, " ") != "Item Rarity=26 Pack Size=9 Waystone Drop Chance=90" {
		t.Fatalf("%+v %v", got.Item, have)
	}
	if _, err := publicfarm.Encode(publicfarm.Document{Waystones: []publicfarm.Item{got.Item}}); err != nil {
		t.Error(err)
	}
}

func TestCopiedTabletBecomesAFarmsTablet(t *testing.T) {
	catalog := tabletCatalog()
	const head = "Item Class: Tablet\r\nRarity: Rare\r\nCelestial Rite\r\nRitual Tablet\r\n--------\r\nItem Level: 82\r\n--------\r\n"
	const foot = "--------\r\nPlace into an allocated Lost Tower on your Atlas.\r\n--------\r\nCorrupted\r\n"
	for name, raw := range map[string]string{
		"copied plainly": head + "Adds Ritual to a Map (implicit)\r\n10 uses remaining (implicit)\r\n--------\r\n" +
			"6% increased Pack Size in Map\r\nDeferring Favours at Ritual Altars in Map costs 25% reduced Tribute\r\nMap contains an additional Shrine\r\n" + foot,
		"copied with Alt down": head + "{ Implicit Modifier }\r\n10 uses remaining (implicit)\r\n--------\r\n" +
			"{ Prefix Modifier \"Teeming\" (Tier: 1) }\r\n6(5-7)% increased Pack Size in Map\r\n" +
			"{ Suffix Modifier \"of the Penitent\" (Tier: 1) }\r\nDeferring Favours at Ritual Altars in Map costs 25(30-20)% reduced Tribute\r\n" +
			"{ Suffix Modifier \"of the Shrine\" (Tier: 1) }\r\nMap contains an additional Shrine\r\n" + foot,
	} {
		item, err := overlay.ParseItemWith(withHeaders(raw), catalog, overlay.ParseOptions{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := farmItemOf(item, statTexts(catalog))
		if got.Item.Base != "Ritual Tablet" || got.Item.Name != "" || len(got.Item.Mods) != 3 || len(got.Texts) != 3 {
			t.Fatalf("%s: %+v", name, got)
		}
		m := got.Item.Mods
		if m[0].Min == nil || *m[0].Min != 6 || m[1].Max == nil || *m[1].Max != -25 || m[1].Min != nil || m[2].Min != nil {
			t.Errorf("%s: rolls %+v", name, m)
		}
		if _, err := publicfarm.Encode(publicfarm.Document{Tablets: []publicfarm.Item{got.Item}}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCopiedUniqueTabletKeepsItsName(t *testing.T) {
	catalog := tabletCatalog()
	item, err := overlay.ParseItemWith(withHeaders("Item Class: Tablet\nRarity: Unique\nFreedom of Faith\nRitual Tablet\n--------\nItem Level: 80\n--------\nMap contains an additional Shrine\n"), catalog, overlay.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := farmItemOf(item, statTexts(catalog)).Item; got.Name != "Freedom of Faith" || got.Base != "Ritual Tablet" || len(got.Mods) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestSessionAsProof(t *testing.T) {
	v := LootSessionView{ID: 7, Start: 1766480000123, CostEx: 60, Total: lootlog.Total{Maps: 24, Read: 21, ValueEx: 480, Exp: 5, ExpMaps: 20},
		Farm: FarmView{Active: 7200.6, Top: []lootlog.Item{{Name: "Divine Orb", Count: 2, EachEx: 30}, {Name: "Unpriced", Count: 4}}}}
	p := farmProof(v, 30)
	if p.Start != 1766480000 || p.Seconds != 7200 || p.Maps != 24 || p.Read != 21 || p.CostEx != 60 || p.ExpMaps != 20 || len(p.Drops) != 1 {
		t.Fatalf("%+v", p)
	}
	if _, err := publicfarm.Encode(publicfarm.Document{Proof: &p}); err != nil {
		t.Error(err)
	}
}

func TestSharedSearchLeavesWhatIsTheAuthorsOwn(t *testing.T) {
	low := 30.0
	in := trade.EvaluateRequest{League: "Standard", Lang: "de", BaseType: "Waystone (Tier 15)", Rarity: "rare", Status: "securable",
		Groups:  []trade.SelectedStatGroup{{Type: "and", Stats: []trade.SelectedStat{{ID: "explicit.stat_1", Min: &low}}}},
		Filters: []trade.SelectedFilter{{Group: "trade_filters", ID: "account", Input: "Seller#1234"}, {Group: "map_filters", ID: "map_bonus", Min: &low}}}
	q, err := sharedQuery(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publicfarm.Encode(publicfarm.Document{Searches: []publicfarm.Search{{Name: "x", Query: q}}}); err != nil {
		t.Fatal(err)
	}
	var back trade.EvaluateRequest
	if err := recode(q, &back); err != nil {
		t.Fatal(err)
	}
	if back.League != "" || back.Lang != "" || len(back.Filters) != 1 || back.Filters[0].ID != "map_bonus" || back.BaseType != in.BaseType ||
		len(back.Groups) != 1 || *back.Groups[0].Stats[0].Min != 30 || back.Status != "securable" {
		t.Errorf("%+v", back)
	}
	if len(in.Filters) != 2 {
		t.Error("the saved search itself lost a filter")
	}
}
