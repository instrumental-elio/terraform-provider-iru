package client

import "context"

// SelfServiceCategory is a Self Service category of API v2 (Preview).
type SelfServiceCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ListSelfServiceCategories returns every category in display order, including the
// built-in sections.
func (c *Client) ListSelfServiceCategories(ctx context.Context) ([]SelfServiceCategory, error) {
	return listV2[SelfServiceCategory](ctx, c, "/api/v2/self-service/categories", nil)
}
