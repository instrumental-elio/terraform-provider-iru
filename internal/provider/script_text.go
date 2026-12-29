package provider

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// scriptAttribute returns an optional or a required script. Whitespace around it counts:
// Iru stores a script exactly as sent.
func scriptAttribute(required bool, description string) schema.StringAttribute {
	return schema.StringAttribute{
		Required: required,
		Optional: !required,
		MarkdownDescription: description + " Iru stores it exactly as written, so whitespace at the start or the end " +
			"is a difference too.",
		Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
	}
}
