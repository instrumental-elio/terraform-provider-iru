package provider

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The life cycle of the resources for a single type of library item. They declare the
// whole item: an attribute left out of the configuration is cleared in Iru.

// typedItem holds the attributes that every type has. Models embed it.
type typedItem struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	IsActive types.Bool   `tfsdk:"is_active"`
}

func (m *typedItem) common() *typedItem { return m }

// typedItemModel is a pointer to M, the model of a resource. M embeds typedItem, which
// provides common.
type typedItemModel[M any] interface {
	*M
	common() *typedItem
	// itemType is the type in the API, and the resource name without its prefix.
	itemType() string
	// input returns the whole item except what common holds and the type. What is not set
	// is an explicit null, and a field that the type does not have is nil. It returns the
	// device families in a fixed order.
	input(ctx context.Context) (client.LibraryItemInput, diag.Diagnostics)
	// load takes from item, as Iru returned it, everything except what common holds.
	load(ctx context.Context, item *client.LibraryItem) diag.Diagnostics
	// keepEquivalent takes the values of prior that mean the same but are written
	// differently.
	keepEquivalent(prior *M)
	// bodies returns the texts that no error may show, by the name of their field in the
	// API. It names every field that can hold one, even if it is not set.
	bodies() map[string][]types.String
}

// typedItemAttributes returns own together with the attributes of typedItem.
func typedItemAttributes(own map[string]schema.Attribute) map[string]schema.Attribute {
	out := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Unique identifier of the library item.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"name": schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "Name of the item, 256 characters at most.",
			Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 256)},
		},
		"is_active": schema.BoolAttribute{
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(true),
			MarkdownDescription: "Whether the item is active. Defaults to `true`.",
		},
	}
	maps.Copy(out, own)
	return out
}

// itemNoun turns an item type into words, as in "custom script".
func itemNoun(itemType string) string { return strings.ReplaceAll(itemType, "_", " ") }

// typedItemResource is the part that these resources share. A resource embeds it and
// adds its schema and its validation.
type typedItemResource[M any, P typedItemModel[M]] struct {
	client *client.Client
}

func (r *typedItemResource[M, P]) itemType() string { return P(new(M)).itemType() }

func (r *typedItemResource[M, P]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.itemType()
}

func (r *typedItemResource[M, P]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *typedItemResource[M, P]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, diags := typedItemInput[M, P](ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	in.Type = r.itemType()
	item, err := r.client.CreateLibraryItem(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating "+itemNoun(r.itemType()), hideBodies[M, P](err, &plan))
		return
	}
	// The item exists from here on, so its ID is saved before anything can fail.
	id := types.StringValue(item.ID)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, id)...)
	P(&plan).common().ID = id
	resp.Diagnostics.Append(warnOfDifference[M, P](ctx, &plan, item)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *typedItemResource[M, P]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := P(&state).common().ID
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, id)...)
	item, err := r.client.GetLibraryItem(ctx, id.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading "+itemNoun(r.itemType()), hideBodies[M, P](err, &state))
		return
	}
	current, diags := loadTypedItem[M, P](ctx, item)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	P(current).keepEquivalent(&state)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, P(current).common().ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, current)...)
}

func (r *typedItemResource[M, P]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	planned, diags := typedItemInput[M, P](ctx, &plan)
	resp.Diagnostics.Append(diags...)
	prior, diags := typedItemInput[M, P](ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := P(&state).common().ID
	item, err := updateLibraryItem(ctx, r.client, id.ValueString(), changedInput(planned, prior))
	if err != nil {
		resp.Diagnostics.AddError("Error updating "+itemNoun(r.itemType()), hideBodies[M, P](err, &plan, &state))
		return
	}
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, id)...)
	resp.Diagnostics.Append(warnOfDifference[M, P](ctx, &plan, item)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *typedItemResource[M, P]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteLibraryItem(ctx, P(&state).common().ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting "+itemNoun(r.itemType()), hideBodies[M, P](err, &state))
	}
}

func (r *typedItemResource[M, P]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *typedItemResource[M, P]) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}
