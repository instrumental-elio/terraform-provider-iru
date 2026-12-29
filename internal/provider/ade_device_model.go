package provider

import (
	"context"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// adeDeviceModel is also a part of the results of iru_ade_devices.
type adeDeviceModel struct {
	ID               types.String `tfsdk:"id"`
	DeviceAssignment types.Object `tfsdk:"device_assignment"`
	UserID           types.String `tfsdk:"user_id"`
	AssetTag         types.String `tfsdk:"asset_tag"`
	TagIDs           types.Set    `tfsdk:"tag_ids"`
	ADELibraryItemID types.String `tfsdk:"ade_library_item_id"`
	SerialNumber     types.String `tfsdk:"serial_number"`
	ADEIntegrationID types.String `tfsdk:"ade_integration_id"`
	DeviceID         types.String `tfsdk:"device_id"`
}

// adeDeviceFrom returns device as Iru has it, also if it has enrolled. An empty list of
// tags is null, as in a configuration without tags.
func adeDeviceFrom(ctx context.Context, device client.ADEDevice) (adeDeviceModel, diag.Diagnostics) {
	m := adeDeviceModel{
		ID:               types.StringValue(device.ID),
		DeviceAssignment: types.ObjectNull(deviceAssignmentTypes),
		UserID:           types.StringPointerValue(device.UserID),
		AssetTag:         types.StringPointerValue(device.AssetTag),
		TagIDs:           types.SetNull(types.StringType),
		ADELibraryItemID: types.StringPointerValue(device.ADELibraryItemID),
		SerialNumber:     types.StringValue(device.Apple.SerialNumber),
		ADEIntegrationID: types.StringValue(device.ADEIntegrationID),
		DeviceID:         types.StringPointerValue(device.DeviceID),
	}
	if device.DeviceAssignment != nil {
		m.DeviceAssignment = deviceAssignmentFromAPI(*device.DeviceAssignment)
	}
	var diags diag.Diagnostics
	if len(device.TagIDs) > 0 {
		m.TagIDs, diags = types.SetValueFrom(ctx, types.StringType, device.TagIDs)
	}
	return m, diags
}

func (m *adeDeviceModel) hasEnrolled() bool { return !m.DeviceID.IsNull() }

// isImport reports whether m, a state, is that of an import that was not read yet. An
// import sets only the ID. Every read sets the serial number, which Iru always has, and
// nothing else writes a first state.
func (m *adeDeviceModel) isImport() bool { return m.SerialNumber.IsNull() }

// keepSettings replaces what a configuration can set by the settings of state.
func (m *adeDeviceModel) keepSettings(state adeDeviceModel) {
	m.DeviceAssignment = state.DeviceAssignment
	m.UserID = state.UserID
	m.AssetTag = state.AssetTag
	m.TagIDs = state.TagIDs
	m.ADELibraryItemID = state.ADELibraryItemID
}

// changesFrom returns the settings of m, a plan, that prior does not have. A cleared one
// is an explicit null, and an empty list for the tags, for which Iru refuses null.
func (m *adeDeviceModel) changesFrom(ctx context.Context, prior adeDeviceModel) (client.ADEDeviceInput, diag.Diagnostics) {
	in := client.ADEDeviceInput{
		UserID:           changedString(prior.UserID, m.UserID),
		AssetTag:         changedString(prior.AssetTag, m.AssetTag),
		ADELibraryItemID: changedString(prior.ADELibraryItemID, m.ADELibraryItemID),
	}
	if !m.DeviceAssignment.Equal(prior.DeviceAssignment) {
		in.DeviceAssignment = deviceAssignmentToAPI(m.DeviceAssignment)
	}
	var diags diag.Diagnostics
	if !m.TagIDs.Equal(prior.TagIDs) {
		tags := []string{}
		if !m.TagIDs.IsNull() {
			diags = m.TagIDs.ElementsAs(ctx, &tags, false)
		}
		in.TagIDs = &tags
	}
	return in, diags
}

// enrolledHelp says what to do with a device that has enrolled. deviceID may be null.
func enrolledHelp(deviceID types.String) string {
	id := "its device ID, the device_id in the data source iru_ade_devices"
	if isKnown(deviceID) {
		id = "its device ID " + deviceID.ValueString()
	}
	return "Iru takes no more changes to this device through ADE, because it has enrolled. Manage it with iru_device " +
		"instead: import it there by " + id + ", and remove its iru_ade_device, which changes nothing in Iru."
}
