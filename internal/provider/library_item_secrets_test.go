package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// airplay is an item with a secret, and its state once created.
var (
	airplay = attrs{
		"type": "airplay_security", "name": "Lock", "configuration": `{"security":{"mode":"password"}}`,
		"configuration_wo": `{"security":{"password":"hunter2"}}`, "configuration_wo_version": 1,
	}
	airplayState = airplay.with(attrs{
		"id": "i1", "is_active": true, "install_on_device_families": []string{"mac"}, "configuration_wo": nil,
	})
	airplayInIru = itemJSON("airplay_security", `{"security":{"mode":"password","password_set":true}}`, ``)
)

func TestLibraryItem_CreateMergesSecrets(t *testing.T) {
	api := &itemServer{item: airplayInIru}
	tf := newItemTerraform(t, api)
	planned, diags := tf.plan(nil, airplay)
	expectNoDiagnostics(t, diags)
	expectNoSecret(t, planned, diags, "hunter2")

	state, diags := tf.apply(nil, airplay)
	expectNoDiagnostics(t, diags)
	expectNoSecret(t, state, diags, "hunter2")
	expectValue(t, state, airplayState.value())
	api.expectRequests(t, postItem(`{"type":"airplay_security","name":"Lock",`+
		`"configuration":{"security":{"mode":"password","password":"hunter2"}}}`))
}

// An unusual response that carries the secret, or differs, must not leak it either.
func TestLibraryItem_EchoedSecretStaysOut(t *testing.T) {
	api := &itemServer{item: itemJSON("airplay_security", `{"security":{"mode":"other","password":"hunter2"}}`, ``)}
	tf := newItemTerraform(t, api)
	state, diags := tf.apply(nil, airplay)
	expectDiagnostic(t, diags, isWarning, "`configuration/security/mode`")
	expectNoSecret(t, state, diags, "hunter2")

	state, diags = tf.read(airplayState)
	expectNoDiagnostics(t, diags)
	expectNoSecret(t, state, diags, "hunter2")
}

// A value that is only in configuration_wo, but is not a listed secret, stays out of
// state when another field changes in Iru.
func TestLibraryItem_DriftLeavesOutUnlistedSecret(t *testing.T) {
	api := &itemServer{item: itemJSON("screensaver", `{"idle":9,"token":"hunter2","list":[{"a":1,"token":"hunter2"}]}`, ``)}
	prior := screensaverState.with(attrs{"configuration": `{"idle":5,"list":[{"a":1}]}`, "configuration_wo_version": 1})
	state, diags := newItemTerraform(t, api).read(prior)
	expectNoDiagnostics(t, diags)
	expectNoSecret(t, state, diags, "hunter2")
	expectValue(t, state, prior.with(attrs{"configuration": `{"idle":9,"list":[{"a":1}]}`}).value())
}

const (
	shortSecret, longSecret = "pa\"ss", "pa\"ss/é😀\\n\nword"
	escapedSecret           = `pa\"ss\/\u00E9\ud83d\ude00\\n\nword`
)

// errorBodies quote hunter2, longSecret and shortSecret in the ways an API may.
var errorBodies = map[string]string{
	"problem":  `{"errors":[{"detail":"value 'hunter2' and ` + escapedSecret + ` and pa\"ss","pointer":"/configuration"}]}`,
	"raw":      `{"message":"value 'hunter2' and ` + escapedSecret + ` and pa\"ss"}`,
	"unquoted": `value 'hunter2' and ` + longSecret + ` and ` + shortSecret,
	"twice":    `value 'hunter2' and ` + strings.ReplaceAll(escapedSecret, `\`, `\\`) + ` and pa\\\"ss`,
}

func TestLibraryItem_ErrorHidesSecrets(t *testing.T) {
	const secrets = `{"list":["","pa\"ss",{"deep":"pa\"ss/é😀\\n\nword"}],"security":{"password":"hunter2"},"number":4}`
	const want = "value '(sensitive)' and (sensitive) and (sensitive)"
	config := airplay.with(attrs{"configuration_wo": secrets})
	for name, body := range errorBodies {
		t.Run(name, func(t *testing.T) {
			tf := newItemTerraform(t, &itemServer{item: airplayInIru, status: http.StatusUnprocessableEntity, error: body})
			state, diags := tf.apply(nil, config)
			expectDiagnostic(t, diags, isError, want)
			expectValue(t, state, noItem)
			expectNoSecret(t, state, diags, "hunter2", "word")

			// The secret is hidden even in an update that does not send it.
			for _, version := range []int{1, 2} {
				state, diags = tf.apply(airplayState, config.with(attrs{"name": "New", "configuration_wo_version": version}))
				expectDiagnostic(t, diags, isError, want)
				expectValue(t, state, airplayState.value())
			}
		})
	}
}

func TestLibraryItem_ErrorHidesLargeSecret(t *testing.T) {
	for _, size := range []int{50_000, 1_000_000} {
		secret := strings.Repeat("c3VwZXIr", size/8)
		api := &itemServer{status: http.StatusBadRequest, error: `{"message":"bad ` + secret + `"}`}
		state, diags := newItemTerraform(t, api).apply(nil, airplay.with(attrs{
			"configuration_wo": `{"security":{"password":"` + secret + `"}}`,
		}))
		expectDiagnostic(t, diags, isError, "(sensitive)")
		if text := state.String() + diags[0].Detail; strings.Contains(text, "c3VwZXIr") {
			t.Errorf("a secret of %d bytes was shown", size)
		}
	}
}

const mergedAirplay = `{"configuration":{"security":{"mode":"password","password":"hunter2"}}}`

var airplayUpdates = map[string]struct {
	prior, changes attrs
	want           itemRequest
}{
	"same version":           {airplayState, attrs{"configuration_wo": `{"security":{"password":"new"}}`}, getItem()},
	"same version, new name": {airplayState, attrs{"name": "New"}, patchItem(`{"name":"New"}`)},
	"same version, new configuration": {airplayState, attrs{"configuration": `{"security":{"mode":"x"}}`},
		patchItem(`{"configuration":{"security":{"mode":"x","password":"hunter2"}}}`)},
	"null for a secret": {airplayState, attrs{"configuration": `{"security":{"password":null}}`},
		patchItem(`{"configuration":{"security":{"password":"hunter2"}}}`)},
	"new configuration without secrets": {airplayState,
		attrs{"configuration": `{"security":{"mode":"x","password":null}}`, "configuration_wo": nil},
		patchItem(`{"configuration":{"security":{"mode":"x","password":null}}}`)},
	"new version":         {airplayState, attrs{"configuration_wo_version": 2}, patchItem(mergedAirplay)},
	"first version":       {airplayState.with(attrs{"configuration_wo_version": nil}), nil, patchItem(mergedAirplay)},
	"only secrets":        {airplayState, attrs{"configuration": nil, "configuration_wo_version": 2}, patchItem(`{"configuration":{"security":{"password":"hunter2"}}}`)},
	"secrets removed":     {airplayState, attrs{"configuration_wo": nil, "configuration_wo_version": nil}, getItem()},
	"version without any": {airplayState, attrs{"configuration_wo": nil, "configuration_wo_version": 2}, getItem()},
}

func TestLibraryItem_SecretsSentOnVersionChange(t *testing.T) {
	for name, tc := range airplayUpdates {
		t.Run(name, func(t *testing.T) {
			api := &itemServer{item: airplayInIru}
			state, diags := newItemTerraform(t, api).apply(tc.prior, airplay.with(tc.changes))
			api.expectRequests(t, tc.want)
			expectNoSecret(t, state, diags, "hunter2")
			expectValue(t, state, airplayState.with(tc.changes).with(attrs{"configuration_wo": nil}).value())
		})
	}
}

func TestLibraryItem_SecretsThatCannotBeMerged(t *testing.T) {
	api := &itemServer{item: airplayInIru}
	_, diags := newItemTerraform(t, api).apply(nil, attrs{
		"type": "laps", "name": "L", "configuration": `{"users":[{"name":"a"},{"name":"b"}]}`,
		"configuration_wo": `{"users":[{"initial_password":"hunter2"}]}`, "configuration_wo_version": 1,
	})
	expectDiagnostic(t, diags, isError, "/users")
	expectNoSecret(t, noItem, diags, "hunter2")
	api.expectRequests(t)
}

func TestRedactSecrets(t *testing.T) {
	cases := map[string]struct{ secrets, text, want string }{
		"backslash before a newline": {`["a\\\nb"]`, `x a\\\nb y`, `x (sensitive) y`},
		"backslashes as they are":    {`["C:\\new"]`, `x C:\new y`, `x (sensitive) y`},
		"overlapping values":         {`["abc","cde"]`, `x abcde y`, `x (sensitive) y`},
		"HTML escapes":               {`["a<b"]`, `x a\u003cb y`, `x (sensitive) y`},
		"cut off escape":             {`["ab"]`, `ab \u00`, `(sensitive) \u00`},
		"no strings":                 {`{"a":1,"b":""}`, `status 1`, `status 1`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := redactSecrets(tc.text, types.StringValue(tc.secrets)); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
	if got := redactSecrets("status 1", types.StringNull()); got != "status 1" {
		t.Errorf("without secrets: got %s", got)
	}
}
