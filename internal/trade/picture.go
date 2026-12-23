package trade

import "context"

// Picture finds the picture of an item as the trade site shows it: that of
// the cheapest listing of a unique by its name, or of any other item by its
// base type. It spends one search and one fetch; "" means nobody lists one.
func (c *Client) Picture(ctx context.Context, name, base string) (string, error) {
	in := EvaluateRequest{Name: name, BaseType: base, Status: "any", Rarity: "nonunique"}
	if name != "" {
		in.Rarity = "unique"
	}
	found, _, err := c.search(ctx, in)
	if err != nil || len(found.Result) == 0 {
		return "", err
	}
	listings, err := c.FetchEvaluated(ctx, found.ID, found.Result[:1])
	if err != nil || len(listings) == 0 {
		return "", err
	}
	return listings[0].Item.Icon, nil
}
