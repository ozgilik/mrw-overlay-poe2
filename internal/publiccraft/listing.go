package publiccraft

import (
	"errors"

	"poe2filter/internal/docrules"
)

// Listing is a shared craft as the server lists it: enough to show its item
// and price its currency without the steps.
type Listing struct {
	ID          string `json:"id"`
	Author      string `json:"author"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Summary
	Saves     int   `json:"saves"`
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
	// For the install asking: whether it shared or saved the craft.
	Own    bool `json:"own,omitempty"`
	Saved  bool `json:"saved,omitempty"`
	Hidden bool `json:"hidden,omitempty"`
}

// Summary is what a listing takes from the document itself.
type Summary struct {
	Game      string   `json:"game"`
	Page      string   `json:"page"`
	Base      string   `json:"base"`
	ItemLevel int      `json:"ilvl"`
	Attempt   int      `json:"attempt"`
	BaseCost  *float64 `json:"base_cost,omitempty"`
	Steps     int      `json:"steps"`
	Use       []Use    `json:"use"`  // every currency of the craft, added up
	Item      Item     `json:"item"` // after the last step
}

// Query is one search of the shared crafts. Empty fields match everything.
type Query struct {
	// Text is looked for in the name, the author and the base; Mods are
	// modifier ids the app found for the same text, of which the finished
	// item has to have one. A craft matches by either.
	Text string   `json:"text"`
	Mods []string `json:"mods"`
	// Pages are the data pages of the item class.
	Pages []string `json:"pages"`
	// Only is "" for all crafts, "saved" or "own" for the asking install's.
	Only string `json:"only"`
	// Game is the asking player's version of the game: crafts of the same
	// patch come first. "" for none.
	Game string `json:"game"`
	Page int    `json:"page"`
}

// Limits of a query.
const (
	MaxQueryText  = 60
	MaxQueryMods  = 3000
	MaxQueryPages = 20
	MaxQueryPage  = 1000
	// PageSize is how many crafts one page of results has.
	PageSize = 24
)

// Check refuses a query out of its limits.
func (q Query) Check() error {
	if err := docrules.Plain("text", q.Text, MaxQueryText); err != nil {
		return err
	}
	if len(q.Mods) > MaxQueryMods || len(q.Pages) > MaxQueryPages {
		return errors.New("query too large")
	}
	for _, id := range q.Mods {
		if !modRE.MatchString(id) {
			return errors.New("bad modifier id")
		}
	}
	for _, p := range q.Pages {
		if !pageRE.MatchString(p) {
			return errors.New("bad page")
		}
	}
	if q.Only != "" && q.Only != "saved" && q.Only != "own" {
		return errors.New("unknown filter")
	}
	if !docrules.ValidGame(q.Game) {
		return errors.New("bad game version")
	}
	if q.Page < 0 || q.Page > MaxQueryPage {
		return errors.New("page out of range")
	}
	return nil
}

// Summarize takes the listing's part out of a document.
func Summarize(d Document) Summary {
	s := Summary{Game: d.Game, Page: d.Page, Base: d.Base, ItemLevel: d.Start.ItemLevel, Attempt: d.Attempt, BaseCost: d.BaseCost, Steps: len(d.Steps), Use: []Use{}}
	at := map[string]int{}
	for _, step := range d.Steps {
		for _, u := range step.Use {
			i, ok := at[u.ID]
			if !ok {
				i = len(s.Use)
				at[u.ID] = i
				s.Use = append(s.Use, Use{ID: u.ID})
			}
			s.Use[i].N += u.N
		}
	}
	if len(d.Steps) > 0 {
		s.Item = d.Steps[len(d.Steps)-1].Item
	}
	return s
}

// Check refuses a listing that is no craft: the app asks it of everything the
// server sends, as Decode does of the documents.
func (l Listing) Check() error {
	if !docrules.ValidID(l.ID) || !docrules.ValidAuthor(l.Author) {
		return errors.New("bad id or author")
	}
	if _, err := (Meta{Name: l.Name, Description: l.Description}).Clean(); err != nil {
		return err
	}
	// The summary obeys the document's rules: seen as a craft of one step.
	d := Document{Format: FormatVersion, Game: l.Game, Page: l.Page, Base: l.Base, Start: Start{ItemLevel: l.ItemLevel}, Attempt: l.Attempt, BaseCost: l.BaseCost,
		Steps: []Step{{Op: "simulate", Item: l.Item}}}
	if err := d.validate(); err != nil {
		return err
	}
	if l.Steps < 1 || l.Steps > MaxSteps || l.Saves < 0 || len(l.Use) > MaxSteps*MaxUses {
		return errors.New("counts out of range")
	}
	for _, u := range l.Use {
		if !useRE.MatchString(u.ID) || u.N < 1 || u.N > MaxAmount*MaxSteps {
			return errors.New("bad use")
		}
	}
	return nil
}
