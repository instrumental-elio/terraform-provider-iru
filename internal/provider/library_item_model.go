package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type libraryItemModel struct {
	ID                      types.String `tfsdk:"id"`
	Type                    types.String `tfsdk:"type"`
	Name                    types.String `tfsdk:"name"`
	IsActive                types.Bool   `tfsdk:"is_active"`
	InstallOnDeviceFamilies types.Set    `tfsdk:"install_on_device_families"`
	CatalogEntryID          types.String `tfsdk:"catalog_entry_id"`
	Label                   types.String `tfsdk:"label"`
	IconID                  types.String `tfsdk:"icon_id"`
	Configuration           types.String `tfsdk:"configuration"`
	SelfService             types.String `tfsdk:"self_service"`
	Liftoff                 types.String `tfsdk:"liftoff"`
	// ConfigurationWO is null everywhere except in the configuration.
	ConfigurationWO        types.String `tfsdk:"configuration_wo"`
	ConfigurationWOVersion types.Int64  `tfsdk:"configuration_wo_version"`
}

// libraryItemFromAPI returns everything Iru holds for item except secrets and
// read-only fields, as after an import. A catalog item has no name: the catalog sets
// it, and a configuration may not.
func libraryItemFromAPI(item *client.LibraryItem) (libraryItemModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	m := libraryItemModel{
		ID:                      types.StringValue(item.ID),
		Type:                    types.StringValue(item.Type),
		Name:                    types.StringValue(item.Name),
		IsActive:                types.BoolValue(item.IsActive),
		InstallOnDeviceFamilies: stringSet(item.InstallOnDeviceFamilies),
		Label:                   types.StringPointerValue(item.Label),
		IconID:                  types.StringPointerValue(item.IconID),
		SelfService:             objectFromAPI("self_service", item.SelfService, &diags),
		Liftoff:                 objectFromAPI("liftoff", item.Liftoff, &diags),
	}
	if item.CatalogReference != nil {
		m.Name = types.StringNull()
		m.CatalogEntryID = types.StringValue(item.CatalogReference.EntryID)
	}
	if item.Manageable() {
		configuration, err := client.StripReadOnly(item.Type, item.Configuration)
		if err != nil {
			diags.AddAttributeError(path.Root("configuration"), "Unexpected response from Iru", err.Error())
		}
		m.Configuration = types.StringValue(string(configuration))
	}
	return m, diags
}

func stringSet(values []string) types.Set {
	elements := make([]attr.Value, len(values))
	for i, value := range values {
		elements[i] = types.StringValue(value)
	}
	return types.SetValueMust(types.StringType, elements)
}

// objectFromAPI returns the JSON object in raw, or null when Iru holds none.
func objectFromAPI(name string, raw json.RawMessage, diags *diag.Diagnostics) types.String {
	if len(raw) == 0 || string(raw) == jsonNull {
		return types.StringNull()
	}
	object, err := client.MergeJSON(raw, nil)
	if err != nil {
		diags.AddAttributeError(path.Root(name), "Unexpected response from Iru", err.Error())
		return types.StringNull()
	}
	return types.StringValue(string(object))
}

// refresh returns the state that follows m, given the item in Iru.
func (m *libraryItemModel) refresh(item *client.LibraryItem) (libraryItemModel, diag.Diagnostics) {
	current, diags := libraryItemFromAPI(item)
	if !m.Type.IsNull() {
		diags.Append(current.keepManaged(*m)...)
		return current, diags
	}
	// Only an import leaves the type out.
	if !item.Manageable() {
		diags.AddError("Library item cannot be managed",
			fmt.Sprintf("The Iru API does not expose the configuration of items of type %q, so item %s "+
				"cannot be imported. Manage it in the Iru console.", item.Type, item.ID))
	}
	return current, diags
}

// keepManaged limits m, as read from Iru, to what prior manages. A JSON attribute
// keeps its prior text while Iru holds the same value for each of its fields. If not,
// it takes the values of Iru for those fields only: another field may hold a value
// that was sent from configuration_wo.
func (m *libraryItemModel) keepManaged(prior libraryItemModel) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ConfigurationWOVersion = prior.ConfigurationWOVersion
	for _, field := range []struct{ prior, current *types.String }{
		{&prior.Label, &m.Label},
		{&prior.IconID, &m.IconID},
	} {
		if field.prior.IsNull() {
			*field.current = types.StringNull()
		}
	}
	current := m.jsonFields()
	for i, field := range prior.jsonFields() {
		value, err := field.refreshed(m.Type.ValueString(), *current[i].value)
		if err != nil {
			diags.AddAttributeError(path.Root(field.name), "Error comparing with Iru", err.Error())
		}
		*current[i].value = value
	}
	return diags
}

// settle completes a plan from the item that Iru returned for it. Planned values are
// kept, and the first one that Iru does not hold gives a warning: an error would make
// Terraform replace the item.
func (m *libraryItemModel) settle(item *client.LibraryItem) diag.Diagnostics {
	// A field that cannot be converted is null, and so is reported as a difference.
	current, _ := libraryItemFromAPI(item)
	m.fillUnknown(current)
	var diags diag.Diagnostics
	difference, err := m.firstDifference(current)
	switch {
	case err != nil:
		diags.AddWarning("Could not compare the library item with Iru", err.Error())
	case difference != "":
		diags.AddWarning("Iru returned a different library item",
			fmt.Sprintf("Item %s was saved, but `%s` in the response of Iru differs from the configuration. "+
				"Run terraform plan to see the difference.", item.ID, difference))
	}
	return diags
}

// fillUnknown takes the values that were not known in the plan m from current.
func (m *libraryItemModel) fillUnknown(current libraryItemModel) {
	if m.ID.IsUnknown() {
		m.ID = current.ID
	}
	if m.CatalogEntryID.IsUnknown() {
		m.CatalogEntryID = current.CatalogEntryID
	}
	if m.Name.IsUnknown() {
		m.Name = current.Name
	}
	if m.IsActive.IsUnknown() {
		m.IsActive = current.IsActive
	}
	if m.InstallOnDeviceFamilies.IsUnknown() {
		m.InstallOnDeviceFamilies = current.InstallOnDeviceFamilies
	}
}

// firstDifference returns the path of the first configured value that current does not
// have, or "".
func (m *libraryItemModel) firstDifference(current libraryItemModel) (string, error) {
	for _, field := range []struct {
		name          string
		want, current attr.Value
	}{
		{"type", m.Type, current.Type},
		{"name", m.Name, current.Name},
		{"is_active", m.IsActive, current.IsActive},
		{"install_on_device_families", m.InstallOnDeviceFamilies, current.InstallOnDeviceFamilies},
		{"catalog_entry_id", m.CatalogEntryID, current.CatalogEntryID},
		{"label", m.Label, current.Label},
		{"icon_id", m.IconID, current.IconID},
	} {
		if !field.want.IsNull() && !field.want.Equal(field.current) {
			return field.name, nil
		}
	}
	held := current.jsonFields()
	for i, field := range m.jsonFields() {
		if mismatch, err := field.mismatch(m.Type.ValueString(), *held[i].value); err != nil || mismatch != "" {
			return mismatch, err
		}
	}
	return "", nil
}

// createInput returns the request that creates m, a plan.
func (m *libraryItemModel) createInput(ctx context.Context, secrets types.String) (client.LibraryItemInput, diag.Diagnostics) {
	in, diags := m.changesFrom(ctx, libraryItemModel{}, secrets)
	in.Type = m.Type.ValueString()
	if isKnown(m.CatalogEntryID) {
		in.CatalogReference = &client.CatalogReference{EntryID: m.CatalogEntryID.ValueString()}
	}
	return in, diags
}

// changesFrom returns the attributes of m, a plan, that prior does not have. A null
// attribute is not managed, so it is never sent.
func (m *libraryItemModel) changesFrom(ctx context.Context, prior libraryItemModel, secrets types.String) (client.LibraryItemInput, diag.Diagnostics) {
	var in client.LibraryItemInput
	var diags diag.Diagnostics
	if changed(m.Name, prior.Name) {
		in.Name = m.Name.ValueStringPointer()
	}
	if changed(m.IsActive, prior.IsActive) {
		in.IsActive = m.IsActive.ValueBoolPointer()
	}
	if changed(m.InstallOnDeviceFamilies, prior.InstallOnDeviceFamilies) {
		diags.Append(m.InstallOnDeviceFamilies.ElementsAs(ctx, &in.InstallOnDeviceFamilies, false)...)
	}
	if changed(m.Label, prior.Label) {
		in.Label = m.Label.ValueStringPointer()
	}
	if changed(m.IconID, prior.IconID) {
		in.IconID = m.IconID.ValueStringPointer()
	}
	in.SelfService = changedJSON(m.SelfService, prior.SelfService)
	in.Liftoff = changedJSON(m.Liftoff, prior.Liftoff)
	var err error
	if in.Configuration, err = m.changedConfiguration(prior, secrets); err != nil {
		diags.AddAttributeError(path.Root("configuration_wo"), "Cannot merge configuration_wo into configuration", err.Error())
	}
	return in, diags
}

// changedConfiguration returns the configuration to send, or nil when neither it nor
// the version of the secrets changed. The secrets always go with it: Iru replaces a
// nested object whole when the field that chooses its kind, such as mode, is sent, and
// then requires its secret. It also replaces arrays whole.
func (m *libraryItemModel) changedConfiguration(prior libraryItemModel, secrets types.String) (json.RawMessage, error) {
	configuration := changedJSON(m.Configuration, prior.Configuration)
	if secrets.IsNull() {
		return configuration, nil
	}
	if configuration == nil && m.ConfigurationWOVersion.Equal(prior.ConfigurationWOVersion) {
		return nil, nil
	}
	return client.MergeJSON(json.RawMessage(m.Configuration.ValueString()), json.RawMessage(secrets.ValueString()))
}

func changed(planned, prior attr.Value) bool { return isKnown(planned) && !planned.Equal(prior) }

func isKnown(value attr.Value) bool { return !value.IsNull() && !value.IsUnknown() }
