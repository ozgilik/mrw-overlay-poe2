package pob

import (
	"bytes"
	"encoding/json"
)

// The answers of bridge.lua, as the build window shows them. Numbers PoB has
// no value for are missing (zero); infinite ones arrive as ±1e300.

// Stat is one value of PoB's side panel.
type Stat struct {
	Stat  string  `json:"stat"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Fmt   string  `json:"fmt"`
	// Pc: the value is a fraction shown as a percentage.
	Pc    bool `json:"pc"`
	Lower bool `json:"lower"`
}

// Gem is one gem of a skill group; Known is false for a gem PoB does not have.
type Gem struct {
	Name    string `json:"name"`
	Level   int    `json:"level"`
	Quality int    `json:"quality"`
	Enabled bool   `json:"enabled"`
	Known   bool   `json:"known"`
	Support bool   `json:"support"`
}

// SkillGroup is one socket group; From names the item or passive that grants it.
type SkillGroup struct {
	Label      string   `json:"label,omitempty"`
	Slot       string   `json:"slot,omitempty"`
	Enabled    bool     `json:"enabled"`
	From       string   `json:"from,omitempty"`
	FullDPS    bool     `json:"fullDPS"`
	Gems       []Gem    `json:"gems"`
	Actives    []string `json:"actives"`
	MainActive int      `json:"mainActive"`
}

// GearSlot is an equipment slot: the item in it, or empty (Name "", no
// Item). Slot is PoB's label for it, Key its own name for the slot ("Ring 1",
// "Weapon 2 Swap").
type GearSlot struct {
	Slot      string    `json:"slot"`
	Key       string    `json:"key,omitempty"`
	Name      string    `json:"name,omitempty"`
	Rarity    string    `json:"rarity,omitempty"`
	WeaponSet int       `json:"weaponSet,omitempty"`
	ActiveSet bool      `json:"activeSet,omitempty"`
	Inactive  bool      `json:"inactive,omitempty"`
	Item      *ItemInfo `json:"item,omitempty"`
}

// Equipped names the item a page edit put into the build.
type Equipped struct {
	Slot string `json:"slot"`
	Name string `json:"name"`
}

// Build is the loaded build as PoB calculated it.
type Build struct {
	Ms          int          `json:"ms"`
	Class       string       `json:"class"`
	Ascendancy  string       `json:"ascendancy,omitempty"`
	Level       int          `json:"level"`
	TreeVersion string       `json:"treeVersion,omitempty"`
	MainSkill   string       `json:"mainSkill,omitempty"`
	MainGroup   int          `json:"mainGroup"`
	Groups      []SkillGroup `json:"groups"`
	Stats       []Stat       `json:"stats"`
	MinionStats []Stat       `json:"minionStats,omitempty"`
	Gear        []GearSlot   `json:"gear"`
	ItemCount   int          `json:"itemCount"`
	Check       numbers      `json:"check,omitempty"`
	Equipped    *Equipped    `json:"equipped,omitempty"`
	AddedGroups int          `json:"addedGroups,omitempty"`
	UnknownGems []string     `json:"unknownGems,omitempty"`
}

// StatChange is one value an item changes, by the rules of PoB's item tooltip.
type StatChange struct {
	Stat   string   `json:"stat"`
	Label  string   `json:"label"`
	Before float64  `json:"before"`
	After  float64  `json:"after"`
	Diff   float64  `json:"diff"`
	Good   bool     `json:"good"`
	Pct    *float64 `json:"pct,omitempty"`
	Fmt    string   `json:"fmt"`
	Pc     bool     `json:"pc"`
}

// Changes are the player's changed values, and the minion's for a minion skill.
type Changes struct {
	Player []StatChange `json:"player"`
	Minion []StatChange `json:"minion,omitempty"`
}

// SlotComparison is the item in one slot it fits, against what is there.
// A slot of a weapon set not in hand (OtherSet) is worked out as if that set
// were.
type SlotComparison struct {
	Slot      string    `json:"slot"`
	Label     string    `json:"label"`
	OtherSet  bool      `json:"otherSet,omitempty"`
	Replacing *GearSlot `json:"replacing,omitempty"`
	Diff      Changes   `json:"diff"`
}

// ItemLine is a modifier line as PoB read it; Unsupported lines are left out
// of the numbers.
type ItemLine struct {
	Kind        string `json:"kind"`
	Text        string `json:"text"`
	Unsupported bool   `json:"unsupported,omitempty"`
	Crafted     bool   `json:"crafted,omitempty"`
	Fractured   bool   `json:"fractured,omitempty"`
	Desecrated  bool   `json:"desecrated,omitempty"`
}

// Attributes are a requirement or what the character has.
type Attributes struct {
	Level int     `json:"level,omitempty"`
	Str   float64 `json:"str,omitempty"`
	Dex   float64 `json:"dex,omitempty"`
	Int   float64 `json:"int,omitempty"`
}

// Requirement is the item's requirement and the character's values.
type Requirement struct {
	Attributes
	Have Attributes `json:"have"`
}

// ItemProp is a number of the item itself: a defence, a weapon's damage a
// second. Fmt is as on a Stat, with a % where the value is one.
type ItemProp struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Fmt   string  `json:"fmt"`
}

// ItemInfo is the item as PoB read it.
type ItemInfo struct {
	Name      string      `json:"name"`
	Title     string      `json:"title,omitempty"`
	Base      string      `json:"base,omitempty"`
	Rarity    string      `json:"rarity,omitempty"`
	Type      string      `json:"type,omitempty"`
	SubType   string      `json:"subType,omitempty"`
	Quality   int         `json:"quality,omitempty"`
	Corrupted bool        `json:"corrupted,omitempty"`
	Lines     []ItemLine  `json:"lines"`
	Req       Requirement `json:"req"`
	Props     []ItemProp  `json:"props,omitempty"`
}

// Comparison is what an item would change, slot by slot.
type Comparison struct {
	Ms    int              `json:"ms"`
	Item  ItemInfo         `json:"item"`
	Slots []SlotComparison `json:"slots"`
}

// GemSpec is a gem typed by the player for a new skill group.
type GemSpec struct {
	Name  string `json:"name"`
	Level int    `json:"level,omitempty"`
}

// numbers reads a Lua table of numbers; Lua's JSON writes an empty one as [].
type numbers map[string]float64

func (n *numbers) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("[]")) {
		*n = nil
		return nil
	}
	var m map[string]float64
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*n = m
	return nil
}
