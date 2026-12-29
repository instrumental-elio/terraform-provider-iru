package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &selfServiceCategoryOrderResource{}
	_ resource.ResourceWithConfigure   = &selfServiceCategoryOrderResource{}
	_ resource.ResourceWithImportState = &selfServiceCategoryOrderResource{}
	_ resource.ResourceWithIdentity    = &selfServiceCategoryOrderResource{}
)

// selfServiceCategoryOrderID is the fixed ID of the one order of the categories.
const selfServiceCategoryOrderID = "self_service_category_order"

var categoryOrderSetting = tenantSetting{
	typeName: "self_service_category_order", id: selfServiceCategoryOrderID,
	title: "Self Service category order", kind: "order of the Self Service categories",
	read: func(ctx context.Context, c *client.Client) (any, error) { return readCategoryOrder(ctx, c) },
}

func NewSelfServiceCategoryOrderResource() resource.Resource {
	return &selfServiceCategoryOrderResource{}
}

// selfServiceCategoryOrderResource adopts the display order of the custom categories.
type selfServiceCategoryOrderResource struct {
	client *client.Client
}

type selfServiceCategoryOrderModel struct {
	ID          types.String   `tfsdk:"id"`
	CategoryIDs []types.String `tfsdk:"category_ids"`
}

func (r *selfServiceCategoryOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + categoryOrderSetting.typeName
}

func (r *selfServiceCategoryOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the display order of the custom categories of Iru Self Service (Iru API v2, " +
			"Preview). Use it once per tenant, because it holds the whole order.\n\n" +
			"The order always exists, so this resource **cannot create it**: import it with the ID `" +
			selfServiceCategoryOrderID + "`. **Destroy only removes it from Terraform state**; the order in Iru is " +
			"left as it is.\n\n" +
			"A custom category that is not in `category_ids`, such as one created in the Iru console, shows in the " +
			"plan as a difference. An apply does not delete it: it puts it after the listed ones, and the " +
			"difference comes back until you add its ID or delete the category.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Always `" + selfServiceCategoryOrderID + "`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"category_ids": schema.ListAttribute{
				ElementType: types.StringType,
				Required:    true,
				MarkdownDescription: "IDs of all custom categories in display order. Leave out the built-in sections, " +
					"which always come first.",
				Validators: []validator.List{listvalidator.UniqueValues(), listvalidator.NoNullValues()},
			},
		},
	}
}

func (r *selfServiceCategoryOrderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *selfServiceCategoryOrderResource) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	categoryOrderSetting.refuseCreate(&resp.Diagnostics, "the plan shows how your configuration changes the current order")
}

func (r *selfServiceCategoryOrderResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	state, err := readCategoryOrder(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Error reading the order of the Self Service categories", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
}

// Update saves the planned list, also when Iru has other custom categories. The next read
// shows those that still exist.
func (r *selfServiceCategoryOrderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan selfServiceCategoryOrderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	categories, err := r.client.ListSelfServiceCategories(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Self Service categories", err.Error())
		return
	}
	order, err := fullCategoryOrder(categories, plan.CategoryIDs)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("category_ids"), "Category cannot be ordered", err.Error())
		return
	}
	if err := r.client.ReorderSelfServiceCategories(ctx, order); err != nil {
		resp.Diagnostics.AddError("Error updating the order of the Self Service categories", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
}

// Delete only removes the order from state. It makes no API call.
func (r *selfServiceCategoryOrderResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Order of the Self Service categories removed from Terraform state only",
		"Removing this resource does not change the order in Iru.")
}

func (r *selfServiceCategoryOrderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *selfServiceCategoryOrderResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func readCategoryOrder(ctx context.Context, c *client.Client) (*selfServiceCategoryOrderModel, error) {
	categories, err := c.ListSelfServiceCategories(ctx)
	if err != nil {
		return nil, err
	}
	// Not nil, because a tenant without custom categories has an empty list, not a null one.
	ids := []types.String{}
	for _, category := range categories {
		if !category.BuiltIn() {
			ids = append(ids, types.StringValue(category.ID))
		}
	}
	return &selfServiceCategoryOrderModel{ID: types.StringValue(selfServiceCategoryOrderID), CategoryIDs: ids}, nil
}

// fullCategoryOrder returns the IDs of all categories: the built-in sections, the listed
// ones, and last the custom ones that are not listed. Those are accepted because an apply
// that removes a category may update the order before it deletes the category.
func fullCategoryOrder(categories []client.SelfServiceCategory, listed []types.String) ([]string, error) {
	var builtIn, custom, wanted []string
	for _, category := range categories {
		if category.BuiltIn() {
			builtIn = append(builtIn, category.ID)
		} else {
			custom = append(custom, category.ID)
		}
	}
	var problems []error
	for _, value := range listed {
		id := value.ValueString()
		wanted = append(wanted, id)
		if slices.Contains(builtIn, id) {
			problems = append(problems, fmt.Errorf("%q is a built-in section, which always comes first: remove it from the list", id))
		} else if !slices.Contains(custom, id) {
			problems = append(problems, fmt.Errorf("there is no Self Service category %q: remove it, or write its ID exactly as Iru does", id))
		}
	}
	unlisted := slices.DeleteFunc(custom, func(id string) bool { return slices.Contains(wanted, id) })
	return slices.Concat(builtIn, wanted, unlisted), errors.Join(problems...)
}
