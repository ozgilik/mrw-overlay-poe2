package app

import (
	"os"
	"testing"

	"poe2filter/internal/overlay"
)

// The copied item's rune reaches the labels: "+2 to Level of all Projectile
// Skills" on gloves is a modifier of Kolr's Hunt only.
func TestWellLabelsOfASocketedRune(t *testing.T) {
	s := &AppService{frontendFS: os.DirFS("../../frontend/public")}
	panel := overlay.WellPanel{Options: []overlay.WellOption{
		{Text: "+2 TO LEVEL OF ALL PROJECTILE SKILLS"}, {Text: "+110 TO MAXIMUM LIFE"}, {Text: "+38% TO FIRE RESISTANCE"}}}
	s.rememberItem(&overlay.Item{Class: "Gloves", Raw: "Item Class: Gloves\nRarity: Rare\n--------\nCan roll Marksman modifiers (rune)\n"})
	view := s.wellView(panel, nil)
	if view.Message != "" || view.WellSpan || len(view.Well) != 3 {
		t.Fatalf("view = %+v", view)
	}
	for i, tier := range []int{1, 3, 2} {
		if o := view.Well[i]; !o.Found || o.TierLo != tier || o.TierHi != tier {
			t.Errorf("option %d = %+v, want T%d", i, o, tier)
		}
	}
}
