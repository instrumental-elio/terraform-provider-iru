package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The text of scripts. Iru may strip the whitespace around it, so that never counts as a
// difference.

var _ planmodifier.String = keepEquivalentScript{}

// scriptAttribute returns an optional or a required script.
func scriptAttribute(required bool, description string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            required,
		Optional:            !required,
		MarkdownDescription: description + " Leading and trailing whitespace is ignored in comparisons.",
		Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		PlanModifiers:       []planmodifier.String{keepEquivalentScript{}},
	}
}

// sameScript reports whether a and b are both null or the same script.
func sameScript(a, b types.String) bool {
	return a.IsNull() == b.IsNull() && a.IsUnknown() == b.IsUnknown() &&
		strings.TrimSpace(a.ValueString()) == strings.TrimSpace(b.ValueString())
}

// keepScript returns prior if current is the same script, and current otherwise.
func keepScript(prior, current types.String) types.String {
	if sameScript(prior, current) {
		return prior
	}
	return current
}

// keepEquivalentScript plans the state value when the configuration holds the same script.
type keepEquivalentScript struct{}

func (keepEquivalentScript) Description(context.Context) string {
	return "Keeps the state value when only the whitespace around the script differs."
}

func (m keepEquivalentScript) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepEquivalentScript) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	resp.PlanValue = keepScript(req.StateValue, req.PlanValue)
}
