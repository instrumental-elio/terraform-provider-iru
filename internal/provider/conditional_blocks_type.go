package provider

import (
	"context"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.StringTypable                    = conditionalBlocksType{}
	_ basetypes.StringValuableWithSemanticEquals = conditionalBlocksValue{}
	_ xattr.ValidateableAttribute                = conditionalBlocksValue{}
	_ planmodifier.String                        = keepEquivalentBlocks{}
)

// conditionalBlocksType is a JSON string of conditional blocks. Strings that hold
// the same rules are equal, however they are written.
type conditionalBlocksType struct {
	basetypes.StringType
}

func (t conditionalBlocksType) String() string { return "conditionalBlocksType" }

func (t conditionalBlocksType) Equal(o attr.Type) bool {
	other, ok := o.(conditionalBlocksType)
	return ok && t.StringType.Equal(other.StringType)
}

func (t conditionalBlocksType) ValueType(context.Context) attr.Value {
	return conditionalBlocksValue{}
}

func (t conditionalBlocksType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return conditionalBlocksValue{StringValue: in}, nil
}

func (t conditionalBlocksType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	value, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := value.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", value)
	}
	return conditionalBlocksValue{StringValue: stringValue}, nil
}

type conditionalBlocksValue struct {
	basetypes.StringValue
}

func (v conditionalBlocksValue) Type(context.Context) attr.Type { return conditionalBlocksType{} }

func (v conditionalBlocksValue) Equal(o attr.Value) bool {
	other, ok := o.(conditionalBlocksValue)
	return ok && v.StringValue.Equal(other.StringValue)
}

// StringSemanticEquals makes the framework keep the configured text in state when a
// response holds the same rules.
func (v conditionalBlocksValue) StringSemanticEquals(ctx context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	newValue, diags := newValuable.ToStringValue(ctx)
	if diags.HasError() {
		return false, diags
	}
	equal, err := sameBlocks(v.StringValue, newValue)
	if err != nil {
		diags.AddError("Error comparing conditional blocks", err.Error())
	}
	return equal, diags
}

func (v conditionalBlocksValue) ValidateAttribute(_ context.Context, req xattr.ValidateAttributeRequest, resp *xattr.ValidateAttributeResponse) {
	if v.IsNull() || v.IsUnknown() {
		return
	}
	if _, err := client.ParseConditionalBlocks(v.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid conditional blocks", err.Error())
	}
}

func sameBlocks(a, b types.String) (bool, error) {
	blocksA, err := client.ParseConditionalBlocks(a.ValueString())
	if err != nil {
		return false, err
	}
	blocksB, err := client.ParseConditionalBlocks(b.ValueString())
	if err != nil {
		return false, err
	}
	return client.EqualConditionalBlocks(blocksA, blocksB), nil
}

// keepEquivalentBlocks plans the state value when the configuration holds the same
// rules, so that a different spelling is not a change.
type keepEquivalentBlocks struct{}

func (keepEquivalentBlocks) Description(context.Context) string {
	return "Keeps the state value when the configuration holds the same rules."
}

func (m keepEquivalentBlocks) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepEquivalentBlocks) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	// The block IDs in state belong to the old blueprint when blueprint_id changes.
	var planned, prior types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("blueprint_id"), &planned)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("blueprint_id"), &prior)...)
	if resp.Diagnostics.HasError() || !planned.Equal(prior) {
		return
	}
	same, err := sameBlocks(req.StateValue, req.PlanValue)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid conditional blocks", err.Error())
		return
	}
	if same {
		resp.PlanValue = req.StateValue
	}
}
