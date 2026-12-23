package publiccarry

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"poe2filter/internal/docrules"
)

// The services to choose from are data (services.json), so that a new boss or
// kind of carry needs no new version of the app: the game-data pack can carry
// a newer list (gamedata.CarryServices). A card names services by their ids;
// one that the list in use does not have is kept, and not shown.

//go:embed services.json
var embeddedJSON []byte

// ServicesVersion is the layout of the list this app reads.
const ServicesVersion = 1

// Limits of a list.
const (
	maxKinds    = 12
	maxOfKind   = 40
	maxNameLen  = 70
	maxLocalLen = 70
)

// Offer is one service. Name is in English, as it stands in the whisper;
// Local has its name in the app's other languages where that is another.
type Offer struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Local map[string]string `json:"local,omitempty"`
}

// Kind is a group of services, chosen before the service itself. Name is by
// language, English at least.
type Kind struct {
	ID       string            `json:"id"`
	Name     map[string]string `json:"name"`
	Services []Offer           `json:"services"`
}

// Services is the whole list.
type Services struct {
	Version int       `json:"version"`
	Built   time.Time `json:"built"`
	Kinds   []Kind    `json:"kinds"`
}

// A service's English name goes into a line of the game's chat: one line of
// ordinary letters, numbers and marks.
var offerRE = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ,.'’()+&:-]*$`)

// ParseServices reads a list and checks all of it.
func ParseServices(raw []byte) (*Services, error) {
	t := &Services{}
	if err := json.Unmarshal(raw, t); err != nil {
		return nil, err
	}
	switch {
	case t.Version != ServicesVersion:
		return nil, fmt.Errorf("list version %d, this app reads %d", t.Version, ServicesVersion)
	case t.Built.IsZero():
		return nil, errors.New("list has no build time")
	case len(t.Kinds) == 0 || len(t.Kinds) > maxKinds:
		return nil, fmt.Errorf("list has %d kinds", len(t.Kinds))
	}
	kinds, offers := map[string]bool{}, map[string]bool{}
	for _, k := range t.Kinds {
		if !slugRE.MatchString(k.ID) || kinds[k.ID] {
			return nil, fmt.Errorf("kind %q", k.ID)
		}
		kinds[k.ID] = true
		if strings.TrimSpace(k.Name["en"]) == "" {
			return nil, fmt.Errorf("%s: no English name", k.ID)
		}
		if err := checkNames(k.Name); err != nil {
			return nil, fmt.Errorf("%s: %w", k.ID, err)
		}
		if len(k.Services) == 0 || len(k.Services) > maxOfKind {
			return nil, fmt.Errorf("%s: %d services", k.ID, len(k.Services))
		}
		for _, o := range k.Services {
			if !slugRE.MatchString(o.ID) || offers[o.ID] {
				return nil, fmt.Errorf("%s: service %q", k.ID, o.ID)
			}
			offers[o.ID] = true
			if !offerRE.MatchString(o.Name) {
				return nil, fmt.Errorf("%s: name %q", o.ID, o.Name)
			}
			if err := docrules.Text("name", o.Name, maxNameLen); err != nil {
				return nil, fmt.Errorf("%s: %w", o.ID, err)
			}
			if err := checkNames(o.Local); err != nil {
				return nil, fmt.Errorf("%s: %w", o.ID, err)
			}
		}
	}
	return t, nil
}

func checkNames(names map[string]string) error {
	for lang, name := range names {
		if err := docrules.Text(lang, name, maxLocalLen); err != nil {
			return err
		}
	}
	return nil
}

var embedded = sync.OnceValue(func() *Services {
	t, err := ParseServices(embeddedJSON)
	if err != nil {
		// The tests read the built-in list; an empty one keeps the rest of the
		// app working should it ever be broken.
		return &Services{}
	}
	return t
})

var downloaded atomic.Pointer[Services]

// LoadServices returns the list in use.
func LoadServices() *Services {
	if t := downloaded.Load(); t != nil {
		return t
	}
	return embedded()
}

// ServicesBuilt is when the app's own list was made.
func ServicesBuilt() time.Time { return embedded().Built }

// UseServices puts a downloaded list in place; nil goes back to the app's own.
func UseServices(t *Services) { downloaded.Store(t) }

// Offer finds a service by its id.
func (t *Services) Offer(id string) (Offer, bool) {
	for _, k := range t.Kinds {
		for _, o := range k.Services {
			if o.ID == id {
				return o, true
			}
		}
	}
	return Offer{}, false
}
