package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

const selfServiceCategoriesPath = "/api/v2/self-service/categories"

// SelfServiceCategory is a Self Service category of API v2 (Preview).
type SelfServiceCategory struct {
	ID string `json:"id"`
	// Slug names a built-in section, and is nil for a custom category.
	Slug        *string `json:"slug"`
	Name        string  `json:"name"`
	Icon        string  `json:"icon"`
	Description *string `json:"description"`
	// Position is the place in the display order of all categories, from zero.
	Position int64 `json:"position"`
}

// BuiltIn reports whether the category is a built-in section, which Iru does not delete
// or move.
func (c SelfServiceCategory) BuiltIn() bool { return c.Slug != nil }

// SelfServiceCategoryInput omits nil fields. A Description of `null` is sent as null,
// and clears it.
type SelfServiceCategoryInput struct {
	Name        *string         `json:"name,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
}

func selfServiceCategoryPath(id string) string {
	return selfServiceCategoriesPath + "/" + url.PathEscape(id)
}

// ListSelfServiceCategories returns every category in display order, including the
// built-in sections.
func (c *Client) ListSelfServiceCategories(ctx context.Context) ([]SelfServiceCategory, error) {
	return listV2[SelfServiceCategory](ctx, c, selfServiceCategoriesPath, nil)
}

// CreateSelfServiceCategory creates a custom category after the existing ones. The
// returned category always has an ID.
func (c *Client) CreateSelfServiceCategory(ctx context.Context, in SelfServiceCategoryInput) (*SelfServiceCategory, error) {
	return createV2(ctx, c, selfServiceCategoriesPath, "category", in,
		func(category *SelfServiceCategory) string { return category.ID })
}

// GetSelfServiceCategory reads one category, custom or built-in.
func (c *Client) GetSelfServiceCategory(ctx context.Context, id string) (*SelfServiceCategory, error) {
	return getV2[SelfServiceCategory](ctx, c, selfServiceCategoryPath(id))
}

// UpdateSelfServiceCategory changes the fields set in in and leaves the others as they are.
func (c *Client) UpdateSelfServiceCategory(ctx context.Context, id string, in SelfServiceCategoryInput) (*SelfServiceCategory, error) {
	return requestV2[SelfServiceCategory](ctx, c.DoJSON, http.MethodPatch, selfServiceCategoryPath(id), in)
}

// DeleteSelfServiceCategory removes a custom category. Iru refuses it while a library
// item uses the category.
func (c *Client) DeleteSelfServiceCategory(ctx context.Context, id string) error {
	return c.DoJSON(ctx, http.MethodDelete, selfServiceCategoryPath(id), nil, nil)
}

// ReorderSelfServiceCategories replaces the display order. ids must hold every category
// exactly once, with the built-in sections first.
func (c *Client) ReorderSelfServiceCategories(ctx context.Context, ids []string) error {
	return c.DoJSON(ctx, http.MethodPost, selfServiceCategoriesPath+"/reorder", map[string][]string{"ids": ids}, nil)
}

const selfServiceBrandingPath = "/api/v2/self-service/branding"

// SelfServiceBranding is the one Self Service branding of the tenant, of API v2
// (Preview). A field is nil when it is not set. The logos are IDs of uploads.
type SelfServiceBranding struct {
	Text       *string `json:"text"`
	Subtext    *string `json:"subtext"`
	LogoID     *string `json:"logo_id"`
	DarkLogoID *string `json:"dark_logo_id"`
}

// SelfServiceBrandingInput omits nil fields. A field of `null` is sent as null, and
// clears it.
type SelfServiceBrandingInput struct {
	Text       json.RawMessage `json:"text,omitempty"`
	Subtext    json.RawMessage `json:"subtext,omitempty"`
	LogoID     json.RawMessage `json:"logo_id,omitempty"`
	DarkLogoID json.RawMessage `json:"dark_logo_id,omitempty"`
}

// GetSelfServiceBranding reads the branding.
func (c *Client) GetSelfServiceBranding(ctx context.Context) (*SelfServiceBranding, error) {
	return getV2[SelfServiceBranding](ctx, c, selfServiceBrandingPath)
}

// UpdateSelfServiceBranding changes the fields set in in and leaves the others as they are.
func (c *Client) UpdateSelfServiceBranding(ctx context.Context, in SelfServiceBrandingInput) error {
	return c.DoJSON(ctx, http.MethodPatch, selfServiceBrandingPath, in, nil)
}
