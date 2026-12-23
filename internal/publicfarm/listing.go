package publicfarm

import (
	"errors"

	"poe2filter/internal/docrules"
)

// Listing is a shared farm as the server lists it.
type Listing struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Meta
	Summary
	Saves     int   `json:"saves"`
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
	// For the install asking: whether it shared or saved the farm.
	Own    bool `json:"own,omitempty"`
	Saved  bool `json:"saved,omitempty"`
	Hidden bool `json:"hidden,omitempty"`
}

// Summary is what a listing takes from the document itself: the items
// without their modifiers, and the proof without its drops.
type Summary struct {
	Game      string `json:"game"`
	League    string `json:"league"`
	Tablets   []Item `json:"tablets"`
	Waystones []Item `json:"waystones,omitempty"`
	Searches  int    `json:"searches"`
	Filter    bool   `json:"filter"`
	Proof     *Proof `json:"proof,omitempty"`
}

// ListQuery is one search of the shared farms. Empty fields match everything.
type ListQuery struct {
	// Text is looked for in the name, the author, the description and the
	// tablets' and waystones' names.
	Text string `json:"text"`
	// Tags must all be on a farm.
	Tags []string `json:"tags"`
	// Proof leaves only those with a session.
	Proof bool `json:"proof"`
	// Only is "" for all farms, "saved" or "own" for the asking install's.
	Only string `json:"only"`
	// Game is the asking player's version of the game: farms of the same
	// patch come first. "" for none.
	Game string `json:"game"`
	Page int    `json:"page"`
}

// Limits of a query.
const (
	MaxQueryText = 60
	MaxQueryPage = 1000
	// PageSize is how many farms one page of results has.
	PageSize = 24
)

// Check refuses a query out of its limits.
func (q ListQuery) Check() error {
	if err := docrules.Plain("text", q.Text, MaxQueryText); err != nil {
		return err
	}
	if len(q.Tags) > MaxTags {
		return errors.New("query too large")
	}
	for _, tag := range q.Tags {
		if !tagRE.MatchString(tag) {
			return errors.New("bad tag")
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
	s := Summary{Game: d.Game, League: d.League, Tablets: []Item{}, Searches: len(d.Searches), Filter: d.Filter != ""}
	for _, t := range d.Tablets {
		s.Tablets = append(s.Tablets, Item{Base: t.Base, Name: t.Name})
	}
	for _, w := range d.Waystones {
		s.Waystones = append(s.Waystones, Item{Base: w.Base, Name: w.Name})
	}
	if d.Proof != nil {
		p := *d.Proof
		p.Drops = nil
		s.Proof = &p
	}
	return s
}

// Check refuses a listing that is no farm: the app asks it of everything the
// server sends, as Decode does of the documents.
func (l Listing) Check() error {
	if !docrules.ValidID(l.ID) || !docrules.ValidAuthor(l.Author) {
		return errors.New("bad id or author")
	}
	if _, err := l.Meta.Clean(); err != nil {
		return err
	}
	if l.Searches < 0 || l.Searches > MaxSearches || l.Saves < 0 {
		return errors.New("counts out of range")
	}
	return Document{Game: l.Game, League: l.League, Tablets: l.Tablets, Waystones: l.Waystones, Proof: l.Proof}.validate()
}
