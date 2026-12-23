//go:build windows

package pob

import (
	"os"
	"strings"
	"testing"
)

// Path of Building 0.27 moved the campaign's rewards from its options to the
// passive tree. A code made before that keeps them: the sample is one, and
// these are its numbers with an option turned off and another chosen.
func TestOldCodeKeepsQuestRewards(t *testing.T) {
	m := New(engineOptions(t))
	defer m.Close()
	code, err := os.ReadFile("testdata/stormweaver.txt")
	if err != nil {
		t.Fatal(err)
	}
	old, err := DecodeBuild(string(code))
	if err != nil {
		t.Fatal(err)
	}
	load := func(xml string) map[string]float64 {
		t.Helper()
		v, err := m.Load(xml)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for _, s := range v.Build.Stats {
			out[s.Stat] = s.Value
		}
		return out
	}
	expect := func(name string, got map[string]float64, want map[string]float64) {
		t.Helper()
		for stat, w := range want {
			if got[stat] != w {
				t.Errorf("%s: %s is %v, want %v", name, stat, got[stat], w)
			}
		}
	}
	all := map[string]float64{"Spirit": 100, "Life": 998, "Mana": 389, "FireResist": -20, "ColdResist": -50, "LightningResist": -50}
	expect("as saved", load(old), all)

	const set = `<ConfigSet id="1"`
	i := strings.Index(old, set)
	if i < 0 {
		t.Fatal("no ConfigSet in the sample")
	}
	i += strings.Index(old[i:], ">") + 1
	changed := old[:i] + `
<Input boolean="false" name="questAct 1FreythornKing In The Mists"/>
<Input name="questAct 4Halls Of The DeadTasalio's Test" string="+5% to Cold Resistance"/>` + old[i:]
	expect("one off, one chosen", load(changed), map[string]float64{"Spirit": 70, "Life": 998, "ColdResist": -45, "LightningResist": -50})

	// A code PoB wrote since then says itself which rewards it has. The one the
	// engine saves after an edit is such a code, and loading it changes nothing.
	load(old)
	if _, err := m.Equip(betterWand, "Weapon 1"); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	saved := m.xml
	m.mu.Unlock()
	if !strings.Contains(saved, `name="Charm 4"`) || strings.Count(saved, `title="Quest rewards"`) != 1 {
		t.Fatalf("the edited build's code: %d reward groups", strings.Count(saved, `title="Quest rewards"`))
	}
	expect("saved again", load(saved), map[string]float64{"Spirit": 100, "Life": 998, "FireResist": -20, "ColdResist": -50})
	bare := strings.Replace(saved, `title="Quest rewards" enabled="true"`, `title="Quest rewards" enabled="false"`, 1)
	if bare == saved {
		bare = strings.Replace(saved, `enabled="true" title="Quest rewards"`, `enabled="false" title="Quest rewards"`, 1)
	}
	if bare == saved {
		t.Fatal("no reward group to turn off")
	}
	expect("a new code without them", load(bare), map[string]float64{"Spirit": 0, "ColdResist": -60})
}
