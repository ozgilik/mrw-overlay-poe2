package trade

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExchangeNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trade_static.json")
	// A copy written just now is read as it is: nothing is fetched.
	raw := `{"result":[
		{"id":"Fragments","entries":[
			{"id":"sep","text":"Pinnacle Fragments"},
			{"id":"weathered-crisis-fragment","text":"Weathered Crisis Fragment","image":"/x.png"},
			{"id":"origin-core","text":" Origin Core "}]},
		{"id":"UncutGems","entries":[
			{"id":"uncut-skill-gem-19","text":"Uncut Skill Gem (Level 19)"}]},
		{"id":"Waystones","entries":[
			{"id":"waystone-15","text":"Waystone (Tier 15)"}]},
		{"id":"Expedition","entries":[
			{"id":"expedition-logbook","text":"Expedition Logbook"},
			{"id":"origin-core-again","text":"Origin Core"},
			{"id":"empty","text":""}]}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ExchangeNames(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Expedition Logbook", "Origin Core", "Weathered Crisis Fragment"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %q, want %q", got, want)
	}
}

func TestEquipmentBaseTypesFromCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trade_items.json")
	raw := `{"result":[
		{"id":"armour","entries":[
			{"type":"Silk Robe"},
			{"type":"Silk Robe","name":"Temporalis","flags":{"unique":true}},
			{"type":"Runeforged Silk Robe"}]},
		{"id":"weapon","entries":[{"type":"Anvil Maul"}]},
		{"id":"currency","entries":[{"type":"Chaos Orb"}]}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := EquipmentBaseTypes(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Anvil Maul", "Silk Robe"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("bases = %q, want %q", got, want)
	}
}
