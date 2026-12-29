package provider

import (
	"testing"
)

var libraryItemValidation = map[string]struct {
	changes attrs
	want    string // text of the only error, or "" for none
}{
	"valid":                    {nil, ""},
	"secret":                   {attrs{"type": "airplay_security", "configuration": `{"security":{"password":"hunter2"}}`}, "security/password"},
	"second secret":            {attrs{"type": "laps", "configuration": `{"users":[{},{"initial_password":"hunter2"}]}`}, "users/1/initial_password"},
	"null secret":              {attrs{"type": "airplay_security", "configuration": `{"security":{"password":null}}`}, ""},
	"null for a sent secret":   {attrs{"type": "airplay_security", "configuration": `{"security":{"password":null}}`, "configuration_wo": `{"security":{"password":"hunter2"}}`, "configuration_wo_version": 1}, "security/password"},
	"null for unlisted secret": {attrs{"configuration": `{"list":[{"a":1},{"token":null}]}`, "configuration_wo": `{"list":[{},{"token":"hunter2"}]}`, "configuration_wo_version": 1}, "list/1/token"},
	"null above a secret":      {attrs{"configuration": `{"proxy":null}`, "configuration_wo": `{"proxy":{"password":"hunter2"}}`, "configuration_wo_version": 1}, "writing null: proxy."},
	"arrays of two lengths":    {attrs{"configuration": `{"users":[{"a":1},{"a":2}]}`, "configuration_wo": `{"users":[{"password":"hunter2"}]}`, "configuration_wo_version": 1}, "/users: they have 2 and 1 elements"},
	"null and other secrets":   {attrs{"configuration": `{"a":null,"b":null}`, "configuration_wo": `{"b":null,"c":"hunter2"}`, "configuration_wo_version": 1}, ""},
	"null and unknown secrets": {attrs{"configuration": `{"a":null}`, "configuration_wo": unknown, "configuration_wo_version": 1}, ""},
	"name and catalog entry":   {attrs{"catalog_entry_id": "e1"}, "label"},
	"custom app":               {attrs{"type": "custom_app"}, "iru_custom_app"},
	"custom profile":           {attrs{"type": "custom_profile"}, "iru_custom_profile"},
	"custom script":            {attrs{"type": "custom_script"}, "iru_custom_script"},
	"windows custom script":    {attrs{"type": "windows_custom_script"}, "never returns its script"},
	"configuration array":      {attrs{"configuration": `["hunter2"]`}, "not a JSON object"},
	"configuration null":       {attrs{"configuration": `null`}, "not a JSON object"},
	"configuration empty":      {attrs{"configuration": ``}, "not a JSON object"},
	"configuration text":       {attrs{"configuration": `hunter2`}, "not a valid JSON value"},
	"self_service off":         {attrs{"self_service": `null`, "liftoff": `null`}, ""},
	"self_service array":       {attrs{"self_service": `[]`}, "self_service"},
	"liftoff text":             {attrs{"liftoff": `"hunter2"`}, "liftoff"},
	"secrets":                  {attrs{"configuration_wo": `{"a":"hunter2"}`, "configuration_wo_version": 1}, ""},
	"secrets array":            {attrs{"configuration_wo": `["hunter2"]`, "configuration_wo_version": 1}, "configuration_wo"},
	"secrets without version":  {attrs{"configuration_wo": `{"a":"hunter2"}`}, "configuration_wo_version"},
	"version without secrets":  {attrs{"configuration_wo_version": 1}, ""},
	"unknown type":             {attrs{"type": unknown, "configuration": `{"security":{"password":"x"}}`}, ""},
	"unknown configuration":    {attrs{"type": "airplay_security", "configuration": unknown}, ""},
	"unknown name":             {attrs{"name": unknown, "catalog_entry_id": "e1"}, ""},
	"unknown catalog entry":    {attrs{"catalog_entry_id": unknown}, ""},
	"unknown secrets":          {attrs{"configuration_wo": unknown}, ""},
	"unknown version":          {attrs{"configuration_wo": `{"a":"x"}`, "configuration_wo_version": unknown}, ""},
	"unknown other attributes": {attrs{"is_active": unknown, "install_on_device_families": unknown, "label": unknown, "icon_id": unknown, "self_service": unknown, "liftoff": unknown}, ""},
}

func TestLibraryItem_Validation(t *testing.T) {
	for name, tc := range libraryItemValidation {
		t.Run(name, func(t *testing.T) {
			diags := newItemTerraform(t, &itemServer{}).validate(screensaver.with(tc.changes))
			expectNoSecret(t, noItem, diags, "hunter2")
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isError, tc.want)
		})
	}
}

// A value that was unknown at validation is checked before any request.
func TestLibraryItem_ApplyChecksAgain(t *testing.T) {
	for name, tc := range libraryItemValidation {
		if tc.want == "" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			api := &itemServer{item: airplayInIru}
			tf := newItemTerraform(t, api)
			config := screensaver.with(tc.changes)
			planned := config.with(attrs{"id": unknown, "configuration_wo": nil}).value()
			state, diags := tf.applyConfig(noItem, planned, config.value())
			expectDiagnostic(t, diags, isError, tc.want)
			expectValue(t, state, noItem)

			prior := screensaverState.with(attrs{"type": config["type"]})
			planned = config.with(attrs{"id": "i1", "configuration_wo": nil}).value()
			state, diags = tf.applyConfig(prior.value(), planned, config.value())
			expectDiagnostic(t, diags, isError, tc.want)
			expectNoSecret(t, state, diags, "hunter2")
			expectValue(t, state, prior.value())
			api.expectRequests(t)
		})
	}
}

func TestLibraryItem_LegacyPasscode(t *testing.T) {
	const want = "cannot be created"
	api := &itemServer{item: itemJSON("legacy_passcode", `{"idle":5}`, ``)}
	tf := newItemTerraform(t, api)
	config := screensaver.with(attrs{"type": "legacy_passcode"})
	state := screensaverState.with(attrs{"type": "legacy_passcode"})

	_, diags := tf.plan(nil, config)
	expectDiagnostic(t, diags, isError, want)
	_, diags = tf.plan(screensaverState, config)
	expectDiagnostic(t, diags, isError, want)
	planned, diags := tf.plan(nil, config.with(attrs{"type": unknown}))
	expectNoDiagnostics(t, diags)
	if planned.IsNull() {
		t.Error("an unknown type gave no plan")
	}
	_, diags = tf.applyConfig(noItem, config.with(attrs{"id": unknown}).value(), config.value())
	expectDiagnostic(t, diags, isError, want)
	api.expectRequests(t)

	got, diags := tf.apply(state.with(attrs{"name": "Old"}), config)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, patchItem(`{"name":"Lock"}`))
	expectValue(t, got, state.value())
}

// The create half of a replacement is planned without a prior state, so it is refused
// before the old item is deleted.
func TestLibraryItem_CreateNeedsCatalogEntry(t *testing.T) {
	const want = "needs catalog_entry_id"
	for _, itemType := range []string{"auto_app", "tvos_managed_os", "windows_managed_os"} {
		t.Run(itemType, func(t *testing.T) {
			api := &itemServer{}
			tf := newItemTerraform(t, api)
			config := attrs{"type": itemType, "configuration": `{"mode":"a"}`}
			_, diags := tf.plan(nil, config)
			expectDiagnostic(t, diags, isError, want)
			_, diags = tf.plan(screensaverState, config)
			expectDiagnostic(t, diags, isError, want)

			// The entry was unknown at plan, and turned out to be null.
			planned, diags := tf.plan(nil, config.with(attrs{"catalog_entry_id": unknown}))
			expectNoDiagnostics(t, diags)
			state, diags := tf.applyConfig(noItem, planned, config.value())
			expectDiagnostic(t, diags, isError, want)
			expectValue(t, state, noItem)
			api.expectRequests(t)
		})
	}
}

func TestLibraryItem_NumbersComparedByValue(t *testing.T) {
	for name, tc := range map[string]struct {
		state, config string
		same          bool
	}{
		"decimals":           {`{"a":[1.0]}`, `{"a":[1]}`, true},
		"exponent":           {`{"a":1e-7}`, `{"a":0.0000001}`, true},
		"last digit":         {`{"a":9007199254740993}`, `{"a":9007199254740992}`, false},
		"null and missing":   {`{"a":1}`, `{"a":1,"b":null}`, false},
		"number and text":    {`{"a":1}`, `{"a":"1"}`, false},
		"longer array":       {`{"a":[1]}`, `{"a":[1,2]}`, false},
		"other key":          {`{"a":null}`, `{"b":null}`, false},
		"object and a value": {`{"a":{}}`, `{"a":null}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			api := &itemServer{item: itemJSON("screensaver", tc.state, ``)}
			tf := newItemTerraform(t, api)
			prior := screensaverState.with(attrs{"configuration": tc.state})
			config := screensaver.with(attrs{"configuration": tc.config})
			planned, diags := tf.plan(prior, config)
			expectNoDiagnostics(t, diags)
			want, request := prior, getItem()
			if !tc.same {
				want, request = config.with(attrs{"id": "i1"}), patchItem(`{"configuration":`+tc.config+`}`)
			}
			expectValue(t, planned, want.value())
			_, _ = tf.applyConfig(prior.value(), planned, config.value())
			api.expectRequests(t, request)
		})
	}
}

func TestLibraryItem_EquivalentJSON(t *testing.T) {
	api := &itemServer{}
	prior := screensaverState.with(attrs{"configuration": `{"a":1,"b":{"c":2,"d":3}}`, "self_service": `{"a":1,"b":2}`, "liftoff": `null`})
	planned, diags := newItemTerraform(t, api).plan(prior, prior.with(attrs{
		"id": nil, "configuration": `{ "b": {"d":3,"c":2}, "a": 1 }`, "self_service": `{"b":2,"a":1}`, "liftoff": ` null `,
	}))
	expectNoDiagnostics(t, diags)
	expectValue(t, planned, prior.value())
	api.expectRequests(t)
}
