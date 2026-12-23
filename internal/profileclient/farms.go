package profileclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"poe2filter/internal/publicfarm"
)

// SearchFarms returns one page of shared farms, most saved first. Anything
// the server sends that is no farm is left out.
func (c *Client) SearchFarms(ctx context.Context, q publicfarm.ListQuery) ([]publicfarm.Listing, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	if q.Only != "" && !c.HasInstall() {
		return []publicfarm.Listing{}, nil
	}
	var out struct {
		Farms []publicfarm.Listing `json:"farms"`
	}
	if err := c.maybeAuthed(ctx, http.MethodPost, "/v1/farms/search", q, &out); err != nil {
		return nil, err
	}
	list := []publicfarm.Listing{}
	for _, l := range out.Farms {
		if l.Check() == nil {
			list = append(list, l)
		}
	}
	return list, nil
}

// GetFarm downloads a shared farm and checks it.
func (c *Client) GetFarm(ctx context.Context, id string) (publicfarm.Listing, publicfarm.Document, error) {
	var out struct {
		Farm     publicfarm.Listing `json:"farm"`
		Document json.RawMessage    `json:"document"`
	}
	fail := func(err error) (publicfarm.Listing, publicfarm.Document, error) {
		return publicfarm.Listing{}, publicfarm.Document{}, err
	}
	if err := c.maybeAuthed(ctx, http.MethodGet, "/v1/farms/"+url.PathEscape(id), nil, &out); err != nil {
		return fail(err)
	}
	if err := out.Farm.Check(); err != nil {
		return fail(fmt.Errorf("farm %s: %w", id, err))
	}
	doc, err := publicfarm.Decode(out.Document)
	if err != nil {
		return fail(fmt.Errorf("farm %s: %w", id, err))
	}
	return out.Farm, doc, nil
}

// PublishFarm shares a farm (id "") or replaces this install's own one.
func (c *Client) PublishFarm(ctx context.Context, id, author string, meta publicfarm.Meta, doc publicfarm.Document) (publicfarm.Listing, error) {
	data, err := publicfarm.Encode(doc)
	if err != nil {
		return publicfarm.Listing{}, err
	}
	if meta, err = meta.Clean(); err != nil {
		return publicfarm.Listing{}, err
	}
	if !publicfarm.Tells(meta, doc) {
		return publicfarm.Listing{}, errors.New("neither a description nor a tablet")
	}
	method, path := http.MethodPost, "/v1/farms"
	if id != "" {
		method, path = http.MethodPut, "/v1/farms/"+url.PathEscape(id)
	}
	var out struct {
		Farm publicfarm.Listing `json:"farm"`
	}
	err = c.authed(ctx, method, path, map[string]any{"author": author, "meta": meta, "document": json.RawMessage(data)}, &out)
	return out.Farm, err
}

// RemoveFarm deletes this install's own shared farm.
func (c *Client) RemoveFarm(ctx context.Context, id string) error { return c.remove(ctx, "farms", id) }

// SaveFarm adds a farm to this install's saved ones, or takes it off, and
// returns how many saved it.
func (c *Client) SaveFarm(ctx context.Context, id string, on bool) (int, error) {
	return c.save(ctx, "farms", id, on)
}

// ReportFarm flags a shared farm for moderation.
func (c *Client) ReportFarm(ctx context.Context, id, reason, note string) error {
	return c.report(ctx, "farms", id, reason, note)
}
