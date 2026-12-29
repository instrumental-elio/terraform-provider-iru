package provider

import (
	"context"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/list"
)

var blueprintRoutingSetting = tenantSetting{
	typeName: "blueprint_routing", id: blueprintRoutingID,
	title: "Blueprint Routing", kind: "routing setting",
	read: func(ctx context.Context, c *client.Client) (any, error) {
		out, err := c.GetBlueprintRouting(ctx)
		if client.IsBlueprintRoutingNotSetUp(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		m, diags := blueprintRoutingFrom(out)
		if diags.HasError() {
			return nil, fmt.Errorf("%v", diags)
		}
		return &m, nil
	},
}

// NewBlueprintRoutingListResource lists the tenant's routing setting, or nothing if
// Blueprint Routing was never set up.
func NewBlueprintRoutingListResource() list.ListResource {
	return blueprintRoutingSetting.listResource()
}
