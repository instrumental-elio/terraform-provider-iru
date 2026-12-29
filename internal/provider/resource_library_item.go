package provider

import (
	"context"
	"fmt"
	"reflect"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &libraryItemResource{}
	_ resource.ResourceWithConfigure      = &libraryItemResource{}
	_ resource.ResourceWithIdentity       = &libraryItemResource{}
	_ resource.ResourceWithImportState    = &libraryItemResource{}
	_ resource.ResourceWithModifyPlan     = &libraryItemResource{}
	_ resource.ResourceWithValidateConfig = &libraryItemResource{}
)

func NewLibraryItemResource() resource.Resource { return &libraryItemResource{} }

// libraryItemResource manages any library item type of API v2 that has no resource
// of its own.
type libraryItemResource struct {
	client *client.Client
}

func (r *libraryItemResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_library_item"
}

func (r *libraryItemResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a library item of any type that Iru API v2 can manage, such as an Auto App, " +
			"FileVault or Passport. Custom apps, profiles and scripts have their own resources.\n\n" +
			"~> **Destroying this resource deletes the item from Iru.** Set `prevent_destroy` on imported items.\n\n" +
			"This resource uses Iru API v2, which Iru labels Preview, so it may change.\n\n" +
			"**What is managed.** Only what you write. A field left out of `configuration`, `self_service` or " +
			"`liftoff` keeps its value in Iru and shows no difference, and removing an attribute only stops managing " +
			"it. A wrong field is refused only at apply, because the API has no dry run for library items.\n\n" +
			"**Types.** The Iru API does not return the configuration of some types, such as `mac_managed_os`. Manage " +
			"those in the Iru console; the `iru_library_items` data source finds their IDs and marks them with " +
			"`manageable = false`. `windows_custom_script` is not supported, because the API never returns its script.\n\n" +
			"**Secrets** go in `configuration_wo`, which needs Terraform 1.11 or later and is never stored. It takes " +
			"any ephemeral value: a variable with `ephemeral = true`, or an ephemeral resource of another provider, " +
			"such as one that reads a secret store.\n\n" +
			"- They are sent on create, whenever `configuration` changes, and when `configuration_wo_version` " +
			"changes. Terraform does not notice a changed secret by itself, so change the version with it.\n" +
			"- An import stores everything that Iru returns, except the secrets that the provider knows. A secret " +
			"in free-form configuration, such as a `custom_settings` payload, enters state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the library item.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"type": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Type of the item as named by the Iru API, such as `auto_app` or `filevault`. " +
					"Changing it replaces the item. A `legacy_passcode` item can be imported but not created.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Name of the item. Not allowed together with `catalog_entry_id`, because the " +
					"catalog sets the name; it is then null. Use `label` there.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"is_active": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether the item is active.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"install_on_device_families": schema.SetAttribute{
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Device families the item is installed on, such as `mac`.",
				PlanModifiers:       []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"catalog_entry_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "ID of the catalog entry that the item installs, such as the app of an Auto App. " +
					"Required to create an `auto_app`, `tvos_managed_os` or `windows_managed_os`. Changing it " +
					"replaces the item. Removing it changes nothing, but keep it configured: without it the item " +
					"cannot be created again, for example by a replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
			},
			"label": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Label that tells apart items of the same catalog entry.",
			},
			"icon_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "ID of the icon of the item.",
			},
			"configuration": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Settings of the item as a JSON object, written with `jsonencode` and the field " +
					"names of the Iru API. Secrets are refused here and go in `configuration_wo`. Leave out " +
					"what `configuration_wo` sets, instead of writing null; any other null is sent to Iru. An import " +
					"stores every value that Iru returns, except the secrets that the provider knows.\n\n" +
					"  A field left out keeps its value in Iru, with two exceptions. The API replaces a nested " +
					"object as a whole when the field that chooses its kind, such as `mode`, is present, and it " +
					"replaces arrays as a whole. Write those completely.\n\n" +
					"  For `laps`, a user without `id` counts as a new account, so after the item is created add the " +
					"`id` of each user.",
				PlanModifiers: []planmodifier.String{keepEquivalentJSON{}},
			},
			"self_service": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Self Service settings as a JSON object, written with `jsonencode`. " +
					"`jsonencode(null)` takes the item out of Self Service.",
				PlanModifiers: []planmodifier.String{keepEquivalentJSON{}},
			},
			"liftoff": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Liftoff settings as a JSON object, written with `jsonencode`. " +
					"`jsonencode(null)` takes the item out of Liftoff.",
				PlanModifiers: []planmodifier.String{keepEquivalentJSON{}},
			},
			"configuration_wo": schema.StringAttribute{
				Optional:  true,
				WriteOnly: true,
				MarkdownDescription: "The secret fields of `configuration` as a JSON object, written with `jsonencode`. " +
					"They are merged into `configuration` whenever it is sent, and never stored in state. Objects merge by key. " +
					"Arrays of objects merge by position and must have the same length. Put only secrets here, and set " +
					"`configuration_wo_version`. For `laps`, sending `initial_password` sets the stored bootstrap " +
					"password again. Requires Terraform 1.11 or later.",
			},
			"configuration_wo_version": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Version of `configuration_wo`. Terraform cannot see that a secret changed, so " +
					"change this number to send the secrets again. They are also sent on create and whenever " +
					"`configuration` changes. When you add `configuration_wo` to an existing item, it is sent " +
					"only with a new version or a changed `configuration`.",
			},
		},
	}
}

func (r *libraryItemResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *libraryItemResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config libraryItemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.check(plan.CatalogEntryID)...)
	resp.Diagnostics.Append(checkCreatable(config.Type, config.CatalogEntryID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, diags := plan.createInput(ctx, config.ConfigurationWO)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := r.client.CreateLibraryItem(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating library item", redactSecrets(err.Error(), config.ConfigurationWO))
		return
	}
	// The item exists from here on, so its ID is saved before anything can fail.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), item.ID)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, types.StringValue(item.ID))...)
	resp.Diagnostics.Append(plan.settle(item)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *libraryItemResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state libraryItemModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	item, err := r.client.GetLibraryItem(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading library item", err.Error())
		return
	}
	current, diags := state.refresh(item)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &current)...)
}

func (r *libraryItemResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config libraryItemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.check(plan.CatalogEntryID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, diags := plan.changesFrom(ctx, state, config.ConfigurationWO)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := r.update(ctx, state.ID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Error updating library item", redactSecrets(err.Error(), config.ConfigurationWO))
		return
	}
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	resp.Diagnostics.Append(plan.settle(item)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// update sends the changes, or only reads the item when there are none.
func (r *libraryItemResource) update(ctx context.Context, id string, changes client.LibraryItemInput) (*client.LibraryItem, error) {
	if reflect.ValueOf(changes).IsZero() {
		return r.client.GetLibraryItem(ctx, id)
	}
	return r.client.UpdateLibraryItem(ctx, id, changes)
}

func (r *libraryItemResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteLibraryItem(ctx, id.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting library item", err.Error())
	}
}

func (r *libraryItemResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *libraryItemResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}
