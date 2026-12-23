package trade

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"poe2filter/internal/prices"
	"poe2filter/internal/useragent"
)

type itemsData struct {
	Result []struct {
		ID      string `json:"id"`
		Entries []struct {
			Type  string `json:"type"`
			Name  string `json:"name"`
			Flags *struct {
				Unique bool `json:"unique"`
			} `json:"flags"`
		} `json:"entries"`
	} `json:"result"`
}

// cachedData returns one of the trade API's static lists ("items", "static"),
// from its copy on disk while that is under a day old, else fetched and
// written there. A copy of any age stands in when the fetch fails.
func cachedData(ctx context.Context, cachePath, list string) ([]byte, error) {
	if fi, err := os.Stat(cachePath); err == nil && time.Since(fi.ModTime()) < 24*time.Hour {
		if raw, err := os.ReadFile(cachePath); err == nil {
			return raw, nil
		}
	}
	raw, err := fetchData(ctx, list)
	if err == nil {
		_ = prices.WriteFileAtomic(cachePath, raw)
		return raw, nil
	}
	if cached, cerr := os.ReadFile(cachePath); cerr == nil {
		return cached, nil // stale cache beats nothing
	}
	return nil, err
}

func fetchData(ctx context.Context, list string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/data/"+list, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", useragent.Value())
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

// EquipmentBaseTypes returns every non-unique armour and weapon base from the
// trade API's static item list, cached on disk for a day.
func EquipmentBaseTypes(ctx context.Context, cachePath string) ([]string, error) {
	raw, err := cachedData(ctx, cachePath, "items")
	if err != nil {
		return nil, fmt.Errorf("could not fetch the trade base list: %w", err)
	}

	var data itemsData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, group := range data.Result {
		if group.ID != "armour" && group.ID != "weapon" {
			continue
		}
		for _, e := range group.Entries {
			if e.Name != "" || (e.Flags != nil && e.Flags.Unique) {
				continue
			}
			if strings.HasPrefix(e.Type, "Runeforged ") || strings.HasPrefix(e.Type, "Runemastered ") {
				continue // unique-only variants, never dropped as normal items
			}
			if !seen[e.Type] {
				seen[e.Type] = true
				out = append(out, e.Type)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

type staticData struct {
	Result []struct {
		Entries []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"entries"`
	} `json:"result"`
}

// ExchangeNames returns the names of what the currency exchange trades, from
// the trade API's static list, cached on disk for a day. They are the game's
// own item names, so a priced item the base filter never names (a pinnacle
// key it matches by class, an omen newer than its last release) can still be
// named in a rule.
//
// Left out: the list's group headings, and names that end in a level or tier
// ("Uncut Skill Gem (Level 19)", "Waystone (Tier 15)"), which a rule tells
// apart by a condition and not by name.
func ExchangeNames(ctx context.Context, cachePath string) ([]string, error) {
	raw, err := cachedData(ctx, cachePath, "static")
	if err != nil {
		return nil, fmt.Errorf("could not fetch the exchange item list: %w", err)
	}
	var data staticData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, group := range data.Result {
		for _, e := range group.Entries {
			name := strings.TrimSpace(e.Text)
			if e.ID == "sep" || name == "" || strings.HasSuffix(name, ")") || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}
