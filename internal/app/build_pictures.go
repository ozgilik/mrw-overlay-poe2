package app

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/itemart"
	"poe2filter/internal/pob"
	"poe2filter/internal/trade"
)

// The pictures of the build's equipment (Alt+B). Their addresses come from
// trade listings: those the player's own searches bring, and for a kind of
// item never seen, one search of its own, once. The searches leave most of
// the quota to the player (pictureShare) and stop at the first refusal.

const (
	// pictureShare is how much of what we may use of the trade site's quota
	// these searches use at most.
	pictureShare = 0.5
	pictureWait  = 2 * time.Second
)

type buildPictures struct {
	mu   sync.Mutex
	gear []pob.GearSlot
	busy bool
}

func pictureKey(it *pob.ItemInfo) string {
	if it == nil {
		return ""
	}
	return itemart.Key(isUnique(it.Rarity), it.Title, it.Base)
}

func isUnique(rarity string) bool {
	return strings.EqualFold(rarity, "unique") || strings.EqualFold(rarity, "relic")
}

// BuildPictures are the addresses of the equipment's pictures by slot (a
// GearSlot's Key); a slot without one yet is left out.
func (s *AppService) BuildPictures() map[string]string {
	s.buildPics.mu.Lock()
	gear := s.buildPics.gear
	s.buildPics.mu.Unlock()
	out := map[string]string{}
	for _, g := range gear {
		if url := s.itemArt.Picture(pictureKey(g.Item)); url != "" {
			out[g.Key] = url
		}
	}
	return out
}

// buildShown takes the equipment of a build the page is about to show, and
// has the pictures it lacks looked up.
func (s *AppService) buildShown(v *pob.View) {
	s.buildPics.mu.Lock()
	defer s.buildPics.mu.Unlock()
	s.buildPics.gear = nil
	if v == nil {
		return
	}
	s.buildPics.gear = v.Build.Gear
	if !s.buildPics.busy && len(s.wantedPictures(v.Build.Gear)) > 0 {
		s.buildPics.busy = true
		go s.findPictures()
	}
}

// wantedPictures are the items of gear to look up, one for each kind.
func (s *AppService) wantedPictures(gear []pob.GearSlot) []*pob.ItemInfo {
	var out []*pob.ItemInfo
	seen := map[string]bool{}
	for _, g := range gear {
		key := pictureKey(g.Item)
		if !seen[key] && s.itemArt.Wanted(key, time.Now()) {
			out = append(out, g.Item)
		}
		seen[key] = true
	}
	return out
}

// findPictures looks the missing pictures up one by one until the build on
// the page has them all, or the trade site turns a search away.
func (s *AppService) findPictures() {
	for {
		s.buildPics.mu.Lock()
		wanted := s.wantedPictures(s.buildPics.gear)
		if len(wanted) == 0 {
			s.buildPics.busy = false
			s.buildPics.mu.Unlock()
			return
		}
		s.buildPics.mu.Unlock()
		if !s.overlayClient.Search.Spare(pictureShare) {
			time.Sleep(pictureWait)
			continue
		}
		if err := s.findPicture(wanted[0]); err != nil {
			log.Printf("build: item pictures: %v", err)
			s.buildPics.mu.Lock()
			s.buildPics.busy = false
			s.buildPics.mu.Unlock()
			return
		}
		if s.app != nil {
			tell("build-pictures", s.BuildPictures(), s.buildWindow)
		}
	}
}

// findPicture looks one item's picture up. An item the trade site does not
// know, or nobody lists, is noted; an error means no more should be asked now.
func (s *AppService) findPicture(it *pob.ItemInfo) error {
	key, name := pictureKey(it), ""
	if isUnique(it.Rarity) {
		name = it.Title
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	url, err := s.overlayClient.Picture(ctx, name, it.Base)
	var refused *trade.APIError
	if err != nil && !(errors.As(err, &refused) && refused.Status == 400) {
		return err
	}
	if url == "" {
		return s.itemArt.Miss(key, time.Now())
	}
	if err := s.itemArt.Learn(map[string]string{key: url}); err != nil {
		return err
	}
	if s.itemArt.Picture(key) == "" { // not from where the pictures are
		return s.itemArt.Miss(key, time.Now())
	}
	return nil
}

// learnPictures keeps the pictures of listings the player's searches brought.
// Listings in another game language name their items in it, and are left out.
func (s *AppService) learnPictures(listings []trade.EvaluatedListing, lang string) {
	if lang != "" || s.itemArt == nil {
		return
	}
	seen := map[string]string{}
	for _, l := range listings {
		unique := isUnique(l.Item.Rarity)
		if unique || trade.EnglishBase(l.Item.BaseType) {
			seen[itemart.Key(unique, l.Item.Name, l.Item.BaseType)] = l.Item.Icon
		}
	}
	if err := s.itemArt.Learn(seen); err != nil {
		log.Printf("item pictures: %v", err)
	}
}
