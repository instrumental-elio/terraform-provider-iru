package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// itemJSON is an item as the API returns it. fields replaces or adds fields, as in
// `,"label":"x"`: the last of two equal keys wins.
func itemJSON(itemType, configuration, fields string) string {
	return `{"id":"i1","name":"Lock","type":"` + itemType + `","is_active":true,` +
		`"install_on_device_families":["mac"],"configuration":` + configuration + fields + `}`
}

// screensaver is a configured item, and its state once created.
var (
	screensaver = attrs{
		"type": "screensaver", "name": "Lock", "is_active": true,
		"install_on_device_families": []string{"mac"}, "configuration": `{"idle":5}`,
	}
	screensaverState = screensaver.with(attrs{"id": "i1"})
)

func TestLibraryItem_Create(t *testing.T) {
	api := &itemServer{item: itemJSON("screensaver", `{"idle":5,"module":"Flurry"}`, `,"icon_id":"c1"`)}
	config := attrs{"type": "screensaver", "name": "Lock", "configuration": `{ "idle": 5 }`}
	state, diags := newItemTerraform(t, api).apply(nil, config)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, postItem(`{"type":"screensaver","name":"Lock","configuration":{"idle":5}}`))
	expectValue(t, state, config.with(attrs{
		"id": "i1", "is_active": true, "install_on_device_families": []string{"mac"},
	}).value())
}

func TestLibraryItem_CreateSendsEveryAttribute(t *testing.T) {
	api := &itemServer{item: itemJSON("auto_app", `{"mode":"a"}`, `,"catalog_reference":{"entry_id":"e1"},`+
		`"label":"L","icon_id":"c1","self_service":{"category":"x"},"liftoff":null,"is_active":false`)}
	config := attrs{
		"type": "auto_app", "is_active": false, "install_on_device_families": []string{"mac"},
		"catalog_entry_id": "e1", "label": "L", "icon_id": "c1", "configuration": `{"mode":"a"}`,
		"self_service": `{"category":"x"}`, "liftoff": `null`,
	}
	state, diags := newItemTerraform(t, api).apply(nil, config)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, postItem(`{"type":"auto_app","is_active":false,"install_on_device_families":["mac"],`+
		`"catalog_reference":{"entry_id":"e1"},"label":"L","icon_id":"c1","configuration":{"mode":"a"},`+
		`"self_service":{"category":"x"},"liftoff":null}`))
	expectValue(t, state, config.with(attrs{"id": "i1"}).value())
}

// autoApp is a catalog item, and its state: Iru returns a name that is not kept.
var (
	autoApp       = attrs{"type": "auto_app", "catalog_entry_id": "e1", "configuration": `{"mode":"a"}`}
	autoAppState  = autoApp.with(attrs{"id": "i1", "is_active": true, "install_on_device_families": []string{"mac"}})
	autoAppServer = func() *itemServer {
		return &itemServer{item: itemJSON("auto_app", `{"mode":"a"}`, `,"catalog_reference":{"entry_id":"e1"}`)}
	}
)

func TestLibraryItem_ImportCatalogItem(t *testing.T) {
	tf := newItemTerraform(t, autoAppServer())
	imported, diags := tf.importItem()
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, autoAppState.value())

	read, diags := tf.read(autoAppState)
	expectNoDiagnostics(t, diags)
	expectValue(t, read, autoAppState.value())
}

func TestLibraryItem_CreateCatalogItem(t *testing.T) {
	tf, config, want := newItemTerraform(t, autoAppServer()), autoApp, autoAppState
	planned, diags := tf.plan(nil, config)
	expectNoDiagnostics(t, diags)
	expectValue(t, planned, config.with(attrs{
		"id": unknown, "is_active": unknown, "install_on_device_families": unknown,
	}).value())
	created, diags := tf.applyConfig(noItem, planned, config.value())
	expectNoDiagnostics(t, diags)
	expectValue(t, created, want.value())

	// The catalog entry was unknown at plan, so the name was too.
	planned, _ = tf.plan(nil, config.with(attrs{"catalog_entry_id": unknown}))
	expectValue(t, planned, config.with(attrs{
		"catalog_entry_id": unknown, "id": unknown, "name": unknown, "is_active": unknown,
		"install_on_device_families": unknown,
	}).value())
	created, diags = tf.applyConfig(noItem, want.with(attrs{"name": unknown, "id": unknown}).value(), config.value())
	expectNoDiagnostics(t, diags)
	expectValue(t, created, want.value())
}

var libraryItemUpdates = map[string]struct {
	changes attrs
	want    itemRequest
}{
	"name":          {attrs{"name": "New"}, patchItem(`{"name":"New"}`)},
	"is_active":     {attrs{"is_active": false}, patchItem(`{"is_active":false}`)},
	"families":      {attrs{"install_on_device_families": []string{}}, patchItem(`{"install_on_device_families":[]}`)},
	"label":         {attrs{"label": "b"}, patchItem(`{"label":"b"}`)},
	"configuration": {attrs{"configuration": `{"idle":5,"x":null}`}, patchItem(`{"configuration":{"idle":5,"x":null}}`)},
	"feature off":   {attrs{"self_service": `null`}, patchItem(`{"self_service":null}`)},
	"removed":       {attrs{"label": nil, "self_service": nil, "configuration": nil}, getItem()},
	"unset":         {attrs{"name": nil, "is_active": nil, "label": nil}, getItem()},
}

func TestLibraryItem_UpdateSendsOnlyChanges(t *testing.T) {
	prior := screensaverState.with(attrs{"label": "a", "self_service": `{"on":true}`})
	for name, tc := range libraryItemUpdates {
		t.Run(name, func(t *testing.T) {
			api := &itemServer{item: itemJSON("screensaver", `{"idle":5}`, ``)}
			state, _ := newItemTerraform(t, api).apply(prior, prior.with(attrs{"id": nil}).with(tc.changes))
			api.expectRequests(t, tc.want)
			want := prior.with(tc.changes)
			for _, computed := range []string{"name", "is_active"} { // these keep their value when removed
				if want[computed] == nil {
					want[computed] = prior[computed]
				}
			}
			expectValue(t, state, want.value())
		})
	}
}

func TestLibraryItem_ReadIgnoresUnmanagedFields(t *testing.T) {
	api := &itemServer{item: itemJSON("custom_settings", `{"idle":5.0,"module":"Flurry","channels":["a"],"key_set":true}`,
		`,"label":"L","icon_id":"c1","self_service":{"a":1},"liftoff":{"b":2},"catalog_reference":{"entry_id":"e1"},"name":"n"`)}
	for name, state := range map[string]attrs{
		"some fields":      {"configuration": `{ "missing": null, "idle": 5 }`, "self_service": `{"a":1.0}`},
		"read-only fields": {"configuration": `{"channels":["b"],"key_set":false}`},
		"nothing":          {},
	} {
		t.Run(name, func(t *testing.T) {
			state = state.with(attrs{
				"id": "i1", "type": "custom_settings", "is_active": true,
				"install_on_device_families": []string{"mac"}, "configuration_wo_version": 3,
			})
			got, diags := newItemTerraform(t, api).read(state)
			expectNoDiagnostics(t, diags)
			// The catalog entry is always read, so that putting its ID back is no change.
			expectValue(t, got, state.with(attrs{"catalog_entry_id": "e1"}).value())
		})
	}
}

func TestLibraryItem_ReadShowsDrift(t *testing.T) {
	api := &itemServer{item: itemJSON("screensaver", `{"module":"Flurry","idle":9}`,
		`,"name":"Other","is_active":false,"install_on_device_families":["ipad"],"label":"b","self_service":{"on":true},"liftoff":null`)}
	state, diags := newItemTerraform(t, api).read(screensaverState.with(attrs{
		"label": "a", "self_service": `null`, "liftoff": `{"a":1}`,
	}))
	expectNoDiagnostics(t, diags)
	expectValue(t, state, attrs{
		"id": "i1", "type": "screensaver", "name": "Other", "is_active": false,
		"install_on_device_families": []string{"ipad"}, "label": "b",
		"configuration": `{"idle":9}`, "self_service": `{"on":true}`,
	}.value())
}

func TestLibraryItem_ResponseMismatchKeepsItem(t *testing.T) {
	for name, tc := range map[string]struct{ item, path string }{
		"configuration": {itemJSON("screensaver", `{"idle":9}`, ``), "configuration/idle"},
		"opaque":        {itemJSON("screensaver", `null`, ``), "configuration"},
		"name":          {itemJSON("screensaver", `{"idle":5}`, `,"name":"Other"`), "name"},
	} {
		t.Run(name, func(t *testing.T) {
			api := &itemServer{item: tc.item}
			tf := newItemTerraform(t, api)
			state, diags := tf.apply(nil, screensaver)
			expectDiagnostic(t, diags, isWarning, "`"+tc.path+"`")
			expectValue(t, state, screensaverState.value())

			state, diags = tf.apply(screensaverState.with(attrs{"is_active": false}), screensaver)
			expectDiagnostic(t, diags, isWarning, "`"+tc.path+"`")
			expectValue(t, state, screensaverState.value())
		})
	}
}

func TestLibraryItem_ImportReadsEverything(t *testing.T) {
	api := &itemServer{item: itemJSON("airplay_security", `{"b":1.50,"security":{"password_set":true,"password":"hunter2","mode":"x"}}`,
		`,"label":"L","icon_id":"c1","self_service":{"b":1,"a":2},"liftoff":{"c":3}`)}
	state, diags := newItemTerraform(t, api).importItem()
	expectNoDiagnostics(t, diags)
	expectValue(t, state, attrs{
		"id": "i1", "type": "airplay_security", "name": "Lock", "is_active": true,
		"install_on_device_families": []string{"mac"}, "label": "L", "icon_id": "c1",
		"configuration": `{"b":1.50,"security":{"mode":"x"}}`,
		"self_service":  `{"a":2,"b":1}`, "liftoff": `{"c":3}`,
	}.value())
}

func TestLibraryItem_ImportOpaqueType(t *testing.T) {
	api := &itemServer{item: itemJSON("wifi", `null`, ``)}
	_, diags := newItemTerraform(t, api).importItem()
	expectDiagnostic(t, diags, isError, `"wifi"`)
}

func TestLibraryItem_DeleteAndMissing(t *testing.T) {
	deleteItem := itemRequest{"DELETE", "/api/v2/library-items/i1", ""}
	for name, item := range map[string]string{"present": itemJSON("screensaver", `{}`, ``), "missing": ""} {
		t.Run(name, func(t *testing.T) {
			api := &itemServer{item: item}
			state, diags := newItemTerraform(t, api).applyConfig(screensaverState.value(), noItem, noItem)
			expectNoDiagnostics(t, diags)
			api.expectRequests(t, deleteItem)
			expectValue(t, state, noItem)
		})
	}

	state, diags := newItemTerraform(t, &itemServer{status: 409, error: `in use`}).
		applyConfig(screensaverState.value(), noItem, noItem)
	expectDiagnostic(t, diags, isError, "in use")
	expectValue(t, state, screensaverState.value())

	state, diags = newItemTerraform(t, &itemServer{}).read(screensaverState)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, tftypes.NewValue(libraryItemObject, nil))
}
