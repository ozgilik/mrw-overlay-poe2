// Package itemart remembers where the trade site keeps the picture of each
// kind of item. The pictures are Grinding Gear Games' and are not part of the
// app: only their addresses are kept, and the page loads them from there. An
// address holds a signature, so it cannot be made up from the item's name; it
// is read off a listing, once per kind of item.
package itemart

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Host is where the pictures are; an address elsewhere is not kept.
const Host = "https://web.poecdn.com/"

// askAgainAfter is how long an item nobody listed is not asked for again.
const askAgainAfter = 7 * 24 * time.Hour

// Key names a kind of item: a unique by its name, any other by its base type.
// It is "" where neither is known.
func Key(unique bool, name, base string) string {
	switch {
	case unique && name != "":
		return "unique:" + name
	case !unique && base != "":
		return "base:" + base
	}
	return ""
}

type file struct {
	Pictures map[string]string    `json:"pictures"`
	Missing  map[string]time.Time `json:"missing,omitempty"`
}

// Store keeps the addresses in a file.
type Store struct {
	mu   sync.Mutex
	path string
	data file
}

// Open reads the store at path; one that is missing or broken starts empty.
func Open(path string) *Store {
	s := &Store{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &s.data)
	}
	if s.data.Pictures == nil {
		s.data.Pictures = map[string]string{}
	}
	if s.data.Missing == nil {
		s.data.Missing = map[string]time.Time{}
	}
	return s
}

// Picture is the address kept for key, "" when there is none.
func (s *Store) Picture(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Pictures[key]
}

// Wanted tells whether key should be asked for: no address is kept, and it
// was not found missing lately.
func (s *Store) Wanted(key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == "" || s.data.Pictures[key] != "" {
		return false
	}
	at, missing := s.data.Missing[key]
	return !missing || now.Sub(at) > askAgainAfter
}

// Learn keeps the addresses seen in listings, by key; it writes the file only
// when one is new or changed.
func (s *Store) Learn(seen map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for key, url := range seen {
		if key == "" || !strings.HasPrefix(url, Host) || s.data.Pictures[key] == url {
			continue
		}
		s.data.Pictures[key] = url
		delete(s.data.Missing, key)
		changed = true
	}
	if !changed {
		return nil
	}
	return s.save()
}

// Miss notes that nobody lists an item of key.
func (s *Store) Miss(key string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Missing[key] = now
	return s.save()
}

func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.data, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
