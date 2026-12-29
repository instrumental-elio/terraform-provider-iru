package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

const tagsPath = "/api/v2/tags"

// Tag is a tag of API v2 (Preview). Its name is unique in the tenant.
type Tag struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func tagPath(id string) string { return tagsPath + "/" + url.PathEscape(id) }

// CreateTag creates a tag. The returned tag always has an ID.
func (c *Client) CreateTag(ctx context.Context, in Tag) (*Tag, error) {
	tag, err := requestV2[Tag](ctx, c.DoJSON, http.MethodPost, tagsPath, in)
	if err == nil && tag.ID == "" {
		return nil, fmt.Errorf("the tag may exist, so check Iru before applying again: %w", errNoID)
	}
	return tag, err
}

// GetTag reads one tag.
func (c *Client) GetTag(ctx context.Context, id string) (*Tag, error) {
	return getV2[Tag](ctx, c, tagPath(id))
}

// ListTags returns every tag.
func (c *Client) ListTags(ctx context.Context) ([]Tag, error) {
	return listV2[Tag](ctx, c, tagsPath, nil)
}

// UpdateTag renames a tag.
func (c *Client) UpdateTag(ctx context.Context, id string, in Tag) (*Tag, error) {
	return requestV2[Tag](ctx, c.DoJSON, http.MethodPatch, tagPath(id), in)
}

// DeleteTag removes a tag from Iru and from every device. Iru refuses it while a rule of
// an assignment map or of Blueprint Routing uses the tag.
func (c *Client) DeleteTag(ctx context.Context, id string) error {
	return c.DoJSON(ctx, http.MethodDelete, tagPath(id), nil, nil)
}
