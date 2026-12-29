package provider

import (
	"context"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// NewLibraryItemListResource lists the items that iru_library_item can manage.
func NewLibraryItemListResource() list.ListResource {
	return &iruListResource{
		typeName: "library_item", filterAttr: "type",
		filterDesc: "Only list items of this type, as named by the Iru API, such as `auto_app`.",
		note: "Left out are the types with their own resource, `windows_custom_script`, and items whose " +
			"configuration the Iru API does not return. The `iru_library_items` data source finds those.",
		entries: func(ctx context.Context, c *client.Client, itemType string) ([]listEntry, error) {
			items, err := c.ListLibraryItems(ctx, itemType)
			if err != nil {
				return nil, err
			}
			var out []listEntry
			for _, item := range items {
				if !item.Manageable() || checkItemType(types.StringValue(item.Type)).HasError() {
					continue
				}
				out = append(out, listEntry{
					displayName: libraryItemDisplayName(item),
					identity:    idIdentityModel{ID: types.StringValue(item.ID)},
					load:        func(ctx context.Context) (any, error) { return loadLibraryItem(ctx, c, item.ID) },
				})
			}
			return out, nil
		},
	}
}

// libraryItemDisplayName adds the label, which tells apart items of one catalog entry.
func libraryItemDisplayName(item client.LibraryItem) string {
	if item.Label == nil || *item.Label == "" {
		return item.Name
	}
	return item.Name + " (" + *item.Label + ")"
}

// loadLibraryItem reads the item on its own, because a listing leaves out fields such
// as self_service.
func loadLibraryItem(ctx context.Context, c *client.Client, id string) (any, error) {
	item, err := c.GetLibraryItem(ctx, id)
	if err != nil {
		return nil, err
	}
	m, diags := libraryItemFromAPI(item)
	if diags.HasError() {
		return nil, fmt.Errorf("%v", diags)
	}
	return &m, nil
}

// newTypedItemListResource lists the items of the type that M is the model of.
func newTypedItemListResource[M any, P typedItemModel[M]]() list.ListResource {
	itemType := P(new(M)).itemType()
	return &iruListResource{
		typeName: itemType, filterAttr: "name", filterDesc: nameFilterDesc(itemNoun(itemType) + "s"),
		entries: func(ctx context.Context, c *client.Client, name string) ([]listEntry, error) {
			items, err := c.ListLibraryItems(ctx, itemType)
			if err != nil {
				return nil, errorWithoutBodies{err, hideBodies[M, P](err)}
			}
			return byID(items, name,
				func(i client.LibraryItem) string { return i.Name },
				func(i client.LibraryItem) string { return i.ID },
				func(ctx context.Context, id string) (any, error) { return readTypedItem[M, P](ctx, c, id) }), nil
		},
	}
}

func readTypedItem[M any, P typedItemModel[M]](ctx context.Context, c *client.Client, id string) (any, error) {
	item, err := c.GetLibraryItem(ctx, id)
	if err != nil {
		return nil, errorWithoutBodies{err, hideBodies[M, P](err)}
	}
	m, diags := loadTypedItem[M, P](ctx, item)
	if diags.HasError() {
		return nil, fmt.Errorf("%v", diags)
	}
	return m, nil
}
