package profileclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"poe2filter/internal/publiccraft"
)

// maybeAuthed sends the install key when there is one, so the server can mark
// this install's own and saved crafts; reading alone never asks for a key.
func (c *Client) maybeAuthed(ctx context.Context, method, path string, body, out any) error {
	if c.HasInstall() {
		return c.authed(ctx, method, path, body, out)
	}
	return c.call(ctx, method, path, "", body, out)
}

// SearchCrafts returns one page of shared crafts, most saved first. Anything
// the server sends that is no craft is left out.
func (c *Client) SearchCrafts(ctx context.Context, q publiccraft.Query) ([]publiccraft.Listing, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	if q.Only != "" && !c.HasInstall() {
		return []publiccraft.Listing{}, nil
	}
	var out struct {
		Crafts []publiccraft.Listing `json:"crafts"`
	}
	if err := c.maybeAuthed(ctx, http.MethodPost, "/v1/crafts/search", q, &out); err != nil {
		return nil, err
	}
	list := []publiccraft.Listing{}
	for _, l := range out.Crafts {
		if l.Check() == nil {
			list = append(list, l)
		}
	}
	return list, nil
}

// GetCraft downloads a shared craft and checks it.
func (c *Client) GetCraft(ctx context.Context, id string) (publiccraft.Listing, publiccraft.Document, error) {
	var out struct {
		Craft    publiccraft.Listing `json:"craft"`
		Document json.RawMessage     `json:"document"`
	}
	fail := func(err error) (publiccraft.Listing, publiccraft.Document, error) {
		return publiccraft.Listing{}, publiccraft.Document{}, err
	}
	if err := c.maybeAuthed(ctx, http.MethodGet, "/v1/crafts/"+url.PathEscape(id), nil, &out); err != nil {
		return fail(err)
	}
	if err := out.Craft.Check(); err != nil {
		return fail(fmt.Errorf("craft %s: %w", id, err))
	}
	doc, err := publiccraft.Decode(out.Document)
	if err != nil {
		return fail(fmt.Errorf("craft %s: %w", id, err))
	}
	return out.Craft, doc, nil
}

// PublishCraft shares a craft (id "") or replaces this install's own one.
func (c *Client) PublishCraft(ctx context.Context, id, author string, meta publiccraft.Meta, doc publiccraft.Document) (publiccraft.Listing, error) {
	data, err := publiccraft.Encode(doc)
	if err != nil {
		return publiccraft.Listing{}, err
	}
	if meta, err = meta.Clean(); err != nil {
		return publiccraft.Listing{}, err
	}
	method, path := http.MethodPost, "/v1/crafts"
	if id != "" {
		method, path = http.MethodPut, "/v1/crafts/"+url.PathEscape(id)
	}
	var out struct {
		Craft publiccraft.Listing `json:"craft"`
	}
	err = c.authed(ctx, method, path, map[string]any{"author": author, "meta": meta, "document": json.RawMessage(data)}, &out)
	return out.Craft, err
}

// RemoveCraft deletes this install's own shared craft.
func (c *Client) RemoveCraft(ctx context.Context, id string) error {
	return c.remove(ctx, "crafts", id)
}

// SaveCraft adds a craft to this install's saved ones, or takes it off, and
// returns how many saved it.
func (c *Client) SaveCraft(ctx context.Context, id string, on bool) (int, error) {
	return c.save(ctx, "crafts", id, on)
}

// ReportCraft flags a shared craft for moderation.
func (c *Client) ReportCraft(ctx context.Context, id, reason, note string) error {
	return c.report(ctx, "crafts", id, reason, note)
}

// The server answers these alike for everything shared ("crafts", "farms").

func (c *Client) remove(ctx context.Context, kind, id string) error {
	return c.authed(ctx, http.MethodDelete, "/v1/"+kind+"/"+url.PathEscape(id), nil, nil)
}

func (c *Client) save(ctx context.Context, kind, id string, on bool) (int, error) {
	method := http.MethodPut
	if !on {
		method = http.MethodDelete
	}
	var out struct {
		Saves int `json:"saves"`
	}
	err := c.authed(ctx, method, "/v1/"+kind+"/"+url.PathEscape(id)+"/save", nil, &out)
	return out.Saves, err
}

func (c *Client) report(ctx context.Context, kind, id, reason, note string) error {
	return c.authed(ctx, http.MethodPost, "/v1/"+kind+"/"+url.PathEscape(id)+"/report",
		map[string]string{"reason": reason, "note": strings.TrimSpace(note)}, nil)
}
