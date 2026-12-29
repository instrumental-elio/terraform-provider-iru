package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &adeIntegrationResource{}
	_ resource.ResourceWithConfigure      = &adeIntegrationResource{}
	_ resource.ResourceWithIdentity       = &adeIntegrationResource{}
	_ resource.ResourceWithImportState    = &adeIntegrationResource{}
	_ resource.ResourceWithModifyPlan     = &adeIntegrationResource{}
	_ resource.ResourceWithValidateConfig = &adeIntegrationResource{}
)

func NewADEIntegrationResource() resource.Resource { return &adeIntegrationResource{} }

// adeIntegrationResource connects Iru to an MDM server of Apple Business Manager. No change
// replaces it, because deleting it disconnects the enrollment.
type adeIntegrationResource struct {
	client *client.Client
}

func (r *adeIntegrationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ade_integration"
}

func (r *adeIntegrationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	readOnly := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: description,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an Automated Device Enrollment (ADE) integration: the connection of Iru to an " +
			"MDM server in Apple Business Manager (Iru API v2, Preview).\n\n" +
			"~> **Destroying it disconnects the integration**, and Iru removes its devices from the ADE device list. " +
			"Devices that already enrolled stay managed. Apple is not notified, so remove the MDM server in Apple " +
			"Business Manager separately. Set `prevent_destroy`, which works only while the block stays in the " +
			"configuration: when you remove or rename the block, Terraform plans to destroy the integration. To stop " +
			"managing it, use a `removed` block with `destroy = false`. No change to an attribute replaces the " +
			"integration.\n\n" +
			"An import needs no token, and does not renew it. When you later add `server_token_wo` and " +
			"`server_token_wo_version` to an imported integration, the next apply renews its token.",
		Attributes: map[string]schema.Attribute{
			"id": readOnly("Unique identifier of the integration."),
			"device_assignment": deviceAssignmentAttribute("How new devices of this integration get their blueprint. " +
				"**A change also moves existing devices**: those that have not enrolled and are still on the old " +
				"blueprint. Enrolled devices, and devices with another blueprint, stay where they are."),
			"support_email": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Support email that devices show during Setup Assistant, 250 characters at most. " +
					"If Iru has none for an imported integration, add one to the configuration.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 250)},
			},
			"support_phone": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Support phone number that devices show during Setup Assistant, 50 characters at " +
					"most. If Iru has none for an imported integration, add one to the configuration.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 50)},
			},
			"server_token_wo": schema.StringAttribute{
				Optional:  true,
				WriteOnly: true,
				Sensitive: true,
				MarkdownDescription: "The server token: the `.p7m` file of the MDM server from Apple Business Manager, " +
					"in base64 as `filebase64()` returns it, 65536 characters at most. Required to create an " +
					"integration, together with `server_token_wo_version`. It is never stored in the plan or the " +
					"state. Requires Terraform 1.11 or later.",
				Validators: []validator.String{stringvalidator.LengthBetween(1, 65536)},
			},
			"server_token_wo_version": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Version of `server_token_wo`, required with it. Terraform cannot see that the " +
					"token changed, so change this number to renew the integration with a new token for the same MDM " +
					"server. If a renewal fails, the next apply tries it again.",
			},
			"server_name": readOnly("Name of the MDM server in Apple Business Manager, or null if Apple gave none."),
			"server_token_expires_at": readOnly("When the server token expires, as an RFC 3339 timestamp. Renew it " +
				"before then."),
		},
	}
}

func (r *adeIntegrationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data",
			fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *adeIntegrationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config adeIntegrationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(config.checkToken()...)
	}
}

// ModifyPlan refuses to create an integration without a token, and plans the new expiry
// date of a renewal as unknown.
func (r *adeIntegrationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var prior, plan, config *adeIntegrationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || plan == nil {
		return
	}
	if prior == nil {
		resp.Diagnostics.Append(config.checkCreatable()...)
		return
	}
	if plan.renews(*prior) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("server_token_expires_at"), types.StringUnknown())...)
	}
}

func (r *adeIntegrationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config adeIntegrationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.checkCreatable()...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateADEIntegration(ctx, config.ServerTokenWO.ValueString(), plan.changesFrom(adeIntegrationModel{}))
	if err != nil {
		resp.Diagnostics.AddError("Error creating ADE integration", hideServerToken(err, config.ServerTokenWO))
		return
	}
	// The integration exists from here on, so its ID is saved before anything can fail.
	plan.fillUnknown(adeIntegrationFrom(*created))
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), plan.ID)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *adeIntegrationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state adeIntegrationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	integration, err := r.client.GetADEIntegration(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading ADE integration", err.Error())
		return
	}
	current := adeIntegrationFrom(*integration)
	current.ServerTokenWOVersion = state.ServerTokenWOVersion
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, current.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &current)...)
}

// Update saves the changed settings before it renews the token, so a renewal that fails
// leaves the old version in the state, and the next plan shows only the renewal.
func (r *adeIntegrationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config adeIntegrationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.checkToken()...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	current, err := r.saveSettings(ctx, plan, state)
	if err != nil {
		resp.Diagnostics.AddError("Error updating ADE integration", hideServerToken(err, config.ServerTokenWO))
		return
	}
	renews, version := plan.renews(state), plan.ServerTokenWOVersion
	plan.fillUnknown(current)
	if renews {
		plan.ServerTokenWOVersion = state.ServerTokenWOVersion
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if renews && !resp.Diagnostics.HasError() {
		r.renew(ctx, plan.ID.ValueString(), version, config.ServerTokenWO, resp)
	}
}

// saveSettings sends the settings of plan that state does not have, if any, and returns
// what Iru then holds.
func (r *adeIntegrationResource) saveSettings(ctx context.Context, plan, state adeIntegrationModel) (adeIntegrationModel, error) {
	changes := plan.changesFrom(state)
	if changes == (client.ADEIntegrationInput{}) {
		return state, nil
	}
	integration, err := r.client.UpdateADEIntegration(ctx, state.ID.ValueString(), changes)
	if err != nil {
		return state, err
	}
	return adeIntegrationFrom(*integration), nil
}

// renew sends token and, once Iru has it, saves its version and expiry date.
func (r *adeIntegrationResource) renew(ctx context.Context, id string, version types.Int64, token types.String, resp *resource.UpdateResponse) {
	renewed, err := r.client.RenewADEIntegration(ctx, id, token.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error renewing the server token of the ADE integration",
			"Other changes to the integration are saved. The state keeps the old server_token_wo_version, so the "+
				"next apply renews again.\n\n"+hideServerToken(err, token))
		return
	}
	expiresAt := adeIntegrationFrom(*renewed).ServerTokenExpiresAt
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_token_expires_at"), expiresAt)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_token_wo_version"), version)...)
}

func (r *adeIntegrationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state adeIntegrationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteADEIntegration(ctx, state.ID.ValueString())
	if err == nil || client.IsNotFound(err) {
		return
	}
	detail := err.Error()
	var refusal *client.APIError
	if errors.As(err, &refusal) && refusal.StatusCode == http.StatusConflict {
		detail = "Iru refuses to delete an ADE integration while library items or rules still use it: an item with a " +
			"beta program that no other integration provides, or a rule of an assignment map or of Blueprint " +
			"Routing. Change those first, in an apply that keeps the integration, and then remove it.\n\n" + detail
	}
	resp.Diagnostics.AddError("Error deleting ADE integration", detail)
}

func (r *adeIntegrationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *adeIntegrationResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}
