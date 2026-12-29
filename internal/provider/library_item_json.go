package provider

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The JSON attributes of a library item. In the plan, equal documents may be spelled
// differently. Against Iru, a document matches when Iru has all of its fields.

const jsonNull = "null"

var _ planmodifier.String = keepEquivalentJSON{}

type jsonField struct {
	name  string
	value *types.String
}

// jsonFields returns the JSON attributes that Iru returns, always in the same order.
func (m *libraryItemModel) jsonFields() []jsonField {
	return []jsonField{
		{"configuration", &m.Configuration},
		{"self_service", &m.SelfService},
		{"liftoff", &m.Liftoff},
	}
}

// mismatch returns the path of the first value in f that current, from Iru, does not
// have, or "". Read-only fields do not count, and a null f manages nothing.
func (f jsonField) mismatch(itemType string, current types.String) (string, error) {
	if f.value.IsNull() {
		return "", nil
	}
	want := json.RawMessage(f.value.ValueString())
	if f.name == "configuration" {
		var err error
		if want, err = client.StripReadOnly(itemType, want); err != nil {
			return "", err
		}
	}
	pointer, err := client.FirstMismatch(want, json.RawMessage(current.ValueString()))
	if err != nil || pointer == "" {
		return "", err
	}
	return f.name + strings.TrimSuffix(pointer, "/"), nil
}

// refreshed returns the value of f after a read: f itself while current, from Iru, has
// all of its fields, or else the values that current has for them.
func (f jsonField) refreshed(itemType string, current types.String) (types.String, error) {
	mismatch, err := f.mismatch(itemType, current)
	if err != nil || mismatch == "" {
		return *f.value, err
	}
	if current.IsNull() {
		return current, nil
	}
	managed, err := client.ProjectJSON(json.RawMessage(f.value.ValueString()), json.RawMessage(current.ValueString()))
	return types.StringValue(string(managed)), err
}

// changedJSON returns the planned document, or nil when it is not managed or prior
// holds the same one.
func changedJSON(planned, prior types.String) json.RawMessage {
	if planned.IsNull() || sameJSON(planned, prior) {
		return nil
	}
	return json.RawMessage(planned.ValueString())
}

// sameJSON reports whether a and b hold the same document. Unlike a comparison with
// Iru, it tells a null field from a missing one: adding a null clears a field.
func sameJSON(a, b types.String) bool {
	return a.IsNull() == b.IsNull() && canonicalText(a) == canonicalText(b)
}

// canonicalText returns text that is not a JSON object as it is, without the spaces
// around it.
func canonicalText(value types.String) string {
	text := strings.TrimSpace(value.ValueString())
	if object, err := client.MergeJSON(json.RawMessage(text), nil); err == nil {
		return string(object)
	}
	return text
}

// keepEquivalentJSON plans the state value when the configuration holds the same
// document, so that a different spelling is not a change.
type keepEquivalentJSON struct{}

func (keepEquivalentJSON) Description(context.Context) string {
	return "Keeps the state value when the configuration holds the same JSON."
}

func (m keepEquivalentJSON) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepEquivalentJSON) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.PlanValue.IsUnknown() && sameJSON(req.StateValue, req.PlanValue) {
		resp.PlanValue = req.StateValue
	}
}
