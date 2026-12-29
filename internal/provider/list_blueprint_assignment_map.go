package provider

import (
	"context"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// NewBlueprintAssignmentMapListResource lists the assignment map of each blueprint.
// One listing returns every map, so no blueprint is requested on its own.
func NewBlueprintAssignmentMapListResource() list.ListResource {
	return &iruListResource{
		typeName: "blueprint_assignment_map", filterAttr: "name",
		filterDesc: "Only list the maps of blueprints with exactly this name.",
		note:       "Blueprints without an assignment map, such as classic ones, are left out.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			blueprints, err := c.ListBlueprintMaps(ctx)
			if err != nil {
				return nil, err
			}
			var out []listEntry
			for _, b := range blueprints {
				if filter != "" && b.Name != filter {
					continue
				}
				out = append(out, listEntry{
					displayName: b.Name,
					identity:    idIdentityModel{ID: types.StringValue(b.ID)},
					load:        func(context.Context) (any, error) { return blueprintAssignmentMapFrom(b) },
				})
			}
			return out, nil
		},
	}
}
