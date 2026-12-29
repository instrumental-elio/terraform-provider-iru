package provider

import (
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
)

// libraryItemDescription is the documentation of iru_library_item. The secret fields
// come from the table that the checks use.
func libraryItemDescription() string {
	return "Manages a library item of any type that Iru API v2 can manage, such as an Auto App, " +
		"FileVault or Passport. Custom apps, profiles and scripts have their own resources.\n\n" +
		"~> **Destroying this resource deletes the item from Iru.** So does a change that replaces it: the old item " +
		"is deleted first, and Iru can still refuse the new one. Set `prevent_destroy`, above all on imported items.\n\n" +
		"This resource uses Iru API v2, which Iru labels Preview, so it may change.\n\n" +
		"**What is managed.** Only what you write. A field left out of `configuration`, `self_service` or " +
		"`liftoff` keeps its value in Iru and shows no difference, and removing an attribute only stops managing " +
		"it. A wrong field is refused only at apply, because the API has no dry run for library items.\n\n" +
		"**Types.** The Iru API does not return the configuration of every item. This resource cannot manage the " +
		"others, for example types that have their own resource or that only the Iru console manages. The " +
		"`iru_library_items` data source finds their IDs and marks them with `manageable = false`. " +
		"`windows_custom_script` is not supported either, because the API never returns its script.\n\n" +
		"**Secrets** go in `configuration_wo`, which needs Terraform 1.11 or later and is never stored. It takes " +
		"any ephemeral value: a variable with `ephemeral = true`, or an ephemeral resource of another provider, " +
		"such as one that reads a secret store.\n\n" +
		"- They are sent on create, whenever `configuration` changes, and when `configuration_wo_version` " +
		"changes. Terraform does not notice a changed secret by itself, so change the version with it.\n" +
		"- An import stores everything that Iru returns, except the secrets that the provider knows. A secret " +
		"in free-form configuration, such as a `custom_settings` payload, enters state.\n" +
		"- An import does not show whether the item has a secret. Add it to `configuration_wo` before you change " +
		"`configuration`, because Iru may otherwise clear it. The plan warns about this.\n\n" +
		"The provider knows these secret fields, where `*` stands for every element of an array:\n\n" +
		secretFieldList()
}

func secretFieldList() string {
	var lines []string
	for _, itemType := range client.TypesWithSecrets() {
		lines = append(lines, "- `"+itemType+"`: `"+strings.Join(client.SecretFields(itemType), "`, `")+"`")
	}
	return strings.Join(lines, "\n")
}
