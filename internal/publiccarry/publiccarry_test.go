package publiccarry

import (
	"bytes"
	"strings"
	"testing"
)

const card = `{"format":1,"league":"Conquerors of Wraeclast","character":"Çelik_Yumruk","services":[{"id":"sekhemas-4","amount":2.5,"currency":"divine"},
	{"id":"xesht","currency":"vouch"}],"style":{"color":"gold","note":"Fast and patient","frame":"runes","title":"veteran"}}`

func TestReadsACardAndWritesItTheSame(t *testing.T) {
	d, err := Decode([]byte(card))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if twice, _ := Encode(again); !bytes.Equal(out, twice) || again.Services[0].Amount != 2.5 || again.Character != "Çelik_Yumruk" {
		t.Errorf("%s", out)
	}
}

func TestRefusesWhatIsNoCard(t *testing.T) {
	for name, c := range map[string]struct{ old, new, want string }{
		"another format":         {`"format":1`, `"format":2`, "format"},
		"an unknown field":       {`"format":1`, `"format":1,"discord":"x"`, "unknown field"},
		"a second line":          {`Çelik_Yumruk`, `Name\n/exit`, "character"},
		"a line to someone else": {`Çelik_Yumruk`, `Name hello @Other`, "character"},
		"no name":                {`Çelik_Yumruk`, ``, "character"},
		"markup as league":       {`Conquerors of Wraeclast`, `<b>x</b>`, "league"},
		"another currency":       {`"divine"`, `"usd"`, "currency"},
		"no price":               {`"amount":2.5`, `"amount":0`, "price"},
		"a negative one":         {`"amount":2.5`, `"amount":-1`, "price"},
		"a huge one":             {`"amount":2.5`, `"amount":10001`, "price"},
		"hundredths":             {`"amount":2.5`, `"amount":2.55`, "price"},
		"a vouch with a price":   {`"id":"xesht",`, `"id":"xesht","amount":3,`, "price"},
		"a service twice":        {`"xesht"`, `"sekhemas-4"`, "service"},
		"text as service":        {`"xesht"`, `"Free gold"`, "service"},
		"a link in the note":     {`Fast and patient`, `discord.gg/abc`, "link"},
		"real money in the note": {`Fast and patient`, `10 USD`, "real money"},
		"a money sign":           {`Fast and patient`, `only 5€`, "real money"},
		"a long note":            {`Fast and patient`, strings.Repeat("a", MaxNoteLen+1), "longer"},
		"markup as frame":        {`"runes"`, `"<img>"`, "style"},
	} {
		if !strings.Contains(card, c.old) {
			t.Fatalf("%s: %q is not in the card", name, c.old)
		}
		_, err := Decode([]byte(strings.Replace(card, c.old, c.new, 1)))
		if err == nil {
			t.Errorf("%s was accepted", name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: refused for another reason: %v", name, err)
		}
	}
	if _, err := Encode(Document{League: "Standard", Character: "Name"}); err == nil {
		t.Error("a card that offers nothing was accepted")
	}
}

func TestVouchesOpenTheStyle(t *testing.T) {
	d, err := Decode([]byte(card))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		vouches, level int
		want           Style
	}{
		{4, 0, Style{}},
		{5, 1, Style{Color: "gold"}},
		{20, 2, Style{Color: "gold", Note: "Fast and patient"}},
		{149, 3, Style{Color: "gold", Note: "Fast and patient", Frame: "runes"}},
		{150, 4, d.Style},
	} {
		if level := Level(c.vouches); level != c.level || d.Style.At(level) != c.want {
			t.Errorf("%d vouches: level %d, %+v", c.vouches, level, d.Style.At(level))
		}
	}
}

func TestStylesAreOnesACardCanName(t *testing.T) {
	for _, list := range [][]string{Colors, Frames, Titles} {
		for _, id := range list {
			if !slugRE.MatchString(id) {
				t.Error(id)
			}
		}
	}
}

func TestListingCheck(t *testing.T) {
	d, _ := Decode([]byte(card))
	good := Listing{ID: "abcdefgh", Author: "Player#1234", League: d.League, Character: d.Character, Services: d.Services, Ratings: 3, Stars: 13, Vouches: 2}
	if err := good.Check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Listing){
		"more stars than can be": func(l *Listing) { l.Stars = 16 },
		"more vouches":           func(l *Listing) { l.Vouches = 4 },
		"a line as character":    func(l *Listing) { l.Character = "x\n/exit" },
		"no account":             func(l *Listing) { l.Author = "x" },
	} {
		l := good
		change(&l)
		if l.Check() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
