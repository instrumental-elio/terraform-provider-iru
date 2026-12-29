package provider

import (
	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type adeIntegrationModel struct {
	ID               types.String `tfsdk:"id"`
	DeviceAssignment types.Object `tfsdk:"device_assignment"`
	SupportEmail     types.String `tfsdk:"support_email"`
	SupportPhone     types.String `tfsdk:"support_phone"`
	// ServerTokenWO is null everywhere except in the configuration.
	ServerTokenWO        types.String `tfsdk:"server_token_wo"`
	ServerTokenWOVersion types.Int64  `tfsdk:"server_token_wo_version"`
	ServerName           types.String `tfsdk:"server_name"`
	ServerTokenExpiresAt types.String `tfsdk:"server_token_expires_at"`
}

// adeIntegrationFrom returns integration as after an import, without a token version.
func adeIntegrationFrom(integration client.ADEIntegration) adeIntegrationModel {
	return adeIntegrationModel{
		ID:                   types.StringValue(integration.ID),
		DeviceAssignment:     deviceAssignmentFromAPI(integration.DeviceAssignment),
		SupportEmail:         types.StringPointerValue(integration.SupportEmail),
		SupportPhone:         types.StringPointerValue(integration.SupportPhone),
		ServerName:           types.StringPointerValue(integration.Apple.ServerName),
		ServerTokenExpiresAt: types.StringValue(integration.ServerToken.ExpiresAt),
	}
}

// changesFrom returns the settings of m, a plan, that prior does not have.
func (m *adeIntegrationModel) changesFrom(prior adeIntegrationModel) client.ADEIntegrationInput {
	var in client.ADEIntegrationInput
	if !m.DeviceAssignment.Equal(prior.DeviceAssignment) {
		in.DeviceAssignment = deviceAssignmentToAPI(m.DeviceAssignment)
	}
	if !m.SupportEmail.Equal(prior.SupportEmail) {
		in.SupportEmail = m.SupportEmail.ValueStringPointer()
	}
	if !m.SupportPhone.Equal(prior.SupportPhone) {
		in.SupportPhone = m.SupportPhone.ValueStringPointer()
	}
	return in
}

// renews reports whether m, a plan, has a new version of the token. An unknown version
// counts as new.
func (m *adeIntegrationModel) renews(prior adeIntegrationModel) bool {
	return !m.ServerTokenWOVersion.IsNull() && !m.ServerTokenWOVersion.Equal(prior.ServerTokenWOVersion)
}

// fillUnknown takes the values that were not known in the plan m from current. The others
// stay, because Terraform refuses a value that differs from its plan.
func (m *adeIntegrationModel) fillUnknown(current adeIntegrationModel) {
	for _, value := range []struct{ planned, current *types.String }{
		{&m.ID, &current.ID},
		{&m.ServerName, &current.ServerName},
		{&m.ServerTokenExpiresAt, &current.ServerTokenExpiresAt},
	} {
		if value.planned.IsUnknown() {
			*value.planned = *value.current
		}
	}
}

// checkToken wants the token and its version together in m, a configuration, and the token
// in base64. Unknown values pass, so it runs again before a request.
func (m *adeIntegrationModel) checkToken() diag.Diagnostics {
	var diags diag.Diagnostics
	if isKnown(m.ServerTokenWO) && m.ServerTokenWOVersion.IsNull() {
		diags.AddAttributeError(path.Root("server_token_wo_version"), "Missing server_token_wo_version",
			"server_token_wo needs server_token_wo_version, a number to change whenever the token changes.")
	}
	if isKnown(m.ServerTokenWOVersion) && m.ServerTokenWO.IsNull() {
		diags.AddAttributeError(path.Root("server_token_wo"), "Missing server_token_wo",
			"server_token_wo_version needs server_token_wo, the token to send. Set both or neither.")
	}
	if isKnown(m.ServerTokenWO) && !isBase64File(m.ServerTokenWO.ValueString()) {
		diags.AddAttributeError(path.Root("server_token_wo"), "server_token_wo is not in base64",
			"server_token_wo must be the .p7m file of Apple Business Manager in standard base64 with padding, as "+
				"filebase64() returns it. The text of the file itself is not accepted. The value is not shown here.")
	}
	return diags
}

// checkCreatable is checkToken for a new integration, which needs a token.
func (m *adeIntegrationModel) checkCreatable() diag.Diagnostics {
	diags := m.checkToken()
	if !diags.HasError() && m.ServerTokenWO.IsNull() {
		diags.AddAttributeError(path.Root("server_token_wo"), "Missing server_token_wo",
			"A new ADE integration needs server_token_wo and server_token_wo_version. If the integration already "+
				"exists in Iru, import it instead, with an import block or `terraform import "+
				"iru_ade_integration.<name> <id>`; an imported one needs no token.")
	}
	return diags
}
