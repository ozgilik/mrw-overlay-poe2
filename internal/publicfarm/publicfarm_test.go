package publicfarm

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"poe2filter/internal/docrules"
)

const farm = `{"format":1,"game":"1.0.0c","league":"Conquerors of Wraeclast",
	"tablets":[{"base":"Breach Tablet","mods":[{"stat":"explicit.stat_1210760818","min":10}]},
		{"base":"Ritual Tablet","name":"Freedom of Faith"}],
	"waystones":[{"base":"Waystone (Tier 15)","mods":[{"stat":"filter.map_packsize","min":30}]}],
	"searches":[{"name":"Juiced waystones","query":{"baseType":"Waystone (Tier 15)","rarity":"rare","status":"securable",
		"groups":[{"type":"count","min":1,"stats":[{"id":"explicit.stat_2017682521","min":5}]}],
		"filters":[{"group":"map_filters","id":"map_bonus","min":30}],"sort":"price","sortDir":"asc"}}],
	"filter":"abcdefgh",
	"proof":{"start":1766480000,"maps":24,"read":24,"seconds":7200,"value_ex":480.5,"cost_ex":60,"divine_ex":30,"exp":120000000,"exp_maps":20,
		"drops":[{"name":"Divine Orb","count":2,"each_ex":30}]}}`

func TestReadsAFarmAndWritesItTheSame(t *testing.T) {
	d, err := Decode([]byte(farm))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Tablets) != 2 || *d.Tablets[0].Mods[0].Min != 10 || d.Proof.Maps != 24 || d.Searches[0].Query.Groups[0].Stats[0].ID != "explicit.stat_2017682521" {
		t.Fatalf("%+v", d)
	}
	out, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if twice, _ := Encode(again); !bytes.Equal(out, twice) {
		t.Error("encoding is not stable")
	}
	s := Summarize(d)
	if len(s.Tablets) != 2 || len(s.Waystones) != 1 || s.Waystones[0].Mods != nil || s.Tablets[0].Mods != nil || s.Searches != 1 || !s.Filter || s.Proof.Drops != nil || s.Proof.ValueEx != 480.5 {
		t.Errorf("summary: %+v", s)
	}
	if d.Proof.Drops == nil {
		t.Error("the summary took the document's drops away")
	}
	l := Listing{ID: "abcdefgh", Author: "Player#1234", Meta: Meta{Name: "Breach", Tags: []string{"breach"}}, Summary: s}
	if err := l.Check(); err != nil {
		t.Error(err)
	}
}

func TestRefusesWhatIsNoFarm(t *testing.T) {
	for name, c := range map[string]struct{ old, new, want string }{
		"another format":       {`"format":1`, `"format":2`, "unsupported format"},
		"an unknown field":     {`"format":1`, `"format":1,"url":"x"`, "unknown field"},
		"a modifier's text":    {`"min":10`, `"min":10,"text":"Buy my carry"`, "unknown field"},
		"a seller's name":      {`"min":30`, `"min":30,"input":"Seller#1234"`, "unknown field"},
		"a league in a search": {`"rarity":"rare"`, `"rarity":"rare","league":"Standard"`, "unknown field"},
		"text as game":         {`"1.0.0c"`, `"latest"`, "game"},
		"markup as league":     {`"Conquerors of Wraeclast"`, `"<b>x</b>"`, "league"},
		"another base":         {`"Breach Tablet"`, `"Stellar Amulet"`, "another item"},
		"a waystone as tablet": {`"Breach Tablet"`, `"Waystone (Tier 15)"`, "another item"},
		"a tablet as waystone": {`"base":"Waystone (Tier 15)"`, `"base":"Breach Tablet"`, "another item"},
		"no waystone tier":     {`"base":"Waystone (Tier 15)"`, `"base":"Waystone (Tier 0)"`, "another item"},
		"markup as base":       {`"Breach Tablet"`, `"<i> Tablet"`, "another item"},
		"markup as unique":     {`"Freedom of Faith"`, `"<img src=x>"`, "item name"},
		"text as modifier":     {`explicit.stat_1210760818`, `Pack Size`, "modifier"},
		"a huge roll":          {`"min":10`, `"min":1e9`, "value"},
		"a link as search":     {`Juiced waystones`, `see example.com/x`, "link"},
		"a search unnamed":     {`Juiced waystones`, ` `, "name is empty"},
		"an unknown group":     {`"count"`, `"any"`, "group"},
		"text as filter":       {`"map_bonus"`, `"Map Bonus!"`, "filter"},
		"an address to sort":   {`"sort":"price"`, `"sort":"http://x"`, "order"},
		"a path as profile":    {`"abcdefgh"`, `"../admin"`, "filter"},
		"no maps":              {`"maps":24`, `"maps":0`, "maps"},
		"none of them read":    {`"read":24`, `"read":0`, "read maps"},
		"more read maps":       {`"read":24`, `"read":25`, "read maps"},
		"more counted maps":    {`"exp_maps":20`, `"exp_maps":25`, "counted"},
		"a negative worth":     {`480.5`, `-1`, "worth"},
		"a time before 1970":   {`1766480000`, `-5`, "start"},
		"markup as drop":       {`"Divine Orb"`, `"<script>"`, "drop"},
		"no drops counted":     {`"count":2`, `"count":0`, "drop"},
	} {
		if !strings.Contains(farm, c.old) {
			t.Fatalf("%s: %q is not in the document", name, c.old)
		}
		_, err := Decode([]byte(strings.Replace(farm, c.old, c.new, 1)))
		if err == nil {
			t.Errorf("%s was accepted", name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: refused for another reason: %v", name, err)
		}
	}
	if _, err := Decode(append([]byte(farm), bytes.Repeat([]byte(" "), MaxBytes)...)); err == nil {
		t.Error("a document past MaxBytes was read")
	}
}

func TestLimitsHowMuchAFarmHolds(t *testing.T) {
	d, err := Decode([]byte(farm))
	if err != nil {
		t.Fatal(err)
	}
	tablet, search := d.Tablets[0], d.Searches[0]
	for name, change := range map[string]func(*Document){
		"tablets": func(d *Document) { d.Tablets = repeat(tablet, MaxTablets+1) },
		"modifiers": func(d *Document) {
			d.Tablets = []Item{{Base: "Breach Tablet", Mods: repeat(tablet.Mods[0], MaxMods+1)}}
		},
		"searches": func(d *Document) { d.Searches = repeat(search, MaxSearches+1) },
		"stats": func(d *Document) {
			d.Searches = []Search{{Name: "x", Query: Query{Stats: repeat(Stat{ID: "explicit.stat_1"}, 2*MaxStats+1)}}}
		},
		"drops": func(d *Document) { d.Proof.Drops = repeat(Drop{Name: "Divine Orb", Count: 1}, MaxDrops+1) },
	} {
		full, _ := Decode([]byte(farm))
		change(&full)
		if _, err := Encode(full); err == nil {
			t.Errorf("too many %s were accepted", name)
		}
	}
}

func repeat[T any](v T, n int) []T {
	list := make([]T, n)
	for i := range list {
		list[i] = v
	}
	return list
}

func TestMeta(t *testing.T) {
	m, err := DecodeMeta([]byte(`{"name":" Breach 6-mod ","description":"Two towers.\r\n\r\nThen the boss.","tags":["breach","boss","breach"]}`))
	if err != nil || m.Name != "Breach 6-mod" || m.Description != "Two towers.\n\nThen the boss." || strings.Join(m.Tags, " ") != "breach boss" {
		t.Fatalf("%+v %v", m, err)
	}
	for _, bad := range []string{
		`{"name":"","description":"x","tags":["breach"]}`,
		`{"name":"x","description":"x","tags":[]}`,
		`{"name":"x","description":"x","tags":["a","b","c","d","e","f"]}`,
		`{"name":"x","description":"x","tags":["Free Carry"]}`,
		`{"name":"x","description":"one\nsee discord.gg/abc","tags":["breach"]}`,
		`{"name":"one\ntwo","description":"x","tags":["breach"]}`,
		`{"name":"x","description":"a\tb","tags":["breach"]}`,
		`{"name":"x","description":"` + strings.Repeat(`\n`, MaxDescLines) + `x","tags":["breach"],"more":1}`,
		`{"name":"x","description":"x` + strings.Repeat(`\n`, MaxDescLines) + `x","tags":["breach"]}`,
		`{"name":"x","description":"` + strings.Repeat(`a`, MaxDescLen+1) + `","tags":["breach"]}`,
	} {
		if _, err := DecodeMeta([]byte(bad)); err == nil {
			t.Errorf("accepted %.80s", bad)
		}
	}
	if _, err := (Meta{Name: "x", Tags: Tags[:MaxTags]}).Clean(); err != nil {
		t.Error(err)
	}
}

func TestAFarmSaysHowItIsDone(t *testing.T) {
	d, _ := Decode([]byte(farm))
	proof := Document{Proof: d.Proof}
	if Tells(Meta{Name: "x"}, proof) {
		t.Error("a session alone passed for a farm")
	}
	if !Tells(Meta{Name: "x", Description: "Run breaches."}, Document{}) || !Tells(Meta{Name: "x"}, Document{Tablets: d.Tablets}) || !Tells(Meta{Name: "x"}, Document{Waystones: d.Waystones}) {
		t.Error("words, tablets or waystones alone are a farm")
	}
}

// The pages refuse an address before sending: by the same expression.
func TestPagesKnowTheSameLinks(t *testing.T) {
	js := regexp.MustCompile(`const linkRE = /(.+)/i;?`)
	want := ""
	for _, path := range []string{"../../frontend/public/craft/sharedoc.mjs", "../../frontend/src/lib/farmShare.ts"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		found := js.FindSubmatch(data)
		if found == nil {
			t.Fatalf("%s has no linkRE", path)
		}
		expr := strings.ReplaceAll(string(found[1]), `\/`, `/`)
		if want == "" {
			want = expr
		}
		if expr != want {
			t.Errorf("%s: %s", path, expr)
		}
	}
	for text, ok := range map[string]bool{"see example.com": false, "www.x": false, "http://a": false, "Exalt.Good odds": true, "2.5 div": true} {
		if (docrules.Text("text", text, 100) == nil) != ok {
			t.Errorf("%q", text)
		}
		if regexp.MustCompile(`(?i)`+want).MatchString(text) == ok {
			t.Errorf("%q: the pages see it otherwise", text)
		}
	}
}
