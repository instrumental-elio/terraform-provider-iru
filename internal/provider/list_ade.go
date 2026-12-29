package provider

import (
	"context"
	"fmt"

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

// NewADEDeviceListResource lists the devices that have not enrolled, because the others
// cannot be imported. The list item is the whole object, so a device is not read again.
func NewADEDeviceListResource() list.ListResource {
	return &iruListResource{
		typeName: "ade_device", filterAttr: "serial_number",
		filterDesc: "Only list the device with exactly this serial number.",
		note:       "It lists only the devices that have not enrolled. `iru_device` lists the others.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			isEnrolled := false
			devices, err := c.ListADEDevices(ctx, client.ADEDeviceFilter{SerialNumber: filter, IsEnrolled: &isEnrolled})
			if err != nil {
				return nil, err
			}
			out := make([]listEntry, 0, len(devices))
			for _, device := range devices {
				m, diags := adeDeviceFrom(ctx, device)
				if diags.HasError() {
					return nil, fmt.Errorf("%v", diags)
				}
				out = append(out, listEntry{
					displayName: fmt.Sprintf("%s (%s)", device.Apple.Model, device.Apple.SerialNumber),
					identity:    idIdentityModel{ID: m.ID},
					load:        func(context.Context) (any, error) { return &m, nil },
				})
			}
			return out, nil
		},
	}
}
