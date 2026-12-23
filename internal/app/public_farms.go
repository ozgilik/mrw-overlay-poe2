package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/profileclient"
	"poe2filter/internal/publicfarm"
	"poe2filter/internal/publicprofile"
	"poe2filter/internal/trade"
)

// Farms shared from the tracker window (internal/publicfarm), on the same
// server as the public profiles and owned by the same install key.

// SharedFarm is a farm opened for reading. Texts are the wordings of its
// items' modifiers by their stat, as the trade site has them; Filter is the
// author's public filter profile, when it still is one.
type SharedFarm struct {
	Listing  publicfarm.Listing     `json:"listing"`
	Document publicfarm.Document    `json:"document"`
	Texts    map[string]string      `json:"texts"`
	Filter   *publicprofile.Listing `json:"filter"`
}

// FarmItem is a tablet or waystone the share form offers: its base, the
// unique ones on it and the modifiers it rolls.
type FarmItem struct {
	Base    string      `json:"base"`
	Uniques []string    `json:"uniques"`
	Affixes []FarmAffix `json:"affixes"`
}

// FarmAffix is a modifier an item rolls, with the range of its rolls (both
// 0: it has none), or a waystone's total (Side "total"), whose range is not
// known.
type FarmAffix struct {
	Stat string  `json:"stat"`
	Text string  `json:"text"`
	Side string  `json:"side"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
}

// FarmTags are the labels a farm can carry.
func (s *AppService) FarmTags() []string { return publicfarm.Tags }

// FarmItems lists the game's tablets, then its waystones from the highest
// tier down, with what they roll.
func (s *AppService) FarmItems() ([]FarmItem, error) {
	catalog, err := s.GetTradeCatalog()
	if err != nil {
		return nil, err
	}
	tiers, err := s.overlayTiers.Load(context.Background())
	if err != nil {
		return nil, err
	}
	return farmItems(catalog, tiers), nil
}

// waystoneTotals are what a waystone adds up to, shown above its modifiers:
// it is picked by these more than by the modifiers themselves. Each is a
// filter of the trade site's ("map_filters"), in the order the game has them.
var waystoneTotals = []struct{ text, filter string }{
	{"Item Rarity", "map_iir"}, {"Pack Size", "map_packsize"}, {"Monster Rarity", "map_rare_monsters"},
	{"Monster Effectiveness", "map_magic_monsters"}, {"Waystone Drop Chance", "map_bonus"}, {"Revives Available", "map_revives"},
}

func farmItems(catalog overlay.Catalog, tiers *overlay.TierData) []FarmItem {
	texts := statTexts(catalog)
	at := map[string]int{}
	list := []FarmItem{}
	for _, group := range catalog.Items {
		for _, e := range group.Entries {
			waystone := publicfarm.IsWaystone(e.Type)
			if !waystone && !publicfarm.IsTablet(e.Type) {
				continue
			}
			i, ok := at[e.Type]
			if !ok {
				i = len(list)
				at[e.Type] = i
				it := FarmItem{Base: e.Type, Uniques: []string{}, Affixes: []FarmAffix{}}
				if waystone {
					for _, total := range waystoneTotals {
						it.Affixes = append(it.Affixes, FarmAffix{Stat: publicfarm.TotalPrefix + total.filter, Text: total.text, Side: "total"})
					}
				}
				it.Affixes = append(it.Affixes, farmAffixes(e.Type, texts, tiers)...)
				list = append(list, it)
			}
			if e.Name != "" && !slices.Contains(list[i].Uniques, e.Name) {
				list[i].Uniques = append(list[i].Uniques, e.Name)
			}
		}
	}
	slices.SortFunc(list, func(a, b FarmItem) int {
		wa, wb := publicfarm.IsWaystone(a.Base), publicfarm.IsWaystone(b.Base)
		switch {
		case wa != wb && wa:
			return 1
		case wa != wb:
			return -1
		case wa: // "(Tier 16)" before "(Tier 2)"
			return cmp.Or(len(b.Base)-len(a.Base), strings.Compare(b.Base, a.Base))
		}
		return strings.Compare(a.Base, b.Base)
	})
	return list
}

// farmAffixes is what base rolls, each stat once: one that comes as a
// prefix and as a suffix has the range of both.
func farmAffixes(base string, texts map[string]string, tiers *overlay.TierData) []FarmAffix {
	out := []FarmAffix{}
	for _, table := range tiers.For(base, "") {
		text := texts[table.Stat]
		if text == "" {
			continue
		}
		a := FarmAffix{Stat: table.Stat, Text: text, Side: table.Affix}
		for i, tier := range table.Tiers {
			if i == 0 {
				a.Min, a.Max = tier.Min, tier.Max
			}
			a.Min, a.Max = min(a.Min, tier.Min), max(a.Max, tier.Max)
		}
		i := slices.IndexFunc(out, func(b FarmAffix) bool { return b.Stat == a.Stat })
		if i < 0 {
			out = append(out, a)
			continue
		}
		if len(table.Tiers) > 0 {
			if out[i].Min == 0 && out[i].Max == 0 {
				out[i].Min, out[i].Max = a.Min, a.Max
			}
			out[i].Min, out[i].Max = min(out[i].Min, a.Min), max(out[i].Max, a.Max)
		}
	}
	return out
}

// statTexts is every stat's wording; the site gives some twice, the game's
// present one last.
func statTexts(catalog overlay.Catalog) map[string]string {
	texts := map[string]string{}
	for _, total := range waystoneTotals {
		texts[publicfarm.TotalPrefix+total.filter] = total.text
	}
	for _, group := range catalog.Stats {
		for _, e := range group.Entries {
			texts[e.ID] = e.Text
		}
	}
	return texts
}

// CopiedItem is a tablet or waystone read from an item's copied text.
type CopiedItem struct {
	Item  publicfarm.Item   `json:"item"`
	Texts map[string]string `json:"texts"`
}

// ReadFarmItem reads a tablet or waystone from the text the game copies
// (Ctrl+C); with "" from the clipboard, once, for the button that asks for it.
func (s *AppService) ReadFarmItem(raw string) (CopiedItem, error) {
	if raw == "" {
		raw, _ = s.app.Clipboard.Text()
	}
	if strings.TrimSpace(raw) == "" || len(raw) > 16000 {
		return CopiedItem{}, errors.New(i18n.T("err.farmNoItem"))
	}
	catalog, err := s.GetTradeCatalog()
	if err != nil {
		return CopiedItem{}, err
	}
	item, err := overlay.ParseItemWith(withHeaders(raw), catalog, overlay.ParseOptions{})
	if err != nil || !publicfarm.IsTablet(item.BaseType) && !publicfarm.IsWaystone(item.BaseType) {
		return CopiedItem{}, errors.New(i18n.T("err.farmNoItem"))
	}
	return farmItemOf(item, statTexts(catalog)), nil
}

// withHeaders gives every line under the name of a plainly copied item a
// modifier header, as the game's longer text (copied with Alt down) has one:
// the parser takes modifiers from under those. What is none of them (the item
// level, how a tablet is used) then matches no stat and is left out.
func withHeaders(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "{") }) {
		return raw
	}
	out, body := make([]string, 0, 2*len(lines)), false
	for _, line := range lines {
		text := strings.TrimSpace(line)
		rule := strings.HasPrefix(text, "--")
		if body && text != "" && !rule {
			out = append(out, `{ Prefix Modifier }`)
		}
		body = body || rule
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// farmItemOf keeps what a farm says about an item: its base (or unique) and
// what it rolled, each with its roll as the least one wanted. Of a waystone
// that is its totals: its modifiers are what they come from, and asking for
// those as well would find no other waystone. The revives and uses left on
// this one are no part of the farm.
func farmItemOf(item overlay.Item, texts map[string]string) CopiedItem {
	out := CopiedItem{Item: publicfarm.Item{Base: item.BaseType}, Texts: map[string]string{}}
	if item.Rarity == "unique" && !item.Unidentified {
		out.Item.Name = item.Name
	}
	add := func(stat string, values []float64) {
		if len(out.Item.Mods) == publicfarm.MaxMods {
			return
		}
		mod := publicfarm.Mod{Stat: stat}
		if len(values) > 0 {
			// A line the game words as "reduced" counts below zero, and is
			// better the lower it is.
			if v := values[0]; v < 0 {
				mod.Max = &v
			} else {
				mod.Min = &v
			}
		}
		out.Item.Mods = append(out.Item.Mods, mod)
		out.Texts[stat] = texts[stat]
	}
	if publicfarm.IsWaystone(item.BaseType) {
		for _, total := range waystoneTotals {
			for _, p := range item.Properties {
				v, err := strconv.ParseFloat(strings.Trim(p.Value, "+% "), 64)
				if p.Name == total.text && total.filter != "map_revives" && err == nil && v > 0 {
					add(publicfarm.TotalPrefix+total.filter, []float64{v})
				}
			}
		}
		return out
	}
	for _, m := range item.Mods {
		kind, id, _ := strings.Cut(m.StatID, ".")
		if !slices.Contains([]string{"explicit", "fractured", "crafted", "desecrated"}, kind) {
			continue
		}
		stat := "explicit." + id
		if texts[stat] == "" {
			stat = m.StatID
		}
		add(stat, m.Values)
	}
	return out
}

// FarmProof makes a session of the current league's loot log the proof of a
// farm (id as LootSessionView has it).
func (s *AppService) FarmProof(id int64) (publicfarm.Proof, error) {
	view := s.GetLootLog()
	for _, v := range view.Sessions {
		if v.ID == id && v.Total.Read > 0 {
			return farmProof(v, view.DivineEx), nil
		}
	}
	return publicfarm.Proof{}, errors.New(i18n.T("err.farmNoMaps"))
}

func farmProof(v LootSessionView, divineEx float64) publicfarm.Proof {
	p := publicfarm.Proof{
		Start: v.Start / 1000, Maps: v.Total.Maps, Read: v.Total.Read, Seconds: int(v.Farm.Active),
		ValueEx: v.Total.ValueEx, CostEx: v.CostEx, DivineEx: divineEx,
		Exp: v.Total.Exp, ExpMaps: v.Total.ExpMaps, Gold: v.Total.Gold, GoldMaps: v.Total.GoldMaps,
	}
	for _, it := range v.Farm.Top {
		if it.EachEx > 0 && it.Count > 0 && len(p.Drops) < publicfarm.MaxDrops {
			p.Drops = append(p.Drops, publicfarm.Drop{Name: it.Name, Count: it.Count, EachEx: it.EachEx})
		}
	}
	return p
}

// FarmSearch makes a saved market search one to share: without its league
// and language, which are the reader's own, and without a seller's name.
func (s *AppService) FarmSearch(id string) (publicfarm.Search, error) {
	lib, err := s.overlaySearches.List()
	if err != nil {
		return publicfarm.Search{}, err
	}
	for _, saved := range lib.Searches {
		if saved.ID == id {
			q, err := sharedQuery(saved.Query)
			return publicfarm.Search{Name: saved.Name, Query: q}, err
		}
	}
	return publicfarm.Search{}, errors.New("no saved search " + id)
}

func sharedQuery(in trade.EvaluateRequest) (publicfarm.Query, error) {
	in.Filters = slices.DeleteFunc(slices.Clone(in.Filters), func(f trade.SelectedFilter) bool { return f.Input != "" })
	var q publicfarm.Query
	err := recode(in, &q)
	return q, err
}

// recode carries a search over between the market's shape and the shared
// one, which name their parts alike.
func recode(from, to any) error {
	data, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
}

// MarketSearch is a search sent to the market window under a name.
type MarketSearch struct {
	Name  string                `json:"name"`
	Query trade.EvaluateRequest `json:"query"`
}

// OpenFarmSearch opens a farm's search in the market, in the reader's league.
func (s *AppService) OpenFarmSearch(in publicfarm.Search) error {
	// Checked as part of a document: it came from one.
	if _, err := publicfarm.Encode(publicfarm.Document{Searches: []publicfarm.Search{in}}); err != nil {
		return err
	}
	out := MarketSearch{Name: in.Name}
	if err := recode(in.Query, &out.Query); err != nil {
		return err
	}
	if s.marketWindow == nil {
		return nil
	}
	s.pages.with(s.marketWindow, func() {
		s.marketWindow.tell("market-search", out)
		s.placeMarketWindow()
	})
	return nil
}

func farmErr(err error) error {
	if profileclient.IsCode(err, "farm_limit") {
		return errors.New(i18n.T("err.farmLimit"))
	}
	return serverErr(err)
}

// SharedFarms returns one page of the shared farms q finds, those of the
// player's version of the game first.
func (s *AppService) SharedFarms(q publicfarm.ListQuery) ([]publicfarm.Listing, error) {
	q.Game = s.GameVersion()
	ctx, cancel := s.profileCtx()
	defer cancel()
	list, err := s.profiles.SearchFarms(ctx, q)
	return list, farmErr(err)
}

// OpenSharedFarm downloads a farm, with the wordings and the filter profile
// it names.
func (s *AppService) OpenSharedFarm(id string) (SharedFarm, error) {
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, doc, err := s.profiles.GetFarm(ctx, id)
	if err != nil {
		return SharedFarm{}, farmErr(err)
	}
	out := SharedFarm{Listing: l, Document: doc, Texts: map[string]string{}}
	if items := slices.Concat(doc.Tablets, doc.Waystones); len(items) > 0 {
		if catalog, err := s.GetTradeCatalog(); err == nil {
			texts := statTexts(catalog)
			for _, it := range items {
				for _, m := range it.Mods {
					out.Texts[m.Stat] = texts[m.Stat]
				}
			}
		}
	}
	if doc.Filter != "" {
		if p, _, err := s.profiles.Get(ctx, doc.Filter); err == nil {
			out.Filter = &p
		}
	}
	return out, nil
}

// ShareFarm shares a farm, or updates the one it was shared as before (id).
// The game's version is the one played now: sharing it again says that this
// is how it is still done.
func (s *AppService) ShareFarm(id string, meta publicfarm.Meta, doc publicfarm.Document) (publicfarm.Listing, error) {
	account := s.session.AccountName()
	if account == "" {
		return publicfarm.Listing{}, errors.New(i18n.T("err.publishNoAccount"))
	}
	doc.Game = s.GameVersion()
	if doc.League == "" {
		doc.League = s.overlayClient.League()
	}
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, err := s.profiles.PublishFarm(ctx, id, account, meta, doc)
	if id != "" && profileclient.IsCode(err, "not_found") {
		l, err = s.profiles.PublishFarm(ctx, "", account, meta, doc)
	}
	return l, farmErr(err)
}

// RemoveSharedFarm takes this install's own farm off the server.
func (s *AppService) RemoveSharedFarm(id string) error {
	ctx, cancel := s.profileCtx()
	defer cancel()
	if err := s.profiles.RemoveFarm(ctx, id); err != nil && !profileclient.IsCode(err, "not_found") {
		return farmErr(err)
	}
	return nil
}

// SaveSharedFarm puts a farm among the saved ones, or takes it off, and
// returns how many players saved it.
func (s *AppService) SaveSharedFarm(id string, on bool) (int, error) {
	ctx, cancel := s.profileCtx()
	defer cancel()
	n, err := s.profiles.SaveFarm(ctx, id, on)
	return n, farmErr(err)
}

// ReportSharedFarm flags a farm for moderation.
func (s *AppService) ReportSharedFarm(id, reason string) error {
	ctx, cancel := s.profileCtx()
	defer cancel()
	return farmErr(s.profiles.ReportFarm(ctx, id, reason, ""))
}
