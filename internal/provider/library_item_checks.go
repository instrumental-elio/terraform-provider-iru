package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Checks of a library item configuration. They skip unknown values, so they run again
// at apply before any request. Their messages never show a JSON value.

// hasOwnResource returns the name of the resource that manages items of itemType in
// place of iru_library_item, if there is one.
func hasOwnResource(itemType string) (resourceName string, ok bool) {
	resourceName, ok = map[string]string{
		"custom_app":     "iru_custom_app",
		"custom_profile": "iru_custom_profile",
		"custom_script":  "iru_custom_script",
	}[itemType]
	return resourceName, ok
}

const cannotMerge = "Cannot merge configuration_wo into configuration"

func (r *libraryItemResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config libraryItemModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.check(config.CatalogEntryID)...)
}

// check validates m, a configuration. catalogEntryID is the planned one if there is a
// plan, because an item keeps its entry when the configuration leaves it out.
func (m *libraryItemModel) check(catalogEntryID types.String) diag.Diagnostics {
	diags := checkItemType(m.Type)
	diags.Append(checkName(m.Name, catalogEntryID)...)
	if isKnown(m.ConfigurationWO) && m.ConfigurationWOVersion.IsNull() {
		diags.AddAttributeError(path.Root("configuration_wo_version"), "Missing configuration_wo_version",
			"configuration_wo needs configuration_wo_version, a number to change whenever the secrets change.")
	}
	diags.Append(m.checkJSON()...)
	return diags
}

func checkName(name, catalogEntryID types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	if isKnown(name) && isKnown(catalogEntryID) {
		diags.AddAttributeError(path.Root("name"), "Name set on a catalog item",
			"The catalog sets the name of an item with catalog_entry_id. Remove name, and use label to tell items apart.")
	}
	return diags
}

func checkItemType(itemType types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	if name, ok := hasOwnResource(itemType.ValueString()); ok {
		diags.AddAttributeError(path.Root("type"), "Type with its own resource",
			fmt.Sprintf("Manage items of type %s with %s.", itemType.ValueString(), name))
	}
	if itemType.ValueString() == "windows_custom_script" {
		diags.AddAttributeError(path.Root("type"), "Unsupported type",
			"Items of type windows_custom_script cannot be managed, because the Iru API never returns its script.")
	}
	return diags
}

func (m *libraryItemModel) checkJSON() diag.Diagnostics {
	var diags diag.Diagnostics
	for _, field := range append(m.jsonFields(), jsonField{"configuration_wo", &m.ConfigurationWO}) {
		if !isKnown(*field.value) {
			continue
		}
		// null turns off a feature. It means nothing for a configuration.
		if strings.TrimSpace(field.value.ValueString()) == jsonNull && (field.name == "self_service" || field.name == "liftoff") {
			continue
		}
		object, err := client.MergeJSON(json.RawMessage(field.value.ValueString()), nil)
		if err == nil && object == nil {
			err = errors.New("not a JSON object")
		}
		if err != nil {
			diags.AddAttributeError(path.Root(field.name), "Invalid JSON",
				fmt.Sprintf("%s must be a JSON object, written with jsonencode: %s.", field.name, err))
		}
	}
	if !diags.HasError() {
		diags.Append(m.checkSecrets()...)
		diags.Append(m.checkMerge()...)
	}
	return diags
}

// checkSecrets refuses secrets in configuration, which is stored in state.
func (m *libraryItemModel) checkSecrets() diag.Diagnostics {
	var diags diag.Diagnostics
	if !isKnown(m.Type) || !isKnown(m.Configuration) {
		return diags
	}
	paths, err := client.SecretPaths(m.Type.ValueString(), json.RawMessage(m.Configuration.ValueString()))
	if err != nil {
		diags.AddAttributeError(path.Root("configuration"), "Invalid JSON", err.Error())
	}
	if len(paths) > 0 {
		diags.AddAttributeError(path.Root("configuration"), "Secret in configuration",
			fmt.Sprintf("configuration is stored in state, so it cannot hold a secret. Move to configuration_wo: %s.",
				strings.Join(paths, ", ")))
	}
	return diags
}

// checkMerge refuses secrets that cannot be merged into configuration, and a null in
// configuration for one of them. Iru then holds the secret, so a read would store it,
// and no plan would be empty again.
func (m *libraryItemModel) checkMerge() diag.Diagnostics {
	var diags diag.Diagnostics
	if !isKnown(m.Configuration) || !isKnown(m.ConfigurationWO) {
		return diags
	}
	configuration, secrets := json.RawMessage(m.Configuration.ValueString()), json.RawMessage(m.ConfigurationWO.ValueString())
	_, err := client.MergeJSON(configuration, secrets)
	var paths []string
	if err == nil {
		paths, err = client.ReplacedNulls(configuration, secrets)
	}
	if err != nil {
		diags.AddAttributeError(path.Root("configuration_wo"), cannotMerge, err.Error())
	}
	if len(paths) > 0 {
		diags.AddAttributeError(path.Root("configuration"), "Null in configuration for a secret",
			fmt.Sprintf("Leave out of configuration what configuration_wo sets, instead of writing null: %s.",
				strings.Join(paths, ", ")))
	}
	return diags
}

// warnOfMissingSecrets warns when a changed configuration is sent without the secrets
// that the item may have: Iru never returns them, so nothing else shows that they are
// missing, and Iru may clear them. m is the plan of an item that exists.
func (m *libraryItemModel) warnOfMissingSecrets(prior, config *libraryItemModel) diag.Diagnostics {
	var diags diag.Diagnostics
	fields := client.SecretFields(m.Type.ValueString())
	unchanged := m.Configuration.IsNull() || sameJSON(m.Configuration, prior.Configuration)
	if unchanged || len(fields) == 0 || !config.ConfigurationWO.IsNull() {
		return diags
	}
	diags.AddAttributeWarning(path.Root("configuration_wo"), "Secrets may be cleared",
		fmt.Sprintf("The configuration of this item changes, and its type can have secrets that Terraform does "+
			"not know: %s. Add those that the item uses to configuration_wo. Otherwise Iru may clear them.",
			strings.Join(fields, ", ")))
	return diags
}

// checkCreatable refuses to create what Iru would refuse. catalogEntryID is the
// configured one.
func checkCreatable(itemType, catalogEntryID types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	switch itemType.ValueString() {
	case "legacy_passcode":
		diags.AddAttributeError(path.Root("type"), "Type cannot be created",
			"An item of type legacy_passcode can be imported and updated, but cannot be created.")
	case "auto_app", "tvos_managed_os", "windows_managed_os":
		if catalogEntryID.IsNull() {
			diags.AddAttributeError(path.Root("catalog_entry_id"), "Missing catalog_entry_id",
				fmt.Sprintf("A new item of type %s needs catalog_entry_id.", itemType.ValueString()))
		}
	}
	return diags
}

// ModifyPlan refuses what Iru would refuse, and plans no name for a catalog item.
func (r *libraryItemResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var prior, plan, config *libraryItemModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || plan == nil {
		return
	}
	catalogEntryID := plan.CatalogEntryID
	// Terraform plans a replacement twice, the second time without the prior state. In
	// the first, an entry that is not configured is still the one of the old item.
	if prior == nil || !plan.Type.Equal(prior.Type) {
		resp.Diagnostics.Append(checkCreatable(plan.Type, config.CatalogEntryID)...)
		catalogEntryID = config.CatalogEntryID
	} else {
		resp.Diagnostics.Append(plan.warnOfMissingSecrets(prior, config)...)
	}
	resp.Diagnostics.Append(checkName(config.Name, catalogEntryID)...)
	if config.Name.IsNull() && isKnown(catalogEntryID) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("name"), types.StringNull())...)
	}
}
