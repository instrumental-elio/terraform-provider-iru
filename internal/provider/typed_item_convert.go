package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Conversions between the model of a typed library item and the API.

const unexpectedResponse = "Unexpected response from Iru"

// typedItemInput returns the whole of m, without its type.
func typedItemInput[M any, P typedItemModel[M]](ctx context.Context, m *M) (client.LibraryItemInput, diag.Diagnostics) {
	in, diags := P(m).input(ctx)
	common := P(m).common()
	in.Name = common.Name.ValueStringPointer()
	in.IsActive = common.IsActive.ValueBoolPointer()
	return in, diags
}

// loadTypedItem returns item as a model, as after an import.
func loadTypedItem[M any, P typedItemModel[M]](ctx context.Context, item *client.LibraryItem) (*M, diag.Diagnostics) {
	var diags diag.Diagnostics
	m := new(M)
	itemType := P(m).itemType()
	if item.Type != itemType {
		diags.AddError("Library item of another type",
			fmt.Sprintf("Item %s is of type %q, so iru_%s cannot manage it.", item.ID, item.Type, itemType))
		return nil, diags
	}
	if !item.Manageable() {
		diags.AddError(unexpectedResponse, fmt.Sprintf("Item %s came without its configuration.", item.ID))
		return nil, diags
	}
	*P(m).common() = typedItem{
		ID: types.StringValue(item.ID), Name: types.StringValue(item.Name), IsActive: types.BoolValue(item.IsActive),
	}
	diags.Append(P(m).load(ctx, item)...)
	return m, diags
}

// changedInput returns the fields of planned that prior does not have. Of the
// configuration it keeps only the changed fields; the other objects stay whole.
func changedInput(planned, prior client.LibraryItemInput) client.LibraryItemInput {
	if equalPointers(planned.Name, prior.Name) {
		planned.Name = nil
	}
	if equalPointers(planned.IsActive, prior.IsActive) {
		planned.IsActive = nil
	}
	if slices.Equal(planned.InstallOnDeviceFamilies, prior.InstallOnDeviceFamilies) {
		planned.InstallOnDeviceFamilies = nil
	}
	for _, field := range []struct{ planned, prior *json.RawMessage }{
		{&planned.IconID, &prior.IconID},
		{&planned.Configuration, &prior.Configuration},
		{&planned.SelfService, &prior.SelfService},
		{&planned.Liftoff, &prior.Liftoff},
	} {
		if client.EqualJSON(*field.planned, *field.prior) {
			*field.planned = nil
		}
	}
	planned.Configuration = changedFields(planned.Configuration, prior.Configuration)
	return planned
}

// changedFields returns the top-level fields of planned that prior does not have, each one
// whole. So an app does not send its installer again with every change. What is not an
// object is returned as it is.
func changedFields(planned, prior json.RawMessage) json.RawMessage {
	var fields, priorFields map[string]json.RawMessage
	if json.Unmarshal(planned, &fields) != nil || json.Unmarshal(prior, &priorFields) != nil {
		return planned
	}
	maps.DeleteFunc(fields, func(name string, value json.RawMessage) bool {
		return client.EqualJSON(value, priorFields[name])
	})
	changed, err := json.Marshal(fields)
	if err != nil {
		return planned
	}
	return changed
}

func equalPointers[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// warnOfDifference compares plan with item, which Iru returned for it. The plan stays in
// state, and the first difference gives a warning: an error would make Terraform replace
// a new item.
func warnOfDifference[M any, P typedItemModel[M]](ctx context.Context, plan *M, item *client.LibraryItem) diag.Diagnostics {
	var warnings diag.Diagnostics
	current, diags := loadTypedItem[M, P](ctx, item)
	if diags.HasError() {
		warnings.AddWarning("Could not compare the library item with Iru", diags.Errors()[0].Detail())
		return warnings
	}
	P(current).keepEquivalent(plan)
	want, diags := typedItemInput[M, P](ctx, plan)
	got, more := typedItemInput[M, P](ctx, current)
	if diags.Append(more...); diags.HasError() {
		return diags
	}
	difference, err := inputDifference(want, got)
	switch {
	case err != nil:
		warnings.AddWarning("Could not compare the library item with Iru", err.Error())
	case difference != "":
		warnings.AddWarning("Iru returned a different library item",
			fmt.Sprintf("Item %s was saved, but `%s` in the response of Iru differs from the configuration. "+
				"Run terraform plan to see the difference.", item.ID, difference))
	}
	return warnings
}

// inputDifference returns the path of the first field of want that got does not have, or
// "". The fields of the API configuration are attributes of the resource itself.
func inputDifference(want, got client.LibraryItemInput) (string, error) {
	wanted, err := json.Marshal(want)
	if err != nil {
		return "", err
	}
	actual, err := json.Marshal(got)
	if err != nil {
		return "", err
	}
	pointer, err := client.FirstMismatch(wanted, actual)
	return strings.TrimPrefix(strings.TrimPrefix(pointer, "/configuration"), "/"), err
}

// atBody reports whether pointer, a JSON Pointer, is at or inside a body of M.
func atBody[M any, P typedItemModel[M]](pointer string) bool {
	bodies := P(new(M)).bodies()
	return slices.ContainsFunc(strings.Split(pointer, "/"), func(field string) bool {
		_, isBody := bodies[field]
		return isBody
	})
}

// hideBodies returns the message of err without the bodies of models, which the API may
// quote. They are searched without their outer whitespace, which a quote may lack. A detail
// about a body is left out, because it may quote only a part of it.
func hideBodies[M any, P typedItemModel[M]](err error, models ...*M) string {
	var texts []string
	for _, m := range models {
		for _, body := range slices.Concat(slices.Collect(maps.Values(P(m).bodies()))...) {
			if text := strings.TrimSpace(body.ValueString()); text != "" {
				texts = append(texts, text)
			}
		}
	}
	return redactValues(client.ErrorHidingDetails(err, atBody[M, P]), texts)
}

// errorWithoutBodies is an error with the message of hideBodies.
type errorWithoutBodies struct {
	error
	message string
}

func (e errorWithoutBodies) Error() string { return e.message }

func (e errorWithoutBodies) Unwrap() error { return e.error }

// rawString returns value as JSON. A null value is an explicit null.
func rawString(value types.String) json.RawMessage {
	raw, _ := json.Marshal(value.ValueStringPointer()) // a string always encodes
	return raw
}

// nestedToAPI returns object as JSON through T, a struct with tfsdk and json tags. A
// null object is an explicit null.
func nestedToAPI[T any](ctx context.Context, object types.Object) (json.RawMessage, diag.Diagnostics) {
	if object.IsNull() {
		return json.RawMessage(jsonNull), nil
	}
	var value T
	diags := object.As(ctx, &value, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}
	raw, err := json.Marshal(value)
	if err != nil {
		diags.AddError("Error encoding a nested object", err.Error())
	}
	return raw, diags
}

// nestedFromAPI is the reverse of nestedToAPI. A missing document is a null object.
func nestedFromAPI[T any](ctx context.Context, raw json.RawMessage, attrTypes map[string]attr.Type) (types.Object, diag.Diagnostics) {
	if len(raw) == 0 || string(raw) == jsonNull {
		return types.ObjectNull(attrTypes), nil
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		var diags diag.Diagnostics
		diags.AddError(unexpectedResponse, err.Error())
		return types.ObjectNull(attrTypes), diags
	}
	return types.ObjectValueFrom(ctx, attrTypes, value)
}
