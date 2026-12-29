package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

const customScriptType typedResource = "iru_custom_script"

// defaultLiftoff is what Iru answers for an item without Liftoff settings.
const defaultLiftoff = `,"liftoff":{"mode":"during_liftoff","friendly_name":null}`

// scriptJSON is a script as the API returns it, with fields laid over it.
func scriptJSON(configuration, fields string) string {
	return itemJSON("custom_script", configuration, defaultLiftoff+`,"self_service":null,"icon_id":null`+fields)
}

// smallScript has only what is required, and fullScript has every attribute. Each comes
// with its state and with the JSON of its configuration and of its other fields.
var (
	smallScript = attrs{"name": "Lock", "execution_frequency": "once", "audit_script": "echo hi\n"}
	smallState  = smallScript.with(attrs{"id": "i1", "is_active": true, "restart_after_execution": false})

	smallConfiguration = `{"execution_frequency":"once","audit_script":"echo hi\n",` +
		`"remediation_script":null,"restart_after_execution":false}`

	fullScript = attrs{
		"name": "Lock", "is_active": false, "execution_frequency": "daily", "audit_script": "exit 1",
		"remediation_script": "exit 0", "restart_after_execution": true, "icon_id": "c1",
		"self_service": fullSelfService, "liftoff": attrs{"mode": "during_liftoff", "friendly_name": "Tools"},
	}
	fullState = fullScript.with(attrs{"id": "i1"})

	fullConfiguration = `{"execution_frequency":"daily","audit_script":"exit 1",` +
		`"remediation_script":"exit 0","restart_after_execution":true}`
	fullFields = `,"is_active":false,"icon_id":"c1","self_service":` + fullSelfServiceJSON +
		`,"liftoff":{"mode":"during_liftoff","friendly_name":"Tools"}`
)

func smallServer() *itemServer { return &itemServer{item: scriptJSON(smallConfiguration, ``)} }
func fullServer() *itemServer  { return &itemServer{item: scriptJSON(fullConfiguration, fullFields)} }

func TestCustomScript_Lifecycle(t *testing.T) {
	for name, tc := range map[string]struct {
		api           *itemServer
		config, state attrs
		create        string
	}{
		"small": {smallServer(), smallScript, smallState, `{"type":"custom_script","name":"Lock","is_active":true,` +
			`"icon_id":null,"self_service":null,"liftoff":null,"configuration":` + smallConfiguration + `}`},
		"full": {fullServer(), fullScript, fullState, `{"type":"custom_script","name":"Lock"` + fullFields +
			`,"configuration":` + fullConfiguration + `}`},
	} {
		t.Run(name, func(t *testing.T) {
			customScriptType.expectLifecycle(t, tc.api, tc.config, tc.state, tc.create)
		})
	}
}

// updateScript applies changes to fullScript and compares the request and the state.
func updateScript(t *testing.T, changes attrs, want itemRequest) {
	t.Helper()
	api := fullServer()
	tf := customScriptType.terraform(t, api)
	state, _ := tf.apply(fullState, fullScript.with(changes))
	api.expectRequests(t, want)
	expectValue(t, state, tf.value(fullState.with(changes)))
}

func TestCustomScript_UpdateSendsOnlyChanges(t *testing.T) {
	for name, tc := range map[string]struct {
		changes attrs
		want    itemRequest
	}{
		"nothing":   {nil, getItem()},
		"name":      {attrs{"name": "New"}, patchItem(`{"name":"New"}`)},
		"is_active": {attrs{"is_active": true}, patchItem(`{"is_active":true}`)},
		"icon_id":   {attrs{"icon_id": "c2"}, patchItem(`{"icon_id":"c2"}`)},
		"script": {attrs{"audit_script": "exit 2"}, patchItem(
			`{"configuration":` + strings.Replace(fullConfiguration, "exit 1", "exit 2", 1) + `}`)},
		"self_service": {attrs{"self_service": fullSelfService.with(attrs{"display_name": "Other"})}, patchItem(
			`{"self_service":` + strings.Replace(fullSelfServiceJSON, "Setup", "Other", 1) + `}`)},
		"liftoff": {attrs{"liftoff": attrs{"mode": "after_liftoff"}}, patchItem(`{"liftoff":{"mode":"after_liftoff"}}`)},
	} {
		t.Run(name, func(t *testing.T) { updateScript(t, tc.changes, tc.want) })
	}
}

func TestCustomScript_RemovedFieldsAreCleared(t *testing.T) {
	for name, tc := range map[string]struct {
		changes attrs
		want    string
	}{
		"self_service": {attrs{"self_service": nil}, `{"self_service":null}`},
		"one text": {attrs{"self_service": fullSelfService.with(attrs{"display_name": nil})},
			`{"self_service":` + strings.Replace(fullSelfServiceJSON, `"Setup"`, `null`, 1) + `}`},
		"remediation_script": {attrs{"remediation_script": nil},
			`{"configuration":` + strings.Replace(fullConfiguration, `"exit 0"`, `null`, 1) + `}`},
		"liftoff": {attrs{"liftoff": nil}, `{"liftoff":null}`},
		"icon_id": {attrs{"icon_id": nil}, `{"icon_id":null}`},
	} {
		t.Run(name, func(t *testing.T) { updateScript(t, tc.changes, patchItem(tc.want)) })
	}

	t.Run("booleans", func(t *testing.T) { // they go back to their defaults
		api := fullServer()
		tf := customScriptType.terraform(t, api)
		_, _ = tf.apply(fullState, fullScript.with(attrs{"is_active": nil, "restart_after_execution": nil}))
		api.expectRequests(t, patchItem(`{"is_active":true,"configuration":`+
			strings.Replace(fullConfiguration, "true", "false", 1)+`}`))
	})
}

// What was changed or added in the console shows as a difference.
func TestCustomScript_ReadShowsDrift(t *testing.T) {
	tf := customScriptType.terraform(t, fullServer())
	expectValue(t, tf.read(smallState), tf.value(fullState))
	tf = customScriptType.terraform(t, smallServer())
	expectValue(t, tf.read(fullState), tf.value(smallState))
}

func TestCustomScript_DefaultLiftoff(t *testing.T) {
	api := smallServer()
	tf := customScriptType.terraform(t, api)
	explicit := attrs{"liftoff": attrs{"mode": "during_liftoff"}}
	tf.expectSettled(smallState.with(explicit), smallScript.with(explicit))
	api.expectRequests(t, getItem())
	// Writing the default, or removing it, changes nothing in Iru.
	for _, change := range [][2]attrs{{nil, explicit}, {explicit, nil}} {
		state, diags := tf.apply(smallState.with(change[0]), smallScript.with(change[1]))
		expectNoDiagnostics(t, diags)
		expectValue(t, state, tf.value(smallState.with(change[1])))
		api.expectRequests(t, getItem())
	}
}

// expectExactScripts wants state and Iru to hold each script of padded, which has
// whitespace around it, as it is written. trimmed is the same item without that whitespace,
// and configuration is that of padded in the API.
func (r typedResource) expectExactScripts(t *testing.T, item, configuration string, trimmed, padded attrs) {
	t.Helper()
	api := &itemServer{item: item}
	tf := r.terraform(t, api)
	state := func(config attrs) attrs { return config.with(attrs{"id": "i1", "is_active": true}) }

	tf.expectSettled(state(padded), padded)
	expectValue(t, tf.read(state(trimmed)), tf.value(state(padded)))
	api.expectRequests(t, getItem(), getItem())
	updated, diags := tf.apply(state(trimmed), padded)
	expectNoDiagnostics(t, diags)
	expectValue(t, updated, tf.value(state(padded)))
	api.expectRequests(t, patchItem(`{"configuration":`+configuration+`}`))
}

// Iru keeps the whitespace around a script, and a blank line before #! changes how it runs.
func TestCustomScript_OuterWhitespace(t *testing.T) {
	scripts := func(text string) attrs {
		return smallScript.with(attrs{
			"audit_script": text, "remediation_script": text, "restart_after_execution": false,
		})
	}
	const configuration = `{"execution_frequency":"once","audit_script":"\n\techo hi \n",` +
		`"remediation_script":"\n\techo hi \n","restart_after_execution":false}`
	customScriptType.expectExactScripts(t, scriptJSON(configuration, ``), configuration,
		scripts("echo hi"), scripts("\n\techo hi \n"))
}

// Old items can lack values that Iru now requires.
func TestCustomScript_OldItem(t *testing.T) {
	tf := customScriptType.terraform(t, &itemServer{item: scriptJSON(
		`{"execution_frequency":null,"audit_script":"echo hi\n","remediation_script":null}`,
		`,"self_service":{"category_id":null}`)})
	imported, diags := tf.importItem()
	expectNoDiagnostics(t, diags)
	old := smallState.with(attrs{"execution_frequency": nil, "self_service": attrs{"is_recommended": false}})
	expectValue(t, imported, tf.value(old))
	expectValue(t, tf.read(old), tf.value(old))
}

func TestCustomScript_OtherItem(t *testing.T) {
	for name, tc := range map[string]struct{ item, want string }{
		"other type":       {itemJSON("custom_profile", `{}`, ``), `"custom_profile"`},
		"no configuration": {itemJSON("custom_script", `null`, ``), "configuration"},
	} {
		t.Run(name, func(t *testing.T) {
			_, diags := customScriptType.terraform(t, &itemServer{item: tc.item}).importItem()
			expectDiagnostic(t, diags, isError, tc.want)
		})
	}
}

// The item exists, so a surprising answer must not lose it.
func TestCustomScript_ResponseMismatchKeepsItem(t *testing.T) {
	for name, tc := range map[string]struct{ item, want string }{
		"script":           {scriptJSON(strings.Replace(smallConfiguration, "hi", "bye", 1), ``), "`audit_script`"},
		"self_service":     {scriptJSON(smallConfiguration, `,"self_service":`+fullSelfServiceJSON), "`self_service`"},
		"no configuration": {scriptJSON(`null`, ``), "configuration"},
	} {
		t.Run(name, func(t *testing.T) {
			tf := customScriptType.terraform(t, &itemServer{item: tc.item})
			state, diags := tf.apply(nil, smallScript)
			expectDiagnostic(t, diags, isWarning, tc.want)
			expectValue(t, state, tf.value(smallState))
			state, diags = tf.apply(smallState.with(attrs{"name": "Old"}), smallScript)
			expectDiagnostic(t, diags, isWarning, tc.want)
			expectValue(t, state, tf.value(smallState))
		})
	}
}

func TestCustomScript_Delete(t *testing.T) {
	api := smallServer()
	tf := customScriptType.terraform(t, api)
	state, diags := tf.applyConfig(tf.value(smallState), tf.value(nil), tf.value(nil))
	expectNoDiagnostics(t, diags)
	expectValue(t, state, tf.value(nil))
	api.expectRequests(t, itemRequest{"DELETE", "/api/v2/library-items/i1", ""})
}

func TestCustomScript_Missing(t *testing.T) {
	tf := customScriptType.terraform(t, &itemServer{})
	expectValue(t, tf.read(smallState), tf.value(nil))
	state, diags := tf.applyConfig(tf.value(smallState), tf.value(nil), tf.value(nil))
	expectNoDiagnostics(t, diags)
	expectValue(t, state, tf.value(nil))
}

// A state of an API v1 resource is refused instead of being misread.
func TestTypedItems_OldStateFails(t *testing.T) {
	for resource, state := range map[typedResource]string{
		customScriptType:  `{"id":"i1","name":"Lock","script":"echo hi","active":true}`,
		customProfileType: `{"id":"i1","name":"Lock","profile_file":"<plist/>","active":true}`,
		customAppType:     `{"id":"i1","name":"Lock","file_key":"k","install_type":"zip","active":true}`,
	} {
		tf := resource.terraform(t, &itemServer{})
		resp, err := tf.server.UpgradeResourceState(context.Background(), &tfprotov6.UpgradeResourceStateRequest{
			TypeName: tf.typeName, Version: 0, RawState: &tfprotov6.RawState{JSON: []byte(state)},
		})
		if err != nil {
			t.Fatal(err)
		}
		expectDiagnostic(t, resp.Diagnostics, isError, "Unable to Upgrade Resource State")
	}
}
