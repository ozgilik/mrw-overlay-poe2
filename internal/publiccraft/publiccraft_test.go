package publiccraft

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// samples are documents the craft page wrote (see
// frontend/scripts/craft-share-doc.test.mjs, which keeps them up to date with
// what the page can write).
func samples(t *testing.T) []json.RawMessage {
	t.Helper()
	data, err := os.ReadFile("testdata/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no samples")
	}
	return list
}

func TestTakesWhatTheCraftPageWrites(t *testing.T) {
	for i, raw := range samples(t) {
		d, err := Decode(raw)
		if err != nil {
			t.Fatalf("sample %d: %v", i, err)
		}
		out, err := Encode(d)
		if err != nil {
			t.Fatalf("sample %d: %v", i, err)
		}
		// Nothing is lost or added on the way through.
		var before, after any
		if json.Unmarshal(raw, &before) != nil || json.Unmarshal(out, &after) != nil {
			t.Fatal("not JSON")
		}
		if !reflect.DeepEqual(before, after) {
			t.Errorf("sample %d changed on the way through", i)
		}
		// The canonical form is stable.
		again, err := Decode(out)
		if err != nil {
			t.Fatal(err)
		}
		if twice, _ := Encode(again); !bytes.Equal(out, twice) {
			t.Errorf("sample %d: encoding is not stable", i)
		}
	}
}

const small = `{"format":1,"game":"1.0.0c","data":"2026-12-23T09:15:01Z","page":"Wands","base":"Dueling Wand",
	"start":{"ilvl":82,"quality":0,"sockets":0},"attempt":1,"base_cost":2.5,
	"steps":[{"use":[{"id":"transmute","n":1}],"note":"any prefix","item":{"rarity":"Magic",
	"mods":[{"id":"abc123","pool":"normal","side":"Prefix","tier":1,"values":[55]}]}}]}`

func TestRefusesWhatIsNoCraft(t *testing.T) {
	if _, err := Decode([]byte(small)); err != nil {
		t.Fatalf("the good document: %v", err)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"another format":     {`"format":1`, `"format":2`, "unsupported format"},
		"an unknown field":   {`"attempt":1`, `"attempt":1,"script":"x"`, "unknown field"},
		"one deep inside":    {`"tier":1`, `"tier":1,"text":"<b>x</b>"`, "unknown field"},
		"data after it":      {`]}`, `]} {}`, ""},
		"no steps":           {small[strings.Index(small, `"steps"`):], `"steps":[]}`, "no steps"},
		"markup as base":     {`"Dueling Wand"`, `"<img src=x>"`, "base"},
		"a path as page":     {`"Wands"`, `"../../config"`, "page"},
		"text as game":       {`"1.0.0c"`, `"latest"`, "game"},
		"a time as game":     {`"1.0.0c"`, `"2026-12-23"`, "game"},
		"text as data":       {`"2026-12-23T09:15:01Z"`, `"hello"`, "data"},
		"a currency text":    {`"transmute"`, `"Buy at my shop"`, "currency"},
		"no amount":          {`"n":1`, `"n":0`, "amount"},
		"a huge amount":      {`"n":1`, `"n":100001`, "amount"},
		"a fraction of one":  {`"n":1`, `"n":1.5`, ""},
		"an unknown op":      {`"use":[{`, `"op":"undo","use":[{`, "unknown op"},
		"nothing used":       {`"use":[{"id":"transmute","n":1}],`, ``, "nothing was used"},
		"a link in a note":   {`any prefix`, `see example.com/x`, "link"},
		"a server in a note": {`any prefix`, `discord.gg/abc`, "link"},
		"a line break":       {`any prefix`, `one\ntwo`, "control"},
		"a long note":        {`any prefix`, strings.Repeat("a", MaxNoteLen+1), "longer"},
		"a unique":           {`"Magic"`, `"Unique"`, "rarity"},
		"markup as modifier": {`"abc123"`, `"<script>"`, "id"},
		"text as pool":       {`"normal"`, `"Normal Pool"`, "pool"},
		"another side":       {`"Prefix"`, `"Top"`, "side"},
		"a huge value":       {`[55]`, `[1e9]`, "value"},
		"many values":        {`[55]`, `[1,2,3,4,5,6,7,8,9]`, "values"},
		"item level 0":       {`"ilvl":82`, `"ilvl":0`, "ilvl"},
		"a negative cost":    {`2.5`, `-1`, "base_cost"},
		"no attempt":         {`"attempt":1`, `"attempt":0`, "attempt"},
		"a mark in a mark": {`"tier":1`,
			`"forgemark":{"mark":"upgrade","was":{"id":"a","pool":"normal","side":"Prefix","forgemark":{"mark":"upgrade"}}}`, "forgemark"},
		"an unknown mark": {`"tier":1`, `"forgemark":{"mark":"free"}`, "forgemark"},
	} {
		if !strings.Contains(small, c.old) {
			t.Fatalf("%s: %q is not in the document", name, c.old)
		}
		_, err := Decode([]byte(strings.Replace(small, c.old, c.new, 1)))
		if err == nil {
			t.Errorf("%s was accepted", name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: refused for another reason: %v", name, err)
		}
	}
	if _, err := Decode([]byte(strings.Replace(small, "any prefix", "bad \xff text", 1))); err == nil {
		t.Error("text that is not UTF-8 was accepted")
	}
}

func TestLimitsTheSizeOfACraft(t *testing.T) {
	d, err := Decode([]byte(small))
	if err != nil {
		t.Fatal(err)
	}
	step := d.Steps[0]
	d.Steps = nil
	for range MaxSteps {
		d.Steps = append(d.Steps, step)
	}
	if _, err := Encode(d); err != nil {
		t.Fatalf("%d steps: %v", MaxSteps, err)
	}
	d.Steps = append(d.Steps, step)
	if _, err := Encode(d); err == nil {
		t.Error("one step too many was accepted")
	}
	if _, err := Decode(append([]byte(small), bytes.Repeat([]byte(" "), MaxBytes)...)); err == nil {
		t.Error("a document past MaxBytes was read")
	}
}

func TestMeta(t *testing.T) {
	m, err := DecodeMeta([]byte(`{"name":"  +5 spell wand ","description":"T1 'more' first."}`))
	if err != nil || m.Name != "+5 spell wand" {
		t.Fatalf("%+v %v", m, err)
	}
	for _, bad := range []string{
		`{"name":" ","description":""}`,
		`{"name":"x","description":"","tags":[]}`,
		`{"name":"` + strings.Repeat("a", MaxNameLen+1) + `","description":""}`,
		`{"name":"x","description":"https://example.org"}`,
		`{"name":"carry at www.shop","description":""}`,
	} {
		if _, err := DecodeMeta([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	// Ordinary writing is no link.
	for _, good := range []string{"Annul, then Exalt.Good odds", "T1.5 is fine", "2.5 div base"} {
		if _, err := (Meta{Name: good}).Clean(); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
}
