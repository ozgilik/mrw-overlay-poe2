package app

import (
	"context"
	"errors"
	"log"
	"math"
	"strconv"
	"sync"
	"time"

	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/profileclient"
	"poe2filter/internal/publiccarry"
	"poe2filter/internal/speedrun"
)

// The carriers' board of the tracker window (internal/publiccarry), on the
// same server as the public profiles. A carrier has one card; it is listed as
// carrying while the player says so and the game runs.

const (
	// carrySayEvery is how often the server is told that the player is still
	// carrying; it takes a card for quiet after 12 minutes.
	carrySayEvery = 4 * time.Minute
	// carryGameGone is how long the game may be closed (a crash, a patch)
	// before the player is taken for done.
	carryGameGone = 10 * time.Minute
)

// carryState is whether the player is carrying now. It is not kept: after a
// restart of the app the player says so again.
type carryState struct {
	mu     sync.Mutex
	on     bool
	said   time.Time // when the server was last told
	inGame time.Time // when the game was last seen running
}

// CarryBoard is what the board offers to choose from.
type CarryBoard struct {
	Kinds      []publiccarry.Kind `json:"kinds"` // of services, each with its own
	Currencies []string           `json:"currencies"`
	Levels     []int              `json:"levels"` // vouches each level takes
	Colors     []string           `json:"colors"`
	Frames     []string           `json:"frames"`
	Titles     []string           `json:"titles"`
}

// CarryOptions lists the services, currencies and looks of a card.
func (s *AppService) CarryOptions() CarryBoard {
	return CarryBoard{publiccarry.LoadServices().Kinds, publiccarry.Currencies, publiccarry.Levels, publiccarry.Colors, publiccarry.Frames, publiccarry.Titles}
}

// OwnCarry is the player's side of the board: the account the card shows as
// its carrier ("" when not connected), the card when there is one, a
// character's name to begin with, and whether the player is carrying now.
type OwnCarry struct {
	Account   string               `json:"account"`
	Card      *publiccarry.Listing `json:"card"`
	Character string               `json:"character"`
	On        bool                 `json:"on"`
}

// MyCarry returns the player's side of the board. The server is asked only
// when this install has shared something before.
func (s *AppService) MyCarry() (OwnCarry, error) {
	out := OwnCarry{Account: s.session.AccountName(), Character: s.lastCharacter(), On: s.carrying()}
	if !s.profiles.HasInstall() {
		return out, nil
	}
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, err := s.profiles.OwnCarrier(ctx)
	if profileclient.IsCode(err, "not_found") {
		return out, nil
	}
	if err != nil {
		return out, serverErr(err)
	}
	out.Card = &l
	return out, nil
}

// lastCharacter is the character playing now as the speedrun's log knows it,
// else the one of its latest run ("" when it has seen none).
func (s *AppService) lastCharacter() string {
	name := ""
	s.speedrun.With(func(b *speedrun.Book) bool {
		if name = b.Slice.Char; name != "" {
			return false
		}
		var at time.Time
		for _, r := range b.Runs {
			if r.Char != "" && !r.LastAt().Before(at) {
				name, at = r.Char, r.LastAt()
			}
		}
		return false
	})
	if !publiccarry.ValidCharacter(name) {
		return ""
	}
	return name
}

// SaveCarry publishes the player's card, or changes it.
func (s *AppService) SaveCarry(d publiccarry.Document) (publiccarry.Listing, error) {
	account := s.session.AccountName()
	if account == "" {
		return publiccarry.Listing{}, errors.New(i18n.T("err.publishNoAccount"))
	}
	d.League = s.overlayClient.League()
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, err := s.profiles.PutCarrier(ctx, account, d)
	return l, serverErr(err)
}

// RemoveCarry takes the player's card down; the stars stay with the account.
func (s *AppService) RemoveCarry() error {
	s.carry.mu.Lock()
	s.carry.on = false
	s.carry.mu.Unlock()
	ctx, cancel := s.profileCtx()
	defer cancel()
	if err := s.profiles.RemoveCarrier(ctx); err != nil && !profileclient.IsCode(err, "not_found") {
		return serverErr(err)
	}
	return nil
}

func (s *AppService) carrying() bool {
	s.carry.mu.Lock()
	defer s.carry.mu.Unlock()
	return s.carry.on
}

// SetCarrying says that the player carries others now, or stopped.
func (s *AppService) SetCarrying(on bool) error {
	if on {
		if _, ok := overlay.GameClient(); !ok {
			return errors.New(i18n.T("err.carryNoGame"))
		}
	}
	return s.setCarrying(on, time.Now())
}

func (s *AppService) setCarrying(on bool, now time.Time) error {
	ctx, cancel := s.profileCtx()
	defer cancel()
	if err := s.profiles.SeeCarrier(ctx, on); err != nil {
		return serverErr(err)
	}
	s.carry.mu.Lock()
	defer s.carry.mu.Unlock()
	s.carry.on, s.carry.said, s.carry.inGame = on, now, now
	return nil
}

// carryLoop keeps the card listed while the player carries, and ends that
// once the game has been closed for a while.
func (s *AppService) carryLoop(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			_, running := overlay.GameClient()
			s.carryTick(now, running)
		}
	}
}

func (s *AppService) carryTick(now time.Time, running bool) {
	s.carry.mu.Lock()
	if running {
		s.carry.inGame = now
	}
	on, say := s.carry.on, now.Sub(s.carry.said) >= carrySayEvery
	gone := now.Sub(s.carry.inGame) >= carryGameGone
	s.carry.mu.Unlock()
	if !on || (!gone && !(running && say)) {
		return
	}
	if err := s.setCarrying(!gone, now); err != nil {
		log.Printf("carry: %v", err)
		if !gone {
			return // tried again at the next tick
		}
		// The card goes quiet by itself; here it is off either way.
		s.carry.mu.Lock()
		s.carry.on = false
		s.carry.mu.Unlock()
	}
	if gone && s.app != nil {
		s.app.Event.Emit("carrying", false)
	}
}

// Carriers returns one page of the board, in the player's league.
func (s *AppService) Carriers(q publiccarry.Query) ([]publiccarry.Listing, error) {
	q.League = s.overlayClient.League()
	ctx, cancel := s.profileCtx()
	defer cancel()
	list, err := s.profiles.SearchCarriers(ctx, q)
	return list, serverErr(err)
}

// How WhisperCarrier's line went out.
const (
	WhisperSent   = "sent"
	WhisperCopied = "copied" // the game is not open: it is on the clipboard
)

// WhisperCarrier writes one line to a carrier in the game, asking for a
// service of the card: one line for one press of the button.
func (s *AppService) WhisperCarrier(l publiccarry.Listing, service string) (string, error) {
	line, err := carryLine(l, service)
	if err != nil {
		return "", err
	}
	how := WhisperCopied
	if _, ok := overlay.FocusGame(); ok {
		s.sendChatCommand(line)
		how = WhisperSent
	} else if !s.app.Clipboard.SetText(line) {
		return "", errors.New(i18n.T("err.carryNoGame"))
	}
	// What lets the player give stars afterwards. The line is out already, so
	// a server that cannot be reached is no failure of the whisper.
	ctx, cancel := s.profileCtx()
	defer cancel()
	if err := s.profiles.ContactCarrier(ctx, l.ID); err != nil {
		log.Printf("carry: contact: %v", err)
	}
	return how, nil
}

// carryLine is the whisper asking l for a service. Every part of it is
// checked or ours, so the line can be nothing but a whisper to that
// character; it is in English, which players of every language read.
func carryLine(l publiccarry.Listing, service string) (string, error) {
	if err := l.Check(); err != nil {
		return "", err
	}
	offer, known := publiccarry.LoadServices().Offer(service)
	for _, sv := range l.Services {
		if known && sv.ID == service {
			return "@" + l.Character + " Hi! I'd like a carry: " + offer.Name + ", for " + carryPrice(sv) + ".", nil
		}
	}
	return "", errors.New("the card does not offer " + strconv.Quote(service))
}

var carryOrbs = map[string]string{"divine": "Divine Orb", "exalted": "Exalted Orb", "chaos": "Chaos Orb"}

func carryPrice(sv publiccarry.Service) string {
	orb := carryOrbs[sv.Currency]
	if orb == "" {
		return "a vouch"
	}
	amount := strconv.FormatFloat(math.Round(sv.Amount*10)/10, 'f', -1, 64)
	if amount != "1" {
		orb += "s"
	}
	return amount + " " + orb
}

// StarCarrier gives a carrier the player's stars.
func (s *AppService) StarCarrier(id string, stars int) (publiccarry.Listing, error) {
	account := s.session.AccountName()
	if account == "" {
		return publiccarry.Listing{}, errors.New(i18n.T("err.starsNoAccount"))
	}
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, err := s.profiles.StarCarrier(ctx, id, account, stars)
	if profileclient.IsCode(err, "no_contact") {
		return l, errors.New(i18n.T("err.starsNoContact"))
	}
	return l, serverErr(err)
}

// ReportCarrier flags a card for moderation.
func (s *AppService) ReportCarrier(id, reason string) error {
	ctx, cancel := s.profileCtx()
	defer cancel()
	return serverErr(s.profiles.ReportCarrier(ctx, id, reason, ""))
}
