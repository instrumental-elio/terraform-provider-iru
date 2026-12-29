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
	_ resource.Resource                = &selfServiceCategoryResource{}
	_ resource.ResourceWithConfigure   = &selfServiceCategoryResource{}
	_ resource.ResourceWithImportState = &selfServiceCategoryResource{}
	_ resource.ResourceWithIdentity    = &selfServiceCategoryResource{}
)

func NewSelfServiceCategoryResource() resource.Resource { return &selfServiceCategoryResource{} }

type selfServiceCategoryResource struct {
	client *client.Client
}

type selfServiceCategoryResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Icon        types.String `tfsdk:"icon"`
}

func (r *selfServiceCategoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_self_service_category"
}

func (r *selfServiceCategoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a custom category of Iru Self Service (Iru API v2, Preview). Use its `id` for " +
			"`self_service.category_id` on scripts and apps. A new category comes after the existing ones.\n\n" +
			"The built-in sections cannot be managed. Iru refuses to destroy a category while library items " +
			"use it, so moving them and removing the category takes two applies. First give the items another " +
			"category, keep the block of the old one, and apply. Then remove that block, and its ID from the " +
			"`category_ids` of `iru_self_service_category_order`, and apply again.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the category.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the category, 255 characters at most. A new name renames the category in place.",
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 255)},
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Short text about the category. Leaving it out clears it.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"icon": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Name of the SF Symbol of the category. The API cannot set it: a new category gets " +
					"the default icon, and so does one that is deleted and created again.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *selfServiceCategoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *selfServiceCategoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan selfServiceCategoryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	category, err := r.client.CreateSelfServiceCategory(ctx, client.SelfServiceCategoryInput{
		Name: plan.Name.ValueStringPointer(), Description: rawString(plan.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating Self Service category", err.Error())
		return
	}
	// The category exists from here on, so its ID is saved before anything can fail.
	plan.ID, plan.Icon = types.StringValue(category.ID), types.StringValue(category.Icon)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), plan.ID)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *selfServiceCategoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state selfServiceCategoryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	category, err := r.client.GetSelfServiceCategory(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading Self Service category", err.Error())
		return
	}
	if category.BuiltIn() {
		resp.Diagnostics.AddError("Self Service category cannot be managed",
			fmt.Sprintf("%s is the built-in section %q. iru_self_service_category manages only custom categories, "+
				"because Iru does not delete a built-in section.", category.ID, *category.Slug))
		return
	}
	state = selfServiceCategoryFrom(*category)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *selfServiceCategoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state selfServiceCategoryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var changes client.SelfServiceCategoryInput
	if !plan.Name.Equal(state.Name) {
		changes.Name = plan.Name.ValueStringPointer()
	}
	if !plan.Description.Equal(state.Description) {
		changes.Description = rawString(plan.Description)
	}
	if _, err := r.client.UpdateSelfServiceCategory(ctx, state.ID.ValueString(), changes); err != nil {
		resp.Diagnostics.AddError("Error updating Self Service category", err.Error())
		return
	}
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *selfServiceCategoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state selfServiceCategoryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteSelfServiceCategory(ctx, state.ID.ValueString())
	if err == nil || client.IsNotFound(err) {
		return
	}
	detail := err.Error()
	var refusal *client.APIError
	if errors.As(err, &refusal) && refusal.StatusCode == http.StatusConflict {
		detail = "Iru refuses to delete a category while library items use it. Terraform deletes it before it " +
			"updates the items, so this takes two applies: put the category back in the configuration, give the " +
			"items another category and apply. Then remove the category, and its ID from category_ids of " +
			"iru_self_service_category_order, and apply again.\n\n" + detail
	}
	resp.Diagnostics.AddError("Error deleting Self Service category", detail)
}

func (r *selfServiceCategoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *selfServiceCategoryResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func selfServiceCategoryFrom(category client.SelfServiceCategory) selfServiceCategoryResourceModel {
	return selfServiceCategoryResourceModel{
		ID:          types.StringValue(category.ID),
		Name:        types.StringValue(category.Name),
		Description: types.StringPointerValue(category.Description),
		Icon:        types.StringValue(category.Icon),
	}
}
