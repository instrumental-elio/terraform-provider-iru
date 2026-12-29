package provider

import (
	"context"
	"encoding/json"
	"fmt"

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
	_ resource.Resource                   = &selfServiceBrandingResource{}
	_ resource.ResourceWithConfigure      = &selfServiceBrandingResource{}
	_ resource.ResourceWithImportState    = &selfServiceBrandingResource{}
	_ resource.ResourceWithIdentity       = &selfServiceBrandingResource{}
	_ resource.ResourceWithValidateConfig = &selfServiceBrandingResource{}
)

// selfServiceBrandingID is the fixed ID of the one Self Service branding.
const selfServiceBrandingID = "self_service_branding"

var brandingSetting = tenantSetting{
	typeName: "self_service_branding", id: selfServiceBrandingID,
	title: "Self Service branding", kind: "Self Service branding",
	read: func(ctx context.Context, c *client.Client) (any, error) { return readBranding(ctx, c) },
}

func NewSelfServiceBrandingResource() resource.Resource { return &selfServiceBrandingResource{} }

// selfServiceBrandingResource adopts the texts and logos of Self Service.
type selfServiceBrandingResource struct {
	client *client.Client
}

type selfServiceBrandingModel struct {
	ID         types.String `tfsdk:"id"`
	Text       types.String `tfsdk:"text"`
	Subtext    types.String `tfsdk:"subtext"`
	LogoID     types.String `tfsdk:"logo_id"`
	DarkLogoID types.String `tfsdk:"dark_logo_id"`
}

func (r *selfServiceBrandingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + brandingSetting.typeName
}

func (r *selfServiceBrandingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	logo := "Must be a PNG of at most 4 MB; Iru recommends a square one. An imported branding keeps the literal ID."
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the texts and logos of Iru Self Service (Iru API v2, Preview). Use it once per " +
			"tenant.\n\n" +
			"The branding always exists, so this resource **cannot create it**: import it with the ID `" +
			selfServiceBrandingID + "`. **Destroy only removes it from Terraform state**; the branding in Iru is left " +
			"as it is.\n\n" +
			"The whole branding is declared: an attribute that you leave out is cleared in Iru.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Always `" + selfServiceBrandingID + "`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"text": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Header text, 30 characters at most. Iru may hold a longer one that was saved " +
					"earlier: shorten it in the configuration, also in a generated one.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 30)},
			},
			"subtext": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Text under the header, 64 characters at most. A longer one that was saved " +
					"earlier must be shortened, as for `text`.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 64)},
			},
			"logo_id": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "ID of an `iru_upload` with the `file_type` `self_service_branding_logo`. Dark " +
					"mode shows this logo too, unless `dark_logo_id` is set. " + logo,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"dark_logo_id": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "ID of an `iru_upload` with the `file_type` `self_service_branding_dark_logo`, " +
					"for dark mode. Needs `logo_id`. " + logo,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
		},
	}
}

func (r *selfServiceBrandingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig refuses a dark logo alone, as Iru does. An unknown dark logo may be null.
func (r *selfServiceBrandingResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config selfServiceBrandingModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if config.LogoID.IsNull() && !config.DarkLogoID.IsNull() && !config.DarkLogoID.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("dark_logo_id"), "Dark logo without a logo",
			"dark_logo_id needs logo_id. Iru uses the logo of logo_id in dark mode too when dark_logo_id is not set.")
	}
}

func (r *selfServiceBrandingResource) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	brandingSetting.refuseCreate(&resp.Diagnostics,
		"no text or logo that your configuration leaves out is cleared without the plan showing it")
}

func (r *selfServiceBrandingResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	state, err := readBranding(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Self Service branding", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
}

// Update sends every change in one request, because Iru refuses a dark logo without a logo.
func (r *selfServiceBrandingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state selfServiceBrandingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.UpdateSelfServiceBranding(ctx, client.SelfServiceBrandingInput{
		Text:       changedString(state.Text, plan.Text),
		Subtext:    changedString(state.Subtext, plan.Subtext),
		LogoID:     changedString(state.LogoID, plan.LogoID),
		DarkLogoID: changedString(state.DarkLogoID, plan.DarkLogoID),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating Self Service branding", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
}

// changedString returns planned as JSON, or nil when it is the same as prior. A cleared
// value is an explicit null.
func changedString(prior, planned types.String) json.RawMessage {
	if planned.Equal(prior) {
		return nil
	}
	return rawString(planned)
}

// Delete only removes the branding from state. It makes no API call.
func (r *selfServiceBrandingResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Self Service branding removed from Terraform state only",
		"The texts and logos are unchanged in Iru.")
}

func (r *selfServiceBrandingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *selfServiceBrandingResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func readBranding(ctx context.Context, c *client.Client) (*selfServiceBrandingModel, error) {
	branding, err := c.GetSelfServiceBranding(ctx)
	if err != nil {
		return nil, err
	}
	return &selfServiceBrandingModel{
		ID:         types.StringValue(selfServiceBrandingID),
		Text:       types.StringPointerValue(branding.Text),
		Subtext:    types.StringPointerValue(branding.Subtext),
		LogoID:     types.StringPointerValue(branding.LogoID),
		DarkLogoID: types.StringPointerValue(branding.DarkLogoID),
	}, nil
}
