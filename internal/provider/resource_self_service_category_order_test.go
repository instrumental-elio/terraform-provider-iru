package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const categoryOrderType typedResource = "iru_self_service_category_order"

const (
	orderID = "self_service_category_order"
)

func listCategories() itemRequest { return itemRequest{"GET", categoriesPath, ""} }

// orderOf is a configuration of the order. An ID may be unknown or nil.
func orderOf(ids ...any) attrs {
	elements := []tftypes.Value{}
	for _, id := range ids {
		elements = append(elements, tftypes.NewValue(tftypes.String, id))
	}
	return attrs{"category_ids": elements}
}

func orderState(ids ...any) attrs { return orderOf(ids...).with(attrs{"id": orderID}) }

func TestCategoryOrder_Import(t *testing.T) {
	api := newCategoryServer(category("c9", "Work"), category("c1", "Tools"))
	tf := categoryOrderType.terraform(t, api)
	imported, diags := tf.importByID(orderID)
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(orderState("c9", "c1")))
	tf.expectSettled(orderState("c9", "c1"), orderOf("c9", "c1"))
	api.expectRequests(t, listCategories(), listCategories())
	tf.expectReadsTwice(t, tf.importState(&tfprotov6.ImportResourceStateRequest{TypeName: tf.typeName, ID: orderID}),
		attrs{"id": orderID})
}

// A tenant without custom categories has an empty order, which is not null.
func TestCategoryOrder_Empty(t *testing.T) {
	tf := categoryOrderType.terraform(t, newCategoryServer())
	expectNoDiagnostics(t, tf.validate(orderOf()))
	imported, diags := tf.importByID(orderID)
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(orderState()))
	tf.expectSettled(orderState(), orderOf())
}

func TestCategoryOrder_Update(t *testing.T) {
	api := newCategoryServer(category("c1", "Tools"), category("c2", "Work"), category("c3", "Lab"))
	tf := categoryOrderType.terraform(t, api)
	prior, config := orderState("c1", "c2", "c3"), orderOf("c3", "c1", "c2")
	if tf.replaces(prior, config) {
		t.Error("a new order replaces the resource")
	}
	updated, diags := tf.apply(prior, config)
	expectNoDiagnostics(t, diags)
	expectValue(t, updated, tf.value(orderState("c3", "c1", "c2")))
	api.expectRequests(t, listCategories(), reorderCategories("recommended", "all", "c3", "c1", "c2"))
	tf.expectSettled(orderState("c3", "c1", "c2"), config)
}

// An apply creates category c1, which takes the place of c8 in the order. Terraform may
// delete c8 before or after it updates the order.
func TestCategoryOrder_AddAndRemoveInOneApply(t *testing.T) {
	t.Run("deleted before the order", func(t *testing.T) {
		expectAddAndRemove(t, true, reorderCategories("recommended", "all", "c1", "c9"))
	})
	t.Run("deleted after the order", func(t *testing.T) {
		expectAddAndRemove(t, false, reorderCategories("recommended", "all", "c1", "c9", "c8"))
	})
}

func expectAddAndRemove(t *testing.T, deleteFirst bool, want itemRequest) {
	t.Helper()
	api := newCategoryServer(category("c8", "Old"), category("c9", "Work"))
	categories, order := categoryType.terraform(t, api), categoryOrderType.terraform(t, api)
	remove := func() {
		_, diags := categories.destroy(attrs{"id": "c8", "name": "Old", "icon": "app"})
		expectNoDiagnostics(t, diags)
	}
	prior, config := orderState("c8", "c9"), orderOf("c1", "c9")
	expectValue(t, order.plan(prior, orderOf(unknown, "c9")), order.value(orderState(unknown, "c9")))
	if deleteFirst {
		remove()
	}
	_, diags := categories.apply(nil, toolsConfig)
	expectNoDiagnostics(t, diags)
	api.requests = nil
	updated, diags := order.apply(prior, config)
	expectNoDiagnostics(t, diags)
	expectValue(t, updated, order.value(orderState("c1", "c9")))
	api.expectRequests(t, listCategories(), want)
	if !deleteFirst {
		remove()
	}
	order.expectSettled(orderState("c1", "c9"), config)
}

func TestCategoryOrder_ConsoleCategory(t *testing.T) {
	api := newCategoryServer(category("c7", "From the console"), category("c1", "Tools"))
	tf := categoryOrderType.terraform(t, api)
	drifted := orderState("c7", "c1")
	expectValue(t, tf.read(orderState("c1")), tf.value(drifted))
	expectValue(t, tf.plan(drifted, orderOf("c1")), tf.value(orderState("c1")))
	api.expectRequests(t, listCategories())

	updated, diags := tf.apply(drifted, orderOf("c1"))
	expectNoDiagnostics(t, diags)
	expectValue(t, updated, tf.value(orderState("c1")))
	api.expectRequests(t, listCategories(), reorderCategories("recommended", "all", "c1", "c7"))
	expectValue(t, tf.read(orderState("c1")), tf.value(orderState("c1", "c7")))
}

func TestCategoryOrder_BadID(t *testing.T) {
	for id, want := range map[string]string{
		"gone": `no Self Service category "gone"`,
		"all":  `"all" is a built-in section`,
	} {
		t.Run(id, func(t *testing.T) {
			api := newCategoryServer(category("c1", "Tools"))
			tf := categoryOrderType.terraform(t, api)
			kept, diags := tf.apply(orderState("c1"), orderOf(id, "c1"))
			expectDiagnostic(t, diags, isError, want)
			expectValue(t, kept, tf.value(orderState("c1")))
			api.expectRequests(t, listCategories())
		})
	}
}

func TestCategoryOrder_Validation(t *testing.T) {
	tf := categoryOrderType.terraform(t, newCategoryServer())
	expectNoDiagnostics(t, tf.validate(attrs{"category_ids": unknown}))
	expectNoDiagnostics(t, tf.validate(orderOf(unknown, unknown, "c1")))
	expectDiagnostic(t, tf.validate(orderOf("c1", "c2", "c1")), isError, "duplicate")
	expectDiagnostic(t, tf.validate(orderOf("c1", nil)), isError, "null")
	expectDiagnostic(t, tf.validate(attrs{}), isError, "category_ids")
}

func TestCategoryOrder_CreateRefused(t *testing.T) {
	api := newCategoryServer(category("c1", "Tools"))
	tf := categoryOrderType.terraform(t, api)
	state, diags := tf.apply(nil, orderOf("c1"))
	expectDiagnostic(t, diags, isError, "terraform import iru_self_service_category_order.<name> "+orderID)
	expectValue(t, state, tf.value(nil))
	api.expectRequests(t)
}

func TestCategoryOrder_Destroy(t *testing.T) {
	api := newCategoryServer(category("c1", "Tools"))
	tf := categoryOrderType.terraform(t, api)
	state, diags := tf.destroy(orderState("c1"))
	expectDiagnostic(t, diags, isWarning, "Removing this resource does not change the order in Iru.")
	expectValue(t, state, tf.value(nil))
	api.expectRequests(t)
}

func TestCategoryOrder_List(t *testing.T) {
	results := runListWith(t, newLocalClient(t, newCategoryServer(category("c1", "Tools"))), NewSelfServiceCategoryOrderListResource, nil)
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	tf := categoryOrderType.terraform(t, newCategoryServer())
	expectValue(t, results[0].Resource.Raw, tf.value(orderState("c1")))
}
