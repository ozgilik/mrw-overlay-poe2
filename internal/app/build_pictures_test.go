package app

import (
	"path/filepath"
	"testing"

	"poe2filter/internal/itemart"
	"poe2filter/internal/pob"
	"poe2filter/internal/trade"
)

func gearItem(key, rarity, title, base string) pob.GearSlot {
	return pob.GearSlot{Slot: key, Key: key, Name: title + ", " + base, Item: &pob.ItemInfo{Title: title, Base: base, Rarity: rarity}}
}

// Each kind of item is looked up once, whatever the listings already told
// aside, and its picture shows in every slot that holds one.
func TestBuildPictures(t *testing.T) {
	s := &AppService{itemArt: itemart.Open(filepath.Join(t.TempDir(), "item_art.json"))}
	gear := []pob.GearSlot{
		gearItem("Ring 1", "RARE", "Plague Knuckle", "Gold Ring"),
		gearItem("Ring 2", "RARE", "Brimstone Turn", "Gold Ring"),
		gearItem("Weapon 1", "UNIQUE", "Benevolence", "Commander Sword"),
		gearItem("Belt", "RARE", "Doom Lash", "Mail Belt"),
		{Slot: "Amulet", Key: "Amulet"},
	}
	s.buildPics.gear = gear
	if got := s.wantedPictures(gear); len(got) != 3 {
		t.Fatalf("%d kinds to look up, want 3", len(got))
	}
	listing := func(rarity, name, base, icon string) trade.EvaluatedListing {
		return trade.EvaluatedListing{Item: trade.EvaluatedItem{Rarity: rarity, Name: name, BaseType: base, Icon: icon}}
	}
	s.learnPictures([]trade.EvaluatedListing{
		listing("Rare", "Any Name", "Gold Ring", itemart.Host+"ring.png"),
		listing("Unique", "Benevolence", "Commander Sword", itemart.Host+"benevolence.png"),
		listing("Rare", "Any Name", "Not A Base", itemart.Host+"x.png"),
	}, "")
	s.learnPictures([]trade.EvaluatedListing{listing("Rare", "", "Mail Belt", itemart.Host+"belt.png")}, "de")
	got := s.BuildPictures()
	if len(got) != 3 || got["Ring 1"] != got["Ring 2"] || got["Ring 1"] == "" || got["Weapon 1"] != itemart.Host+"benevolence.png" {
		t.Fatalf("pictures %v", got)
	}
	// The other language's listing says nothing: the belt is still to be found.
	if left := s.wantedPictures(gear); len(left) != 1 || left[0].Base != "Mail Belt" {
		t.Fatalf("left to look up: %+v", left)
	}
}
