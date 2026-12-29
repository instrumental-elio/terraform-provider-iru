package provider

import (
	"context"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/list"
)

// The list resources of Self Service.

// NewSelfServiceCategoryListResource lists the custom categories in display order. The
// list item is the whole object, so a category is not read again.
func NewSelfServiceCategoryListResource() list.ListResource {
	return &iruListResource{
		typeName: "self_service_category", filterAttr: "name", filterDesc: nameFilterDesc("categories"),
		note: "They come in display order, without the built-in sections, which cannot be managed.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			categories, err := c.ListSelfServiceCategories(ctx)
			if err != nil {
				return nil, err
			}
			var out []listEntry
			for _, category := range categories {
				if category.BuiltIn() || filter != "" && category.Name != filter {
					continue
				}
				m := selfServiceCategoryFrom(category)
				out = append(out, listEntry{
					displayName: category.Name,
					identity:    idIdentityModel{ID: m.ID},
					load:        func(context.Context) (any, error) { return &m, nil },
				})
			}
			return out, nil
		},
	}
}

// NewSelfServiceCategoryOrderListResource lists the one order of the custom categories.
func NewSelfServiceCategoryOrderListResource() list.ListResource {
	return categoryOrderSetting.listResource()
}

// NewSelfServiceBrandingListResource lists the one Self Service branding.
func NewSelfServiceBrandingListResource() list.ListResource { return brandingSetting.listResource() }
