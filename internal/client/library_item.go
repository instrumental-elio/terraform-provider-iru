package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Library items (API v2, Preview). Most types share one shape, in which only the
// configuration object depends on the type.

const libraryItemsPath = "/api/v2/library-items"

var errNoID = errors.New("response has no id")

// LibraryItem is a library item as the API returns it.
type LibraryItem struct {
	ID                      string            `json:"id"`
	Name                    string            `json:"name"`
	Type                    string            `json:"type"`
	IsActive                bool              `json:"is_active"`
	InstallOnDeviceFamilies []string          `json:"install_on_device_families"`
	CatalogReference        *CatalogReference `json:"catalog_reference"`
	Label                   *string           `json:"label"`
	IconID                  *string           `json:"icon_id"`
	Configuration           json.RawMessage   `json:"configuration"`
	SelfService             json.RawMessage   `json:"self_service"`
	Liftoff                 json.RawMessage   `json:"liftoff"`
}

// CatalogReference names the catalog entry an item installs.
type CatalogReference struct {
	EntryID string `json:"entry_id"`
}

// LibraryItemInput omits nil fields. A RawMessage of `null` is sent as null.
type LibraryItemInput struct {
	Type                    string            `json:"type,omitempty"`
	Name                    *string           `json:"name,omitempty"`
	IsActive                *bool             `json:"is_active,omitempty"`
	InstallOnDeviceFamilies []string          `json:"install_on_device_families,omitzero"`
	CatalogReference        *CatalogReference `json:"catalog_reference,omitempty"`
	Label                   *string           `json:"label,omitempty"`
	IconID                  *string           `json:"icon_id,omitempty"`
	Configuration           json.RawMessage   `json:"configuration,omitempty"`
	SelfService             json.RawMessage   `json:"self_service,omitempty"`
	Liftoff                 json.RawMessage   `json:"liftoff,omitempty"`
}

// Manageable reports whether the API returned a configuration object. It returns
// none for the types it cannot manage.
func (i LibraryItem) Manageable() bool {
	return bytes.HasPrefix(bytes.TrimSpace(i.Configuration), []byte("{"))
}

func libraryItemPath(id string) string {
	return libraryItemsPath + "/" + url.PathEscape(id)
}

// CreateLibraryItem creates an item. A POST that may have been applied is not replayed.
// The returned item always has an ID.
func (c *Client) CreateLibraryItem(ctx context.Context, in LibraryItemInput) (*LibraryItem, error) {
	item, err := requestV2[LibraryItem](ctx, c.DoJSON, http.MethodPost, libraryItemsPath, in)
	if err == nil && item.ID == "" {
		err = errNoID
	}
	if errors.Is(err, errDecode) || errors.Is(err, errNoData) || errors.Is(err, errNoID) {
		return nil, fmt.Errorf("the library item may exist, so check Iru before applying again: %w", err)
	}
	return item, err
}

// GetLibraryItem reads one item.
func (c *Client) GetLibraryItem(ctx context.Context, id string) (*LibraryItem, error) {
	return getV2[LibraryItem](ctx, c, libraryItemPath(id))
}

// UpdateLibraryItem changes the fields set in in and leaves the others as they are.
func (c *Client) UpdateLibraryItem(ctx context.Context, id string, in LibraryItemInput) (*LibraryItem, error) {
	return requestV2[LibraryItem](ctx, c.DoJSON, http.MethodPatch, libraryItemPath(id), in)
}

// DeleteLibraryItem removes an item from Iru.
func (c *Client) DeleteLibraryItem(ctx context.Context, id string) error {
	return c.DoJSON(ctx, http.MethodDelete, libraryItemPath(id), nil, nil)
}

// ListLibraryItems returns every item with its configuration, or only those of
// itemType when it is not empty.
func (c *Client) ListLibraryItems(ctx context.Context, itemType string) ([]LibraryItem, error) {
	query := url.Values{"fields": {"configuration"}}
	if itemType != "" {
		query.Set("type", itemType)
	}
	return listV2[LibraryItem](ctx, c, libraryItemsPath, query)
}
