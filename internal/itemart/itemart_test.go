package itemart

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "item_art.json")
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	s := Open(path)
	ring, sword := Key(false, "", "Gold Ring"), Key(true, "Benevolence", "Commander Sword")
	if ring == sword || Key(true, "", "Gold Ring") != "" || Key(false, "Doom Knot", "") != "" {
		t.Fatalf("keys %q %q", ring, sword)
	}
	if !s.Wanted(ring, now) || s.Wanted("", now) {
		t.Fatal("an unknown item is wanted, one without a key is not")
	}
	if err := s.Learn(map[string]string{ring: Host + "gen/image/a/b/GoldRing.png", sword: "https://example.com/x.png"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Miss(sword, now); err != nil {
		t.Fatal(err)
	}

	again := Open(path)
	if again.Picture(ring) == "" || again.Wanted(ring, now) {
		t.Fatal("the ring's picture was not kept")
	}
	if again.Picture(sword) != "" {
		t.Fatal("a picture from another host was kept")
	}
	if again.Wanted(sword, now.Add(time.Hour)) || !again.Wanted(sword, now.Add(8*24*time.Hour)) {
		t.Fatal("an item nobody lists is asked for again after a week, not before")
	}
	if err := again.Learn(map[string]string{sword: Host + "s.png"}); err != nil || again.Picture(sword) == "" {
		t.Fatalf("a listing seen later: %v", err)
	}
}
