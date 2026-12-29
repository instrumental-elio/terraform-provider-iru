package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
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
	_ resource.Resource                = &adeDeviceResource{}
	_ resource.ResourceWithConfigure   = &adeDeviceResource{}
	_ resource.ResourceWithIdentity    = &adeDeviceResource{}
	_ resource.ResourceWithImportState = &adeDeviceResource{}
)

// unpadded matches text without space around it. The length has its own check.
var unpadded = regexp.MustCompile(`(?s)^(\S(.*\S)?)?$`)

func NewADEDeviceResource() resource.Resource { return &adeDeviceResource{} }

// adeDeviceResource adopts a device that Apple Business Manager assigned to Iru, until the
// device enrolls. Iru then refuses changes, and iru_device manages it.
type adeDeviceResource struct {
	client *client.Client
}

func (r *adeDeviceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ade_device"
}

func (r *adeDeviceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	readOnly := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: description,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	optionalID := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: description,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Prepares a device of Automated Device Enrollment (ADE) that has not enrolled yet: its " +
			"blueprint, user, asset tag and tags apply when it enrolls (Iru API v2, Preview).\n\n" +
			"Devices come from Apple Business Manager, so this resource **cannot create them**: import one by its ADE " +
			"device ID, which `iru_ade_devices` finds by serial number. **Destroy only removes the device from " +
			"Terraform state**; nothing changes in Iru. If a device is gone from Iru, the plan shows it as one to add, and " +
			"the apply fails: remove its block, and its `import` block if it is still there.\n\n" +
			"~> **Use it only until the device enrolls.** From then on Iru refuses changes through ADE, and " +
			"`iru_device` manages the device. A plan then shows a warning and keeps the settings as they are in the " +
			"state. If your configuration equals them, there is nothing to apply. **If it differs, the difference " +
			"stays, and its apply fails** until you remove this resource. So import the device into `iru_device` by " +
			"its `device_id`, and remove this resource. An enrolled device cannot be imported here.\n\n" +
			"Every setting is declared: one that you leave out is cleared in Iru. When `device_assignment` or " +
			"`ade_library_item_id` changes, Iru sends a new enrollment profile to Apple in the background. The apply " +
			"does not wait for it; see `last_assignment_result` in `iru_ade_devices` for the result.",
		Attributes: map[string]schema.Attribute{
			"id": readOnly("ADE device ID. It is not the `device_id` of the enrolled device."),
			"device_assignment": deviceAssignmentAttribute("How the device gets its blueprint when it enrolls. If its " +
				"blueprint was deleted, Iru has none, and the plan shows yours as a change."),
			"user_id": optionalID("ID of the user of the device (see `iru_user`). Leave it out for no user."),
			"asset_tag": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Asset tag, 128 characters at most, without space at its start or end. Leave it " +
					"out for none.",
				Validators: []validator.String{
					stringvalidator.UTF8LengthBetween(1, 128),
					stringvalidator.RegexMatches(unpadded, "must not start or end with a space"),
				},
			},
			"tag_ids": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "IDs of all tags of the device (see `iru_tag`). Leave it out for no tags.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"ade_library_item_id": optionalID("ID of an active ADE library item to use instead of the one on the " +
				"blueprint. Leave it out to use that of the blueprint."),
			"serial_number":      readOnly("Serial number."),
			"ade_integration_id": readOnly("ID of the `iru_ade_integration` that the device came from."),
			"device_id": readOnly("ID of the enrolled device, for the import into `iru_device`. Null until the device " +
				"enrolls."),
		},
	}
}

func (r *adeDeviceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *adeDeviceResource) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("iru_ade_device cannot create devices",
		"Devices come from Apple Business Manager. Import one that has not enrolled instead, with an import block or "+
			"`terraform import iru_ade_device.<name> <ADE device id>`; the data source iru_ade_devices finds the ID by "+
			"serial number. If the device was in the state before, Iru no longer has it: remove it from the "+
			"configuration.")
}

// Read keeps the settings of the state once the device has enrolled, so that an enrollment
// never blocks the plans of others. An import has no settings to keep, so it is refused.
func (r *adeDeviceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state adeDeviceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	device, err := r.client.GetADEDevice(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading ADE device", err.Error())
		return
	}
	current, diags := adeDeviceFrom(ctx, *device)
	resp.Diagnostics.Append(diags...)
	if current.hasEnrolled() {
		if state.isImport() {
			resp.Diagnostics.AddError("Cannot import an enrolled ADE device", enrolledHelp(current.DeviceID))
			return
		}
		current.keepSettings(state)
		resp.Diagnostics.AddWarning("The ADE device has enrolled",
			enrolledHelp(current.DeviceID)+" Until then, the state keeps the last settings from before the enrollment.")
	}
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, current.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &current)...)
}

func (r *adeDeviceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state adeDeviceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.hasEnrolled() {
		resp.Diagnostics.AddError("Cannot change an enrolled ADE device", enrolledHelp(state.DeviceID))
		return
	}
	changes, diags := plan.changesFrom(ctx, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.UpdateADEDevice(ctx, state.ID.ValueString(), changes)
	var refusal *client.APIError
	if errors.As(err, &refusal) && refusal.StatusCode == http.StatusConflict {
		resp.Diagnostics.AddError("Error updating ADE device", conflictHelp+"\n\n"+err.Error())
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error updating ADE device", err.Error())
		return
	}
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete only removes the device from state. It makes no API call.
func (r *adeDeviceResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("ADE device removed from Terraform state only",
		"The device and its settings are unchanged in Iru.")
}

func (r *adeDeviceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *adeDeviceResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}
