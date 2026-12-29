package provider

import (
	"context"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// What the resources for a setting that a tenant has only once share. Such a setting is
// imported, never created, and destroy leaves it as it is.

// tenantSetting describes the one setting that a resource manages.
type tenantSetting struct {
	// typeName is the resource name without the provider prefix.
	typeName string
	// id is the fixed ID of the setting.
	id string
	// title is the display name, and kind what a sentence calls it.
	title, kind string
	// read returns the model of the setting, or nil if the tenant does not have it.
	read func(ctx context.Context, c *client.Client) (any, error)
}

// refuseCreate adds the error of a create. reason follows "so".
func (s tenantSetting) refuseCreate(diags *diag.Diagnostics, reason string) {
	diags.AddError(fmt.Sprintf("iru_%s must be imported", s.typeName),
		fmt.Sprintf("A tenant has only one %s. Import it instead, with an import block or "+
			"`terraform import iru_%s.<name> %s`, so %s.", s.kind, s.typeName, s.id, reason))
}

// listResource lists the setting as the only result, or nothing if there is none.
func (s tenantSetting) listResource() list.ListResource {
	return &iruListResource{
		typeName: s.typeName, filterAttr: "id",
		filterDesc: fmt.Sprintf("Unused: a tenant has only one %s.", s.kind),
		entries: func(ctx context.Context, c *client.Client, _ string) ([]listEntry, error) {
			model, err := s.read(ctx, c)
			if err != nil || model == nil {
				return nil, err
			}
			return []listEntry{{
				displayName: s.title,
				identity:    idIdentityModel{ID: types.StringValue(s.id)},
				load:        func(context.Context) (any, error) { return model, nil },
			}}, nil
		},
	}
}
