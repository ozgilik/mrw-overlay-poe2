package app

import (
	"errors"

	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/profileclient"
	"poe2filter/internal/publiccraft"
)

// Crafts shared from the craft window (internal/publiccraft), on the same
// server as the public profiles and owned by the same install key.

// SharedCraft is a craft opened for reading. Document is its checked JSON,
// for the craft page to read (sharedoc.mjs).
type SharedCraft struct {
	Listing  publiccraft.Listing `json:"listing"`
	Document string              `json:"document"`
}

// CraftAccount is the PoE account a shared craft shows as its author ("" =
// not connected, and nothing can be shared).
func (s *AppService) CraftAccount() string { return s.session.AccountName() }

// GameVersion is the version of the game last started here ("1.0.0c"), read
// from its own log; "" when the app has not seen the game yet. The craft
// window keeps it with a shareable craft, so nobody types it.
func (s *AppService) GameVersion() string {
	path := s.speedrunLogPath()
	if path == "" {
		return ""
	}
	return overlay.GameVersion(path)
}

func craftErr(err error) error {
	if profileclient.IsCode(err, "craft_limit") {
		return errors.New(i18n.T("err.craftLimit"))
	}
	return serverErr(err)
}

// SharedCrafts returns one page of the shared crafts q finds.
func (s *AppService) SharedCrafts(q publiccraft.Query) ([]publiccraft.Listing, error) {
	ctx, cancel := s.profileCtx()
	defer cancel()
	list, err := s.profiles.SearchCrafts(ctx, q)
	return list, craftErr(err)
}

// OpenSharedCraft downloads a craft with its steps.
func (s *AppService) OpenSharedCraft(id string) (SharedCraft, error) {
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, doc, err := s.profiles.GetCraft(ctx, id)
	if err != nil {
		return SharedCraft{}, craftErr(err)
	}
	data, err := publiccraft.Encode(doc)
	return SharedCraft{Listing: l, Document: string(data)}, err
}

// ShareCraft shares a craft of the craft window, or updates the one it was
// shared as before (id). A craft that is gone from the server is shared anew.
func (s *AppService) ShareCraft(id string, meta publiccraft.Meta, document string) (publiccraft.Listing, error) {
	account := s.session.AccountName()
	if account == "" {
		return publiccraft.Listing{}, errors.New(i18n.T("err.publishNoAccount"))
	}
	doc, err := publiccraft.Decode([]byte(document))
	if err != nil {
		return publiccraft.Listing{}, err
	}
	ctx, cancel := s.profileCtx()
	defer cancel()
	l, err := s.profiles.PublishCraft(ctx, id, account, meta, doc)
	if id != "" && profileclient.IsCode(err, "not_found") {
		l, err = s.profiles.PublishCraft(ctx, "", account, meta, doc)
	}
	return l, craftErr(err)
}

// RemoveSharedCraft takes this install's own craft off the server.
func (s *AppService) RemoveSharedCraft(id string) error {
	ctx, cancel := s.profileCtx()
	defer cancel()
	if err := s.profiles.RemoveCraft(ctx, id); err != nil && !profileclient.IsCode(err, "not_found") {
		return craftErr(err)
	}
	return nil
}

// SaveSharedCraft puts a craft among the saved ones, or takes it off, and
// returns how many players saved it.
func (s *AppService) SaveSharedCraft(id string, on bool) (int, error) {
	ctx, cancel := s.profileCtx()
	defer cancel()
	n, err := s.profiles.SaveCraft(ctx, id, on)
	return n, craftErr(err)
}

// ReportSharedCraft flags a craft for moderation.
func (s *AppService) ReportSharedCraft(id, reason string) error {
	ctx, cancel := s.profileCtx()
	defer cancel()
	return craftErr(s.profiles.ReportCraft(ctx, id, reason, ""))
}
