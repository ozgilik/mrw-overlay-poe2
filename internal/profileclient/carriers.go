package profileclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"poe2filter/internal/publiccarry"
)

// SearchCarriers returns one page of carriers' cards. Anything the server
// sends that is no card is left out.
func (c *Client) SearchCarriers(ctx context.Context, q publiccarry.Query) ([]publiccarry.Listing, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	if q.Only != "" && !c.HasInstall() {
		return []publiccarry.Listing{}, nil
	}
	var out struct {
		Carriers []publiccarry.Listing `json:"carriers"`
	}
	if err := c.maybeAuthed(ctx, http.MethodPost, "/v1/carriers/search", q, &out); err != nil {
		return nil, err
	}
	list := []publiccarry.Listing{}
	for _, l := range out.Carriers {
		if l.Check() == nil {
			list = append(list, l)
		}
	}
	return list, nil
}

// oneCarrier makes a call that answers with one card.
func (c *Client) oneCarrier(ctx context.Context, method, path string, body any) (publiccarry.Listing, error) {
	var out struct {
		Carrier publiccarry.Listing `json:"carrier"`
	}
	if err := c.authed(ctx, method, path, body, &out); err != nil {
		return publiccarry.Listing{}, err
	}
	return out.Carrier, out.Carrier.Check()
}

// OwnCarrier returns this install's own card ("not_found" when it has none).
func (c *Client) OwnCarrier(ctx context.Context) (publiccarry.Listing, error) {
	return c.oneCarrier(ctx, http.MethodGet, "/v1/carriers/mine", nil)
}

// PutCarrier publishes this install's card, or changes it.
func (c *Client) PutCarrier(ctx context.Context, author string, d publiccarry.Document) (publiccarry.Listing, error) {
	data, err := publiccarry.Encode(d)
	if err != nil {
		return publiccarry.Listing{}, err
	}
	return c.oneCarrier(ctx, http.MethodPut, "/v1/carriers/mine", map[string]any{"author": author, "document": json.RawMessage(data)})
}

// RemoveCarrier takes this install's card down.
func (c *Client) RemoveCarrier(ctx context.Context) error {
	return c.authed(ctx, http.MethodDelete, "/v1/carriers/mine", nil, nil)
}

// SeeCarrier tells the server that the player is carrying now, or no longer.
func (c *Client) SeeCarrier(ctx context.Context, on bool) error {
	return c.authed(ctx, http.MethodPut, "/v1/carriers/mine/seen", map[string]bool{"on": on}, nil)
}

// ContactCarrier notes that this install whispered to a carrier.
func (c *Client) ContactCarrier(ctx context.Context, id string) error {
	return c.authed(ctx, http.MethodPost, "/v1/carriers/"+url.PathEscape(id)+"/contact", nil, nil)
}

// StarCarrier gives a carrier this install's stars.
func (c *Client) StarCarrier(ctx context.Context, id, author string, stars int) (publiccarry.Listing, error) {
	return c.oneCarrier(ctx, http.MethodPut, "/v1/carriers/"+url.PathEscape(id)+"/stars", map[string]any{"author": author, "stars": stars})
}

// ReportCarrier flags a card for moderation.
func (c *Client) ReportCarrier(ctx context.Context, id, reason, note string) error {
	return c.report(ctx, "carriers", id, reason, note)
}
