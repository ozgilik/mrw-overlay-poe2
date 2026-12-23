// Package publicfarm is the shape of a farm shared through the profile
// server: how a player farms, in words and as the tablets, waystones, market
// searches and filter it takes, with a session of the loot log as proof when the
// author adds one. The app and the server use the same code, and the app
// still checks every download itself.
//
// The author writes a name, a description and names for the searches.
// Everything else is ids and numbers: the reader's own app says what an id
// is called, so a document cannot show words of its own as a modifier.
package publicfarm

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"poe2filter/internal/docrules"
)

// FormatVersion is the version of Document. A document of another version is
// refused rather than guessed at.
const FormatVersion = 1

// Limits of a document. MaxBytes bounds what is read at all; the rest bound
// what a valid document may hold.
const (
	MaxBytes     = 64 << 10
	MaxNameLen   = 60
	MaxDescLen   = 1500
	MaxDescLines = 60
	MaxTags      = 5
	MaxTablets   = 6
	MaxWaystones = 4
	MaxMods      = 12 // of one tablet or waystone
	MaxSearches  = 6
	MaxStats     = 40 // of one search, over all its groups
	MaxFilters   = 60
	MaxDrops     = 12
	MaxMaps      = 100_000
	MaxWorth     = 1e9 // Exalted Orbs
	MaxTotal     = 1e13
)

// Tags are the labels the app offers. A document may carry others that look
// like one (a newer app's): they are kept, and shown only by an app that
// knows them.
var Tags = []string{
	"abyss", "breach", "delirium", "expedition", "irradiated", "ritual", "temple",
	"boss", "essence", "strongbox", "rogue-exile", "rare-monsters",
	"currency", "gold", "experience", "low-budget",
}

// Document is what is published and downloaded.
type Document struct {
	Format    int      `json:"format"`
	Game      string   `json:"game"`   // the game's version when it was shared
	League    string   `json:"league"` // the author's
	Tablets   []Item   `json:"tablets,omitempty"`
	Waystones []Item   `json:"waystones,omitempty"`
	Searches  []Search `json:"searches,omitempty"`
	Filter    string   `json:"filter,omitempty"` // a public filter profile's id
	Proof     *Proof   `json:"proof,omitempty"`
}

// Item is a tablet or a waystone to use: its base, or the unique one of that
// name, and the modifiers it should have.
type Item struct {
	Base string `json:"base"`
	Name string `json:"name,omitempty"`
	Mods []Mod  `json:"mods,omitempty"`
}

// Mod is a modifier by its trade stat, with the roll asked of it. What a
// waystone adds up to ("Pack Size") is no stat but a filter of the trade
// site's: TotalPrefix and that filter's id.
type Mod struct {
	Stat string   `json:"stat"`
	Min  *float64 `json:"min,omitempty"`
	Max  *float64 `json:"max,omitempty"`
}

// TotalPrefix begins the Stat of a waystone's total ("filter.map_packsize").
const TotalPrefix = "filter."

// Search is a market search the author names.
type Search struct {
	Name  string `json:"name"`
	Query Query  `json:"query"`
}

// Query is a search as the market keeps it (trade.EvaluateRequest), without
// its league, language and seller names.
type Query struct {
	Name     string      `json:"name,omitempty"`
	BaseType string      `json:"baseType,omitempty"`
	Rarity   string      `json:"rarity,omitempty"`
	Status   string      `json:"status,omitempty"`
	Stats    []Stat      `json:"stats,omitempty"`
	Groups   []StatGroup `json:"groups,omitempty"`
	Filters  []Filter    `json:"filters,omitempty"`
	Sort     string      `json:"sort,omitempty"`
	SortDir  string      `json:"sortDir,omitempty"`
}

// Stat is a modifier searched for.
type Stat struct {
	ID       string   `json:"id"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Weight   *float64 `json:"weight,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
}

// StatGroup is a group of them ("and", "count" …).
type StatGroup struct {
	Type  string   `json:"type"`
	Min   *float64 `json:"min,omitempty"`
	Max   *float64 `json:"max,omitempty"`
	Stats []Stat   `json:"stats"`
}

// Filter is one of the trade site's other filters.
type Filter struct {
	Group  string   `json:"group"`
	ID     string   `json:"id"`
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
	Option string   `json:"option,omitempty"`
}

// Proof is a session of the author's loot log: what its maps brought and
// how long they took. Worth is in Exalted Orbs as priced while playing;
// DivineEx is a Divine Orb's price when it was shared.
type Proof struct {
	Start int64 `json:"start"` // Unix seconds
	Maps  int   `json:"maps"`
	// Read is how many of the maps ValueEx tells of (lootlog.Total.Read);
	// Seconds and CostEx are of all the maps.
	Read     int     `json:"read"`
	Seconds  int     `json:"seconds,omitempty"` // played, breaks left out (0: not known)
	ValueEx  float64 `json:"value_ex"`
	CostEx   float64 `json:"cost_ex,omitempty"` // 0: not told
	DivineEx float64 `json:"divine_ex,omitempty"`
	// Exp and Gold are what ExpMaps and GoldMaps of the maps brought: those
	// where they were read.
	Exp      int64  `json:"exp,omitempty"`
	ExpMaps  int    `json:"exp_maps,omitempty"`
	Gold     int64  `json:"gold,omitempty"`
	GoldMaps int    `json:"gold_maps,omitempty"`
	Drops    []Drop `json:"drops,omitempty"` // what was worth the most
}

// Drop is an item of the price list, how many came in and what one was worth.
type Drop struct {
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	EachEx float64 `json:"each_ex"`
}

// Meta is what the author writes about a farm.
type Meta struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

var (
	tagRE = regexp.MustCompile(`^[a-z][a-z-]{0,23}$`)
	// An item's name as the game writes it ("Freedom of Faith", "Kaom's
	// Heart", "Waystone (Tier 15)", "Maelström Staff").
	itemRE     = regexp.MustCompile(`^[\p{L}][\p{L}0-9'’(),:. -]{0,79}$`)
	waystoneRE = regexp.MustCompile(`^Waystone \(Tier [1-9][0-9]?\)$`)
	statRE     = regexp.MustCompile(`^[a-z]+\.[A-Za-z0-9_|]{1,80}$`)
	wordRE     = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
	optionRE   = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,60}$`)
	sortRE     = regexp.MustCompile(`^(?:[a-z0-9_]{1,40}|stat\.[a-z]+\.[A-Za-z0-9_|]{1,80})?$`)
	leagueRE   = regexp.MustCompile(`^(?:[\p{L}][\p{L}0-9'’(). -]{0,59})?$`)
)

var groupTypes = []string{"and", "not", "if", "count", "weight", "weight2", "skill"}

// Decode reads a document strictly: size-limited, no unknown fields, nothing
// after it, every value within its limits.
func Decode(data []byte) (Document, error) {
	if len(data) > MaxBytes {
		return Document{}, fmt.Errorf("document larger than %d bytes", MaxBytes)
	}
	var d Document
	if err := docrules.Decode(data, &d); err != nil {
		return Document{}, err
	}
	if d.Format != FormatVersion {
		return Document{}, fmt.Errorf("unsupported format %d", d.Format)
	}
	return d, d.validate()
}

// Encode writes the canonical form of d: what the server stores and serves
// is always re-encoded from the parsed values, never the bytes it received.
func Encode(d Document) ([]byte, error) {
	d.Format = FormatVersion
	if err := d.validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(d)
	if err == nil && len(data) > MaxBytes {
		err = fmt.Errorf("document larger than %d bytes", MaxBytes)
	}
	return data, err
}

// DecodeMeta reads a listing entry as strictly as Decode.
func DecodeMeta(data []byte) (Meta, error) {
	if len(data) > 16<<10 {
		return Meta{}, errors.New("meta too large")
	}
	var m Meta
	if err := docrules.Decode(data, &m); err != nil {
		return Meta{}, err
	}
	return m.Clean()
}

// Clean checks m and returns it trimmed, its tags without repeats.
func (m Meta) Clean() (Meta, error) {
	m.Name = strings.TrimSpace(m.Name)
	m.Description = strings.TrimSpace(strings.ReplaceAll(m.Description, "\r\n", "\n"))
	if m.Name == "" {
		return Meta{}, errors.New("name is empty")
	}
	if err := docrules.Text("name", m.Name, MaxNameLen); err != nil {
		return Meta{}, err
	}
	if err := docrules.Paragraphs("description", m.Description, MaxDescLen, MaxDescLines); err != nil {
		return Meta{}, err
	}
	tags := []string{}
	for _, tag := range m.Tags {
		if !tagRE.MatchString(tag) {
			return Meta{}, errors.New("bad tag")
		}
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 || len(tags) > MaxTags {
		return Meta{}, fmt.Errorf("1 to %d tags", MaxTags)
	}
	m.Tags = tags
	return m, nil
}

// Tells reports whether a farm says how it is done: in words or as items.
// A session alone is a number without a farm.
func Tells(m Meta, d Document) bool {
	return m.Description != "" || len(d.Tablets) > 0 || len(d.Waystones) > 0
}

func (d Document) validate() error {
	switch {
	case !docrules.ValidGame(d.Game):
		return errors.New("game is no version")
	case !leagueRE.MatchString(d.League):
		return errors.New("league is no league name")
	case len(d.Tablets) > MaxTablets:
		return fmt.Errorf("more than %d tablets", MaxTablets)
	case len(d.Waystones) > MaxWaystones:
		return fmt.Errorf("more than %d waystones", MaxWaystones)
	case len(d.Searches) > MaxSearches:
		return fmt.Errorf("more than %d searches", MaxSearches)
	case d.Filter != "" && !docrules.ValidID(d.Filter):
		return errors.New("filter is no profile id")
	}
	for i, t := range d.Tablets {
		if err := t.validate(IsTablet); err != nil {
			return fmt.Errorf("tablet %d: %w", i+1, err)
		}
	}
	for i, w := range d.Waystones {
		if err := w.validate(IsWaystone); err != nil {
			return fmt.Errorf("waystone %d: %w", i+1, err)
		}
	}
	for i, s := range d.Searches {
		if err := s.validate(); err != nil {
			return fmt.Errorf("search %d: %w", i+1, err)
		}
	}
	if d.Proof != nil {
		if err := d.Proof.validate(); err != nil {
			return fmt.Errorf("proof: %w", err)
		}
	}
	return nil
}

// IsTablet and IsWaystone tell what a base is by its name ("Breach Tablet",
// "Waystone (Tier 15)").
func IsTablet(base string) bool {
	return itemRE.MatchString(base) && strings.HasSuffix(base, " Tablet")
}

func IsWaystone(base string) bool { return waystoneRE.MatchString(base) }

func (t Item) validate(kind func(string) bool) error {
	if !kind(t.Base) {
		return errors.New("base is another item")
	}
	if t.Name != "" && !itemRE.MatchString(t.Name) {
		return errors.New("name is no item name")
	}
	if len(t.Mods) > MaxMods {
		return fmt.Errorf("more than %d modifiers", MaxMods)
	}
	for _, m := range t.Mods {
		if !statRE.MatchString(m.Stat) {
			return errors.New("bad modifier id")
		}
		if !numbers(m.Min, m.Max) {
			return errors.New("value out of range")
		}
	}
	return nil
}

func (s Search) validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return errors.New("name is empty")
	}
	if err := docrules.Text("name", s.Name, MaxNameLen); err != nil {
		return err
	}
	return s.Query.validate()
}

func (q Query) validate() error {
	for _, name := range []string{q.Name, q.BaseType} {
		if name != "" && !itemRE.MatchString(name) {
			return errors.New("bad item name")
		}
	}
	if !optionRE.MatchString(q.Rarity) || !optionRE.MatchString(q.Status) || !sortRE.MatchString(q.Sort) || !slices.Contains([]string{"", "asc", "desc"}, q.SortDir) {
		return errors.New("bad rarity, status or order")
	}
	stats := slices.Clone(q.Stats)
	for _, g := range q.Groups {
		if !slices.Contains(groupTypes, g.Type) || !numbers(g.Min, g.Max) {
			return errors.New("bad modifier group")
		}
		stats = append(stats, g.Stats...)
	}
	// The market sends the modifiers alone or in groups, and may do both.
	if len(stats) > 2*MaxStats || len(q.Groups) > MaxStats || len(q.Filters) > MaxFilters {
		return errors.New("search too large")
	}
	for _, s := range stats {
		if !statRE.MatchString(s.ID) || !numbers(s.Min, s.Max, s.Weight) {
			return errors.New("bad modifier")
		}
	}
	for _, f := range q.Filters {
		if !wordRE.MatchString(f.Group) || !wordRE.MatchString(f.ID) || !optionRE.MatchString(f.Option) || !numbers(f.Min, f.Max) {
			return errors.New("bad filter")
		}
	}
	return nil
}

func (p Proof) validate() error {
	switch {
	case p.Start < 0 || p.Start > 1<<40:
		return errors.New("start is no time")
	case p.Maps < 1 || p.Maps > MaxMaps:
		return errors.New("maps out of range")
	case p.Read < 1 || p.Read > p.Maps:
		return errors.New("read maps out of range")
	case p.Seconds < 0 || p.Seconds > 1e8:
		return errors.New("seconds out of range")
	case !docrules.Within(p.ValueEx, 0, MaxWorth) || !docrules.Within(p.CostEx, 0, MaxWorth) || !docrules.Within(p.DivineEx, 0, MaxWorth):
		return errors.New("worth out of range")
	case p.ExpMaps < 0 || p.ExpMaps > p.Maps || p.GoldMaps < 0 || p.GoldMaps > p.Maps:
		return errors.New("counted maps out of range")
	case !docrules.Within(float64(p.Exp), -MaxTotal, MaxTotal) || !docrules.Within(float64(p.Gold), -MaxTotal, MaxTotal):
		return errors.New("experience or gold out of range")
	case len(p.Drops) > MaxDrops:
		return fmt.Errorf("more than %d drops", MaxDrops)
	}
	for _, d := range p.Drops {
		if !itemRE.MatchString(d.Name) || d.Count < 1 || d.Count > 1e7 || !docrules.Within(d.EachEx, 0, MaxWorth) {
			return errors.New("bad drop")
		}
	}
	return nil
}

// numbers reports whether every value given is one a roll or a search has.
func numbers(list ...*float64) bool {
	for _, v := range list {
		if v != nil && !docrules.Within(*v, -1e6, 1e6) {
			return false
		}
	}
	return true
}
