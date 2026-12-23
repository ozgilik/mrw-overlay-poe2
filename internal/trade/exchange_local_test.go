package trade

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

// TestExchangeNamesAreGameBases checks a real exchange list against the
// game's own base item table: every name ExchangeNames returns must be a base
// type the game knows, since a rule that names anything else makes the game
// refuse the filter. It needs files that are not in the repository:
// TRADE_STATIC (a trade_static.json) and GAME_BASES (the game's
// BaseItemTypes table as JSON, rows with a "Name").
func TestExchangeNamesAreGameBases(t *testing.T) {
	static, table := os.Getenv("TRADE_STATIC"), os.Getenv("GAME_BASES")
	if static == "" || table == "" {
		t.Skip("TRADE_STATIC and GAME_BASES are not set")
	}
	// Read through a copy so the list's age never starts a download.
	raw, err := os.ReadFile(static)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := t.TempDir() + "/trade_static.json"
	if err := os.WriteFile(copyPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	names, err := ExchangeNames(context.Background(), copyPath)
	if err != nil {
		t.Fatal(err)
	}
	rawTable, err := os.ReadFile(table)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Name string `json:"Name"`
	}
	if err := json.Unmarshal(rawTable, &rows); err != nil {
		t.Fatal(err)
	}
	game := map[string]bool{}
	for _, r := range rows {
		game[r.Name] = true
	}
	if len(names) < 300 {
		t.Fatalf("only %d names read from %s", len(names), static)
	}
	var unknown []string
	for _, n := range names {
		if !game[n] {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) > 0 {
		t.Fatalf("%d of %d exchange names are not base types of the game: %q", len(unknown), len(names), unknown)
	}
	t.Logf("%d exchange names, all base types of the game", len(names))
}
