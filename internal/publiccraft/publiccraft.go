// Package publiccraft is the shape of a craft shared through the profile
// server: the base it started from and, step by step, what was used and the
// item after it. The craft page writes and reads the same format
// (frontend/public/craft/sharedoc.mjs). The app and the server use the same
// code, so a document the server stores is exactly one the app accepts, and
// the app still checks every download itself.
//
// A document carries ids, numbers and three texts of the author's own (name,
// description, a note per step). Whether an id names a real currency or
// modifier is for the reader's craft data to say, which knows more of them
// with every game version; the package only sees to it that it looks like one.
package publiccraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"poe2filter/internal/docrules"
)

// FormatVersion is the version of Document. A document of another version is
// refused rather than guessed at.
const FormatVersion = 1

// Limits of a document. MaxBytes bounds what is read at all; the rest bound
// what a valid document may hold.
const (
	MaxBytes    = 512 << 10
	MaxNameLen  = 40
	MaxDescLen  = 300
	MaxNoteLen  = 200
	MaxSteps    = 1000
	MaxUses     = 8       // currencies of one step: an orb and its omens
	MaxAmount   = 100_000 // of one currency in one step (a simulated run)
	MaxMods     = 12
	MaxValues   = 8
	MaxSockets  = 6
	MaxAttempt  = 100_000
	MaxBaseCost = 1_000_000 // Divine Orbs
)

// Document is what is published and downloaded.
type Document struct {
	Format   int      `json:"format"`
	Game     string   `json:"game"` // the game's version when it was crafted ("1.0.0c", "" when not known)
	Data     string   `json:"data"` // when the author's craft data was built
	Page     string   `json:"page"` // the data page of the item class ("Gloves_str")
	Base     string   `json:"base"`
	Start    Start    `json:"start"`
	Attempt  int      `json:"attempt"`
	BaseCost *float64 `json:"base_cost,omitempty"` // Divine Orbs, when given
	Steps    []Step   `json:"steps"`
}

// Start is the empty base before the first step.
type Start struct {
	ItemLevel int `json:"ilvl"`
	Quality   int `json:"quality"`
	Sockets   int `json:"sockets"`
}

// Step is one step: what was used (or, for a step of the game that takes no
// currency, which one it was) and the item after it.
type Step struct {
	Op   string `json:"op,omitempty"`
	Use  []Use  `json:"use,omitempty"`
	Note string `json:"note,omitempty"`
	Item Item   `json:"item"`
}

// Use is a currency and how many of it.
type Use struct {
	ID string `json:"id"`
	N  int    `json:"n"`
}

// Item is the item after a step; what stays the same for the whole craft is
// in the Document.
type Item struct {
	Rarity     string    `json:"rarity"`
	Quality    int       `json:"quality,omitempty"`
	Sockets    int       `json:"sockets,omitempty"`
	Runes      []string  `json:"runes,omitempty"` // one per socket, "" for none that matters
	Catalyst   *Catalyst `json:"catalyst,omitempty"`
	Corrupted  bool      `json:"corrupted,omitempty"`
	Sanctified bool      `json:"sanctified,omitempty"`
	Enchant    *Mod      `json:"enchant,omitempty"`
	Reveal     *Reveal   `json:"reveal,omitempty"`
	Mods       []Mod     `json:"mods,omitempty"`
}

// Catalyst is a ring's or an amulet's quality.
type Catalyst struct {
	ID      string `json:"id"`
	Quality int    `json:"quality"`
}

// Reveal is the options open at the Well of Souls.
type Reveal struct {
	Choices  []Mod `json:"choices"`
	Echo     bool  `json:"echo,omitempty"`
	Rerolled bool  `json:"rerolled,omitempty"`
}

// Mod is a modifier by its id in the craft data, with its rolls and marks.
type Mod struct {
	ID         string     `json:"id"`
	Pool       string     `json:"pool"`
	Side       string     `json:"side"`
	Tier       int        `json:"tier,omitempty"`
	Values     []float64  `json:"values,omitempty"`
	Level      int        `json:"level,omitempty"` // a fixed skill level, which has no roll
	Desecrated bool       `json:"desecrated,omitempty"`
	Fractured  bool       `json:"fractured,omitempty"`
	Crafted    bool       `json:"crafted,omitempty"`
	Unrevealed bool       `json:"unrevealed,omitempty"`
	Forged     bool       `json:"forged,omitempty"`
	Forgemark  *Forgemark `json:"forgemark,omitempty"`
}

// Forgemark is an unfinished modifier waiting for the Reforging Bench; Was is
// the one an Upgrading Forgemark raises.
type Forgemark struct {
	Mark    string `json:"mark"`
	Minimum int    `json:"minimum,omitempty"`
	Vial    string `json:"vial,omitempty"`
	Was     *Mod   `json:"was,omitempty"`
}

// Meta is the author's description of a craft in the listing.
type Meta struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

var (
	pageRE = regexp.MustCompile(`^[A-Za-z][A-Za-z_-]{0,39}$`)
	baseRE = regexp.MustCompile(`^[\p{L}][\p{L}' -]{0,59}$`)
	dataRE = regexp.MustCompile(`^[0-9TZ:.+-]{0,40}$`)
	// Currencies, omens and runes ("greater-orb-of-transmutation").
	useRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)
	// Modifiers: a hash, a game id ("game:BeltFlaskChargeGeneration1",
	// "DamageTakenGainedAsLife4_") or one of the page's own.
	modRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_.-]{0,119}$`)
	poolRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
)

var (
	ops = set("reveal", "reveal-pick", "reveal-reroll", "reforge", "rune", "socket", "quality", "simulate",
		"vaal-nothing", "vaal-reroll", "vaal-scale", "vaal-remove", "vaal-extra", "vaal-quality", "vaal-socket", "vaal-enchant")
	rarities = set("Normal", "Magic", "Rare")
	marks    = set("forgemark", "greater", "perfect", "upgrade", "bloodmark")
)

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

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
	if err := d.validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}

// Encode writes the canonical form of d: what the server stores and serves
// is always re-encoded from the parsed values, never the bytes it received.
func Encode(d Document) ([]byte, error) {
	d.Format = FormatVersion
	if err := d.validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("document larger than %d bytes", MaxBytes)
	}
	return data, nil
}

// DecodeMeta reads a listing entry as strictly as Decode.
func DecodeMeta(data []byte) (Meta, error) {
	if len(data) > 4<<10 {
		return Meta{}, errors.New("meta too large")
	}
	var m Meta
	if err := docrules.Decode(data, &m); err != nil {
		return Meta{}, err
	}
	return m.Clean()
}

// Clean checks m and returns it trimmed.
func (m Meta) Clean() (Meta, error) {
	m.Name, m.Description = strings.TrimSpace(m.Name), strings.TrimSpace(m.Description)
	if m.Name == "" {
		return Meta{}, errors.New("name is empty")
	}
	if err := docrules.Text("name", m.Name, MaxNameLen); err != nil {
		return Meta{}, err
	}
	if err := docrules.Text("description", m.Description, MaxDescLen); err != nil {
		return Meta{}, err
	}
	return m, nil
}

func (d Document) validate() error {
	switch {
	case !docrules.ValidGame(d.Game):
		return errors.New("game is no version")
	case !dataRE.MatchString(d.Data):
		return errors.New("data is no time")
	case !pageRE.MatchString(d.Page):
		return errors.New("page is no item class")
	case !baseRE.MatchString(d.Base):
		return errors.New("base is no item name")
	case d.BaseCost != nil && !docrules.Within(*d.BaseCost, 0, MaxBaseCost):
		return errors.New("base_cost out of range")
	case len(d.Steps) == 0:
		return errors.New("no steps")
	case len(d.Steps) > MaxSteps:
		return fmt.Errorf("more than %d steps", MaxSteps)
	}
	if err := checkInts(
		num{"ilvl", d.Start.ItemLevel, 1, 100}, num{"quality", d.Start.Quality, 0, 100},
		num{"sockets", d.Start.Sockets, 0, MaxSockets}, num{"attempt", d.Attempt, 1, MaxAttempt},
	); err != nil {
		return err
	}
	for i, s := range d.Steps {
		if err := s.validate(); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	return nil
}

func (s Step) validate() error {
	if s.Op != "" && !ops[s.Op] {
		return fmt.Errorf("unknown op %.40q", s.Op)
	}
	if s.Op == "" && len(s.Use) == 0 {
		return errors.New("nothing was used")
	}
	if len(s.Use) > MaxUses {
		return fmt.Errorf("more than %d currencies", MaxUses)
	}
	for _, u := range s.Use {
		if !useRE.MatchString(u.ID) {
			return errors.New("use names no currency")
		}
		if u.N < 1 || u.N > MaxAmount {
			return errors.New("amount out of range")
		}
	}
	if err := docrules.Text("note", s.Note, MaxNoteLen); err != nil {
		return err
	}
	return s.Item.validate()
}

func (it Item) validate() error {
	if !rarities[it.Rarity] {
		return errors.New("unknown rarity")
	}
	if err := checkInts(num{"quality", it.Quality, 0, 100}, num{"sockets", it.Sockets, 0, MaxSockets}); err != nil {
		return err
	}
	if len(it.Runes) > MaxSockets {
		return errors.New("more runes than sockets")
	}
	for _, r := range it.Runes {
		if r != "" && !useRE.MatchString(r) {
			return errors.New("runes name no rune")
		}
	}
	if c := it.Catalyst; c != nil {
		if !useRE.MatchString(c.ID) || c.Quality < 0 || c.Quality > 100 {
			return errors.New("bad catalyst")
		}
	}
	if it.Enchant != nil {
		if err := it.Enchant.validate(false); err != nil {
			return fmt.Errorf("enchant: %w", err)
		}
	}
	if it.Reveal != nil {
		if len(it.Reveal.Choices) > MaxMods {
			return errors.New("too many options")
		}
		for _, m := range it.Reveal.Choices {
			if err := m.validate(false); err != nil {
				return fmt.Errorf("option: %w", err)
			}
		}
	}
	if len(it.Mods) > MaxMods {
		return fmt.Errorf("more than %d modifiers", MaxMods)
	}
	for _, m := range it.Mods {
		if err := m.validate(true); err != nil {
			return fmt.Errorf("modifier: %w", err)
		}
	}
	return nil
}

// validate checks a modifier; mark tells whether it may be a Forgemark. The
// modifier inside one never is, so documents cannot nest any deeper.
func (m Mod) validate(mark bool) error {
	switch {
	case !modRE.MatchString(m.ID):
		return errors.New("bad id")
	case !poolRE.MatchString(m.Pool):
		return errors.New("bad pool")
	case m.Side != "Prefix" && m.Side != "Suffix" && m.Side != "Enchant":
		return errors.New("bad side")
	case len(m.Values) > MaxValues:
		return errors.New("too many values")
	}
	if err := checkInts(num{"tier", m.Tier, 0, 100}, num{"level", m.Level, 0, 100}); err != nil {
		return err
	}
	for _, v := range m.Values {
		if !docrules.Within(v, -1e6, 1e6) {
			return errors.New("value out of range")
		}
	}
	f := m.Forgemark
	if f == nil {
		return nil
	}
	if !mark || !marks[f.Mark] || f.Minimum < 0 || f.Minimum > 100 || (f.Vial != "" && !useRE.MatchString(f.Vial)) {
		return errors.New("bad forgemark")
	}
	if f.Was != nil {
		return f.Was.validate(false)
	}
	return nil
}

type num struct {
	name        string
	v, min, max int
}

func checkInts(list ...num) error {
	for _, n := range list {
		if n.v < n.min || n.v > n.max {
			return fmt.Errorf("%s out of range", n.name)
		}
	}
	return nil
}
