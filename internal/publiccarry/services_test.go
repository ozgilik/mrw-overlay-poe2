package publiccarry

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheAppsOwnServices(t *testing.T) {
	list, err := ParseServices(embeddedJSON)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, k := range list.Kinds {
		kinds = append(kinds, k.ID)
		for _, lang := range []string{"en", "tr", "ru", "zh-Hant"} {
			if k.Name[lang] == "" {
				t.Errorf("%s has no name in %s", k.ID, lang)
			}
		}
		if len(k.Services) > MaxServices {
			t.Logf("%s: %d services, more than one card can offer", k.ID, len(k.Services))
		}
	}
	if !slices.Equal(kinds, []string{"ascendancy", "boss", "leveling", "leecher"}) {
		t.Errorf("%v", kinds)
	}
	if o, ok := LoadServices().Offer("sekhemas-4"); !ok || o.Name != "Trial of the Sekhemas (4th Ascendancy)" {
		t.Errorf("%+v %v", o, ok)
	}
	if _, ok := LoadServices().Offer("nothing"); ok {
		t.Error("found a service that is not there")
	}
}

const services = `{"version":1,"built":"2027-01-01T00:00:00Z","kinds":[{"id":"boss","name":{"en":"Boss Carry"},"services":[{"id":"new-boss","name":"The New Boss","local":{"tr":"Yeni Boss"}}]}]}`

func TestRefusesABrokenList(t *testing.T) {
	if _, err := ParseServices([]byte(services)); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{
		"another version":      {`"version":1`, `"version":2`},
		"no time":              {`2027-01-01T00:00:00Z`, `0001-01-01T00:00:00Z`},
		"no kinds":             {services[strings.Index(services, `[{"id":"boss"`):], `[]}`},
		"a kind of no service": {`[{"id":"new-boss","name":"The New Boss","local":{"tr":"Yeni Boss"}}]`, `[]`},
		"no English name":      {`"en":"Boss Carry"`, `"tr":"Boss"`},
		"a bad id":             {`"new-boss"`, `"New Boss"`},
		"a service twice":      {`"local":{"tr":"Yeni Boss"}}`, `"local":{}},{"id":"new-boss","name":"Again"}`},
		"a second chat line":   {`The New Boss`, `Boss\n/exit`},
		"a command":            {`The New Boss`, `/exit`},
		"a link":               {`The New Boss`, `see www.shop`},
		"a link in Turkish":    {`Yeni Boss`, `discord.gg/x`},
		"a long name":          {`The New Boss`, strings.Repeat("a", maxNameLen+1)},
	} {
		if !strings.Contains(services, c[0]) {
			t.Fatalf("%s: %q is not in the list", name, c[0])
		}
		if _, err := ParseServices([]byte(strings.Replace(services, c[0], c[1], 1))); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestADownloadedListTakesTheOwnOnesPlace(t *testing.T) {
	t.Cleanup(func() { UseServices(nil) })
	list, err := ParseServices([]byte(services))
	if err != nil {
		t.Fatal(err)
	}
	UseServices(list)
	if _, ok := LoadServices().Offer("new-boss"); !ok || !list.Built.After(ServicesBuilt()) || ServicesBuilt().Before(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Error("the downloaded list is not in use")
	}
	UseServices(nil)
	if _, ok := LoadServices().Offer("new-boss"); ok {
		t.Error("the app's own list is not back")
	}
}
