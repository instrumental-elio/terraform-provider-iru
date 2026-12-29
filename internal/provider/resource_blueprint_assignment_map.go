package provider

import (
	"context"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &blueprintAssignmentMapResource{}
	_ resource.ResourceWithConfigure   = &blueprintAssignmentMapResource{}
	_ resource.ResourceWithImportState = &blueprintAssignmentMapResource{}
	_ resource.ResourceWithIdentity    = &blueprintAssignmentMapResource{}
	_ resource.ResourceWithModifyPlan  = &blueprintAssignmentMapResource{}
)

func NewBlueprintAssignmentMapResource() resource.Resource { return &blueprintAssignmentMapResource{} }

type blueprintAssignmentMapResource struct {
	client *client.Client
}

type blueprintAssignmentMapModel struct {
	BlueprintID       types.String           `tfsdk:"blueprint_id"`
	AllDevices        types.Set              `tfsdk:"all_devices_library_item_ids"`
	ConditionalBlocks conditionalBlocksValue `tfsdk:"conditional_blocks"`
}

// assignmentMap converts a model without unknown values.
func (m blueprintAssignmentMapModel) assignmentMap(ctx context.Context) (client.AssignmentMap, diag.Diagnostics) {
	var out client.AssignmentMap
	diags := m.AllDevices.ElementsAs(ctx, &out.AllDevices.LibraryItemIDs, false)
	blocks, err := client.ParseConditionalBlocks(m.ConditionalBlocks.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root("conditional_blocks"), "Invalid conditional blocks", err.Error())
	}
	out.ConditionalBlocks = blocks
	return out, diags
}

func blueprintAssignmentMapFrom(blueprint client.BlueprintMap) (*blueprintAssignmentMapModel, error) {
	blocks, err := client.FormatConditionalBlocks(blueprint.AssignmentMap.ConditionalBlocks)
	if err != nil {
		return nil, err
	}
	items := blueprint.AssignmentMap.AllDevices.LibraryItemIDs
	elements := make([]attr.Value, len(items))
	for i, item := range items {
		elements[i] = types.StringValue(item)
	}
	return &blueprintAssignmentMapModel{
		BlueprintID:       types.StringValue(blueprint.ID),
		AllDevices:        types.SetValueMust(types.StringType, elements),
		ConditionalBlocks: conditionalBlocksValue{StringValue: types.StringValue(blocks)},
	}, nil
}

func (r *blueprintAssignmentMapResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_blueprint_assignment_map"
}

func (r *blueprintAssignmentMapResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the complete assignment map of a map blueprint: the library items every " +
			"device gets, and the conditional rules that assign the others.\n\n" +
			"~> **Do not combine** this resource with `iru_blueprint_assignment` on the same blueprint. " +
			"Each would undo the changes of the other. To switch to this resource, take the assignments out of " +
			"state with `terraform state rm` before you delete them from the configuration. Destroying them " +
			"would remove the items from devices.\n\n" +
			"This resource uses Iru API v2, which Iru labels Preview, so it may change.\n\n" +
			"The map decides which apps and profiles devices receive, so the provider protects the one in Iru:\n\n" +
			"- **Create** fails if the blueprint already has a different, non-empty map. Import that map first. " +
			"This includes a blueprint created with `source_id`, which starts with the map of its source.\n" +
			"- **Plan** asks Iru to validate a changed map without saving it. If the token may not do that, the " +
			"plan shows a warning.\n" +
			"- **Update** fails if the map changed in Iru after the plan.\n" +
			"- **Destroy**, or a change of `blueprint_id`, only removes the map from state. The assignments stay in Iru.",
		Attributes: map[string]schema.Attribute{
			"blueprint_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the blueprint. Changing it replaces the resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"all_devices_library_item_ids": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "IDs of the library items that every device gets. Use `[]` for none.",
			},
			"conditional_blocks": schema.StringAttribute{
				Required:   true,
				CustomType: conditionalBlocksType{},
				MarkdownDescription: "Conditional rules as JSON, written with `jsonencode` and the field names of the " +
					"Iru API. Use `jsonencode([])` for none. The order of blocks, branches and conditions matters; " +
					"the order of `library_item_ids` and of an array `value` does not. Empty fields may be " +
					"left out. An unknown field is an error. Iru keeps the `id` of each block and branch you send, and " +
					"generates a new one on every change for each `id` left out, so keep the IDs of an imported map.",
				PlanModifiers: []planmodifier.String{keepEquivalentBlocks{}},
			},
		},
	}
}

func (r *blueprintAssignmentMapResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *blueprintAssignmentMapResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan blueprintAssignmentMapModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	planned, diags := plan.assignmentMap(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, plan.BlueprintID.ValueString(), nil, planned); err != nil {
		resp.Diagnostics.AddError("Error creating blueprint assignment map", err.Error())
		return
	}
	// The map in Iru equals the plan, so the configured JSON text is kept.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.BlueprintID)...)
}

func (r *blueprintAssignmentMapResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state blueprintAssignmentMapModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.BlueprintID)...)
	blueprint, err := r.client.GetBlueprintMap(ctx, state.BlueprintID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading blueprint assignment map", err.Error())
		return
	}
	current, err := blueprintAssignmentMapFrom(*blueprint)
	if err != nil {
		resp.Diagnostics.AddError("Error reading blueprint assignment map", err.Error())
		return
	}
	current.BlueprintID = state.BlueprintID
	// The framework keeps the prior JSON text if the rules are the same.
	resp.Diagnostics.Append(resp.State.Set(ctx, current)...)
}

func (r *blueprintAssignmentMapResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state blueprintAssignmentMapModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	planned, diags := plan.assignmentMap(ctx)
	resp.Diagnostics.Append(diags...)
	prior, diags := state.assignmentMap(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, plan.BlueprintID.ValueString(), &prior, planned); err != nil {
		resp.Diagnostics.AddError("Error updating blueprint assignment map", err.Error())
		return
	}
	// The map in Iru equals the plan, so the configured JSON text is kept.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.BlueprintID)...)
}

// Delete sends nothing: the framework drops the state and the map stays in Iru.
// ModifyPlan has already warned about it.
func (r *blueprintAssignmentMapResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
}

func (r *blueprintAssignmentMapResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("blueprint_id"), path.Root("id"), req, resp)
}

func (r *blueprintAssignmentMapResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}
