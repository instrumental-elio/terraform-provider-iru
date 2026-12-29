package provider

import (
	"context"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/list"
)

// The list resources of Automated Device Enrollment.

// NewADEIntegrationListResource lists the integrations. The list item is the whole object,
// so an integration is not read again.
func NewADEIntegrationListResource() list.ListResource {
	return &iruListResource{
		typeName: "ade_integration", filterAttr: "name",
		filterDesc: "Only list the integrations whose MDM server in Apple Business Manager has exactly this name.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			integrations, err := c.ListADEIntegrations(ctx)
			if err != nil {
				return nil, err
			}
			var out []listEntry
			for _, integration := range integrations {
				m := adeIntegrationFrom(integration)
				if filter != "" && m.ServerName.ValueString() != filter {
					continue
				}
				name := m.ServerName.ValueString()
				if name == "" {
					name = integration.ID
				}
				out = append(out, listEntry{
					displayName: name,
					identity:    idIdentityModel{ID: m.ID},
					load:        func(context.Context) (any, error) { return &m, nil },
				})
			}
			return out, nil
		},
	}
}
