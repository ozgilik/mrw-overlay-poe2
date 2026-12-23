// Package publiccarry is the shape of a carrier's card on the profile
// server: what a player carries others through and for what, and how the card
// looks. The app and the server use the same code, and the app still checks
// every card itself.
//
// Those carried give stars. Four or five of them are a vouch, and vouches
// open ways to make the card one's own. Whether a carrier can do it, and
// whether the other can pay, is between the two of them.
package publiccarry

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"poe2filter/internal/docrules"
)

// FormatVersion is the version of Document. A document of another version is
// refused rather than guessed at.
const FormatVersion = 1

// Limits of a card.
const (
	MaxBytes    = 8 << 10
	MaxServices = 12
	MaxAmount   = 10_000
	MaxNoteLen  = 80
	MaxStars    = 5
	// VouchStars is how many stars make a vouch.
	VouchStars = 4
)

// Document is a carrier's card as it is published.
type Document struct {
	Format    int       `json:"format"`
	League    string    `json:"league"`
	Character string    `json:"character"` // whom to whisper
	Services  []Service `json:"services"`
	Style     Style     `json:"style,omitzero"`
}

// Service is one of the things offered and its price; for Currency Vouch
// there is none.
type Service struct {
	ID       string  `json:"id"`
	Amount   float64 `json:"amount,omitempty"`
	Currency string  `json:"currency"`
}

// Vouch as a currency: carried for the stars alone.
const Vouch = "vouch"

// Currencies are what a carry can cost.
var Currencies = []string{"divine", "exalted", "chaos", Vouch}

// Style is how a card looks. Each part opens at a level of vouches.
type Style struct {
	Color string `json:"color,omitempty"` // of the name
	Note  string `json:"note,omitempty"`  // a line of the carrier's own
	Frame string `json:"frame,omitempty"`
	Title string `json:"title,omitempty"` // under the name
}

// Levels are the vouches each level takes. Level 1 opens the colour, 2 the
// note, 3 the frame and 4 the title.
var Levels = []int{5, 20, 50, 150}

// What a style can be; the app draws these, and leaves out others.
var (
	Colors = []string{"gold", "crimson", "azure", "emerald", "violet", "silver"}
	Frames = []string{"bronze", "runes", "ember", "frost", "royal"}
	Titles = []string{"trial-guide", "boss-slayer", "deathless", "swift", "veteran", "ascended"}
)

// Level is the level so many vouches make (0: none yet).
func Level(vouches int) int {
	level := 0
	for _, need := range Levels {
		if vouches >= need {
			level++
		}
	}
	return level
}

// At is what of the style a level opens.
func (s Style) At(level int) Style {
	if level < 1 {
		s.Color = ""
	}
	if level < 2 {
		s.Note = ""
	}
	if level < 3 {
		s.Frame = ""
	}
	if level < 4 {
		s.Title = ""
	}
	return s
}

var (
	slugRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	// A character's name: it stands in a line typed into the game's chat, so
	// nothing else may be in it.
	characterRE = regexp.MustCompile(`^[\p{L}\p{N}_]{2,30}$`)
	leagueRE    = regexp.MustCompile(`^[\p{L}][\p{L}0-9'’(). -]{0,59}$`)
	// Services are paid for in the game only (the game's terms, 7).
	moneyRE = regexp.MustCompile(`(?i)[$€£₺₽¥]|\b(?:usd|eur|gbp|usdt|btc|crypto|paypal|rmt|real money|cash)\b`)
)

// Decode reads a card strictly.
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

// Encode writes the canonical form of d.
func Encode(d Document) ([]byte, error) {
	d.Format = FormatVersion
	d.Style.Note = strings.TrimSpace(d.Style.Note)
	if err := d.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(d)
}

// ValidCharacter reports whether name can be a character's.
func ValidCharacter(name string) bool { return characterRE.MatchString(name) }

func (d Document) validate() error {
	switch {
	case !leagueRE.MatchString(d.League):
		return errors.New("league is no league name")
	case !ValidCharacter(d.Character):
		return errors.New("character is no name")
	case len(d.Services) == 0 || len(d.Services) > MaxServices:
		return fmt.Errorf("1 to %d services", MaxServices)
	}
	seen := map[string]bool{}
	for _, s := range d.Services {
		if !slugRE.MatchString(s.ID) || seen[s.ID] {
			return errors.New("bad service")
		}
		seen[s.ID] = true
		if !slices.Contains(Currencies, s.Currency) {
			return errors.New("unknown currency")
		}
		if s.Currency == Vouch && s.Amount != 0 ||
			s.Currency != Vouch && (!docrules.Within(s.Amount, 0.1, MaxAmount) || math.Abs(s.Amount*10-math.Round(s.Amount*10)) > 1e-6) {
			return errors.New("bad price")
		}
	}
	for _, id := range []string{d.Style.Color, d.Style.Frame, d.Style.Title} {
		if id != "" && !slugRE.MatchString(id) {
			return errors.New("bad style")
		}
	}
	if err := docrules.Text("note", d.Style.Note, MaxNoteLen); err != nil {
		return err
	}
	if moneyRE.MatchString(d.Style.Note) {
		return errors.New("note offers real money")
	}
	return nil
}

// Listing is a card as the server lists it.
type Listing struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"` // the PoE account
	League    string    `json:"league"`
	Character string    `json:"character"`
	Services  []Service `json:"services"`
	Style     Style     `json:"style,omitzero"`
	// Ratings is how many players gave stars, Stars their sum, and Vouches
	// how many gave VouchStars or more.
	Ratings int  `json:"ratings"`
	Stars   int  `json:"stars"`
	Vouches int  `json:"vouches"`
	Online  bool `json:"online"`
	// For the install asking: its own card, whether it whispered to this
	// carrier lately, and the stars it gave.
	Own       bool `json:"own,omitempty"`
	Contacted bool `json:"contacted,omitempty"`
	MyStars   int  `json:"my_stars,omitempty"`
	Hidden    bool `json:"hidden,omitempty"`
}

// Check refuses a listing that is no card.
func (l Listing) Check() error {
	if !docrules.ValidID(l.ID) || !docrules.ValidAuthor(l.Author) {
		return errors.New("bad id or author")
	}
	if l.Vouches < 0 || l.Ratings < l.Vouches || l.Stars < l.Ratings || l.Stars > l.Ratings*MaxStars || l.MyStars < 0 || l.MyStars > MaxStars {
		return errors.New("counts out of range")
	}
	return Document{League: l.League, Character: l.Character, Services: l.Services, Style: l.Style}.validate()
}

// Query is one search of the carriers.
type Query struct {
	League string `json:"league"`
	// Services finds cards that offer one of them; none finds all.
	Services []string `json:"services"`
	Online   bool     `json:"online"` // only those carrying now
	// Only is "" for all, "contacted" for those the asking install whispered
	// to lately.
	Only string `json:"only"`
	Page int    `json:"page"`
}

// PageSize is how many carriers one page of results has.
const PageSize = 30

// Check refuses a query out of its limits.
func (q Query) Check() error {
	switch {
	case q.League != "" && !leagueRE.MatchString(q.League):
		return errors.New("bad league")
	case len(q.Services) > maxOfKind || slices.ContainsFunc(q.Services, func(id string) bool { return !slugRE.MatchString(id) }):
		return errors.New("bad service")
	case q.Only != "" && q.Only != "contacted":
		return errors.New("unknown filter")
	case q.Page < 0 || q.Page > 1000:
		return errors.New("page out of range")
	}
	return nil
}
