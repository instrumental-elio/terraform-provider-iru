package provider

import "github.com/hashicorp/terraform-plugin-framework/types"

// configuredBool returns nil for a null or unknown value. ValueBool would turn an
// attribute the configuration leaves out into false.
func configuredBool(v types.Bool) *bool {
	if v.IsUnknown() {
		return nil
	}
	return v.ValueBoolPointer()
}

// configuredString is configuredBool for strings.
func configuredString(v types.String) *string {
	if v.IsUnknown() {
		return nil
	}
	return v.ValueStringPointer()
}

// boolOrFalse reads a flag the API may leave out of a response.
func boolOrFalse(v *bool) types.Bool { return types.BoolValue(v != nil && *v) }
