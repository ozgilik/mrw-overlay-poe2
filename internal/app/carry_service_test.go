package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/profileclient"
	"poe2filter/internal/publiccarry"
)

func carryCard() publiccarry.Listing {
	return publiccarry.Listing{ID: "abcdefgh", Author: "Carrier#1234", League: "Standard", Character: "Yumruk", Services: []publiccarry.Service{
		{ID: "sekhemas-4", Amount: 2.5, Currency: "divine"}, {ID: "xesht", Amount: 1, Currency: "exalted"}, {ID: "campaign", Currency: "vouch"}, {ID: "from-a-newer-app", Currency: "vouch"}}}
}

func TestWhisperToACarrier(t *testing.T) {
	l := carryCard()
	for service, want := range map[string]string{
		"sekhemas-4": "@Yumruk Hi! I'd like a carry: Trial of the Sekhemas (4th Ascendancy), for 2.5 Divine Orbs.",
		"xesht":      "@Yumruk Hi! I'd like a carry: Xesht, We That Are One, for 1 Exalted Orb.",
		"campaign":   "@Yumruk Hi! I'd like a carry: Full Campaign, for a vouch.",
	} {
		if got, err := carryLine(l, service); err != nil || got != want {
			t.Errorf("%s: %q %v", service, got, err)
		}
	}
	for _, service := range []string{"olroth", "from-a-newer-app", ""} {
		if got, err := carryLine(l, service); err == nil {
			t.Errorf("%s, which the card does not offer or the app does not know: %q", service, got)
		}
	}
	// A card that would make the line something else is not whispered to.
	for _, name := range []string{"Yumruk hello", "Yumruk\n/exit", "/exit", ""} {
		l.Character = name
		if got, err := carryLine(l, "xesht"); err == nil {
			t.Errorf("character %q: %q", name, got)
		}
	}
}

func TestCarryingWhileTheGameRuns(t *testing.T) {
	var said []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/seen") {
			body, _ := io.ReadAll(r.Body)
			said = append(said, strings.TrimSpace(string(body)))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"key":"` + strings.Repeat("a", 43) + `"}`))
	}))
	defer srv.Close()
	s := &AppService{profiles: profileclient.New(t.TempDir())}
	s.profiles.Base = srv.URL
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	at := func(min float64) time.Time { return start.Add(time.Duration(min * float64(time.Minute))) }

	s.carryTick(at(0), true)
	if len(said) != 0 {
		t.Fatal("told the server without being asked to")
	}
	if err := s.setCarrying(true, at(0)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		min     float64
		running bool
		said    int
		on      bool
	}{
		{0.5, true, 1, true},
		{4, true, 2, true},
		{5, true, 2, true},
		{9, false, 2, true}, // the game closed: nothing is said
		{12, true, 3, true}, // and came back
		{21, false, 3, true},
		{22.5, false, 4, false}, // closed for ten minutes since 12
		{30, true, 4, false},
	} {
		s.carryTick(at(c.min), c.running)
		if len(said) != c.said || s.carrying() != c.on {
			t.Errorf("minute %v: said %d (want %d), on %v (want %v)", c.min, len(said), c.said, s.carrying(), c.on)
		}
	}
	if want := `{"on":true} {"on":true} {"on":true} {"on":false}`; strings.Join(said, " ") != want {
		t.Errorf("%v", said)
	}
}
