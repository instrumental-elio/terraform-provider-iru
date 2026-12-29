package provider

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const adeIntegrationType typedResource = "iru_ade_integration"

var (
	toBlueprint = attrs{"mode": "blueprint", "blueprint_id": "b1"}
	toRouting   = attrs{"mode": "blueprint_routing"}
	// adeSettings is a configuration without a token, as after an import.
	adeSettings = attrs{"device_assignment": toBlueprint, "support_email": "it@example.com", "support_phone": "555-0100"}
	adeConfig   = adeSettings.with(attrs{"server_token_wo": serverToken, "server_token_wo_version": 1})
	adeImported = adeSettings.with(attrs{
		"id": "a1", "server_name": "Example MDM", "server_token_expires_at": firstExpiry,
	})
	adeState = adeImported.with(attrs{"server_token_wo_version": 1})
)

// integrationChanges change one setting each, with the request that this sends.
var integrationChanges = []struct {
	changes attrs
	request string
}{
	{attrs{"device_assignment": toRouting}, `{"device_assignment":{"mode":"blueprint_routing"}}`},
	{attrs{"device_assignment": attrs{"mode": "blueprint", "blueprint_id": "b2"}},
		`{"device_assignment":{"mode":"blueprint","blueprint_id":"b2"}}`},
	{attrs{"support_email": "help@example.com"}, `{"support_email":"help@example.com"}`},
	{attrs{"support_phone": "555-0199"}, `{"support_phone":"555-0199"}`},
}

func TestADEIntegration_Lifecycle(t *testing.T) {
	api := &adeServer{}
	tf := adeIntegrationType.terraform(t, api)
	expectNoDiagnostics(t, tf.validate(adeConfig))
	created, diags := tf.apply(nil, adeConfig)
	expectNoDiagnostics(t, diags)
	expectValue(t, created, tf.value(adeState))
	api.expectRequests(t, postIntegration(`{"device_assignment":{"mode":"blueprint","blueprint_id":"b1"},`+
		`"support_email":"it@example.com","support_phone":"555-0100","server_token":"`+serverToken+`"}`))
	tf.expectSettled(adeState, adeConfig)
	api.expectRequests(t, getIntegration("a1"))

	for _, step := range integrationChanges {
		if tf.replaces(adeState, adeConfig.with(step.changes)) {
			t.Errorf("%v replaces the integration", step.changes)
		}
		updated, diags := tf.apply(adeState, adeConfig.with(step.changes))
		expectNoDiagnostics(t, diags)
		expectValue(t, updated, tf.value(adeState.with(step.changes)))
		api.expectRequests(t, patchIntegration("a1", step.request))
	}

	_, diags = tf.destroy(adeState)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, deleteIntegration("a1"))
}

func TestADEIntegration_ImportPlansNothing(t *testing.T) {
	routed := integration("a2", "")
	routed.DeviceAssignment = client.DeviceAssignment{Mode: "blueprint_routing"}
	routed.Apple.ServerName = nil
	api := &adeServer{integrations: []client.ADEIntegration{integration("a1", "Example MDM"), routed}}
	tf := adeIntegrationType.terraform(t, api)
	for id, changes := range map[string]attrs{
		"A1": nil, "a2": {"id": "a2", "device_assignment": toRouting, "server_name": nil},
	} {
		state := adeImported.with(changes)
		imported, diags := tf.importByID(id)
		expectNoDiagnostics(t, diags)
		expectValue(t, imported, tf.value(state))
		// Terraform generates every attribute that is not computed, and a null token.
		generated := adeSettings.with(attrs{"device_assignment": state["device_assignment"]})
		expectNoDiagnostics(t, tf.validate(generated))
		expectValue(t, tf.plan(state, generated), tf.value(state))
		api.expectRequests(t, getIntegration(id))
	}
}

func TestADEIntegration_CreateNeedsToken(t *testing.T) {
	api := &adeServer{}
	tf := adeIntegrationType.terraform(t, api)
	_, diags := tf.planProposed(tf.value(nil), tf.propose(nil, adeSettings), tf.value(adeSettings))
	expectDiagnostic(t, diags, isError, "import")
	// The plan of a token that is not known yet passes. If it is then missing, nothing is sent.
	late := adeConfig.with(attrs{"server_token_wo": unknown, "server_token_wo_version": unknown})
	expectNoDiagnostics(t, tf.validate(late))
	planned := tf.plan(nil, late)
	_, diags = tf.applyConfig(tf.value(nil), planned, tf.value(adeSettings))
	expectDiagnostic(t, diags, isError, "import")
	api.expectRequests(t)
}

func assigned(assignment any) attrs { return attrs{"device_assignment": assignment} }

var integrationValidation = map[string]struct {
	changes attrs
	want    string // "" accepts
}{
	"routing":                   {assigned(toRouting), ""},
	"unknown assignment":        {assigned(unknown), ""},
	"unknown mode":              {assigned(attrs{"mode": unknown, "blueprint_id": "b1"}), ""},
	"unknown blueprint":         {assigned(attrs{"mode": "blueprint", "blueprint_id": unknown}), ""},
	"unknown support contact":   {attrs{"support_email": unknown, "support_phone": unknown}, ""},
	"unknown token":             {attrs{"server_token_wo": unknown}, ""},
	"unknown version":           {attrs{"server_token_wo_version": unknown}, ""},
	"unknown token, no version": {attrs{"server_token_wo": unknown, "server_token_wo_version": nil}, ""},
	"longest values": {attrs{"support_email": strings.Repeat("é", 250), "support_phone": strings.Repeat("1", 50),
		"server_token_wo": strings.Repeat("A", 65536)}, ""},
	"no assignment":           {assigned(nil), "device_assignment"},
	"other mode":              {assigned(attrs{"mode": "manual"}), "blueprint_routing"},
	"no blueprint":            {assigned(attrs{"mode": "blueprint"}), "needs blueprint_id"},
	"empty blueprint":         {assigned(attrs{"mode": "blueprint", "blueprint_id": ""}), "at least 1"},
	"blueprint with routing":  {assigned(toRouting.with(attrs{"blueprint_id": "b1"})), "takes no blueprint_id"},
	"no email":                {attrs{"support_email": nil}, "support_email"},
	"empty email":             {attrs{"support_email": ""}, "between 1 and 250"},
	"long email":              {attrs{"support_email": strings.Repeat("a", 251)}, "between 1 and 250"},
	"no phone":                {attrs{"support_phone": nil}, "support_phone"},
	"empty phone":             {attrs{"support_phone": ""}, "between 1 and 50"},
	"long phone":              {attrs{"support_phone": strings.Repeat("1", 51)}, "between 1 and 50"},
	"empty token":             {attrs{"server_token_wo": ""}, "between 1 and 65536"},
	"long token":              {attrs{"server_token_wo": strings.Repeat("A", 65537)}, "between 1 and 65536"},
	"token without a version": {attrs{"server_token_wo_version": nil}, "needs server_token_wo_version"},
	"version without a token": {attrs{"server_token_wo": nil}, "needs server_token_wo"},
}

func TestADEIntegration_Validation(t *testing.T) {
	tf := adeIntegrationType.terraform(t, &adeServer{})
	for name, tc := range integrationValidation {
		t.Run(name, func(t *testing.T) {
			diags := tf.validate(adeConfig.with(tc.changes))
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isError, tc.want)
		})
	}
}

func TestADEIntegration_DeleteInUse(t *testing.T) {
	api := &adeServer{
		integrations: exampleIntegrations(),
		refuse:       map[string]answerWith{"DELETE": {http.StatusConflict, `{"errors":[{"detail":"2 resources use it."}]}`}},
	}
	tf := adeIntegrationType.terraform(t, api)
	kept, diags := tf.destroy(adeState)
	expectDiagnostic(t, diags, isError, "library items or rules")
	expectDiagnostic(t, diags, isError, "2 resources use it.")
	expectValue(t, kept, tf.value(adeState))
}

func TestADEIntegration_Gone(t *testing.T) {
	tf := adeIntegrationType.terraform(t, &adeServer{})
	expectValue(t, tf.read(adeState), tf.value(nil))
	_, diags := tf.destroy(adeState)
	expectNoDiagnostics(t, diags)
	_, diags = tf.apply(adeState, adeConfig.with(attrs{"support_phone": "1"}))
	expectDiagnostic(t, diags, isError, "not found")
}

func TestADEIntegration_Drift(t *testing.T) {
	changed := integration("a1", "Renamed MDM")
	changed.DeviceAssignment = client.DeviceAssignment{Mode: "blueprint_routing"}
	changed.SupportEmail, changed.ServerToken.ExpiresAt = nil, renewedExpiry
	tf := adeIntegrationType.terraform(t, &adeServer{integrations: []client.ADEIntegration{changed}})
	current := adeState.with(attrs{"device_assignment": toRouting, "support_email": nil,
		"server_name": "Renamed MDM", "server_token_expires_at": renewedExpiry})
	expectValue(t, tf.read(adeState), tf.value(current))
	expectValue(t, tf.plan(current, adeConfig), tf.value(current.with(adeSettings)))
}

// Terraform must not lose an integration that Iru may have created.
func TestADEIntegration_CreatedWithoutID(t *testing.T) {
	tf := adeIntegrationType.terraform(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	state, diags := tf.apply(nil, adeConfig)
	expectDiagnostic(t, diags, isError, "the ADE integration may exist")
	expectValue(t, state, tf.value(nil))
}

func TestADEIntegration_List(t *testing.T) {
	unnamed := integration("a3", "")
	unnamed.Apple.ServerName = nil
	api := &adeServer{integrations: []client.ADEIntegration{
		integration("a1", "Example MDM"), integration("a2", "Labs"), unnamed,
	}}
	names, diags := query(t, string(adeIntegrationType), "name", api, 100)
	expectNoDiagnostics(t, diags)
	if want := []string{"Example MDM", "Labs", "a3"}; !slices.Equal(names, want) {
		t.Errorf("listed %q, want %q", names, want)
	}
	api.expectRequests(t, itemRequest{"GET", adeIntegrationsPath, ""})

}

func TestADEIntegration_ListFilter(t *testing.T) {
	c := newLocalClient(t, &adeServer{integrations: []client.ADEIntegration{
		integration("a1", "Example MDM"), integration("a2", "Labs"), integration("a3", ""),
	}})
	for filter, want := range map[string]string{"Labs": "a2", "a3": "", "labs": ""} {
		results := runListWith(t, c, NewADEIntegrationListResource, &filter)
		if want == "" {
			if len(results) != 0 {
				t.Errorf("filter %q: got %d results, want none", filter, len(results))
			}
			continue
		}
		if len(results) != 1 {
			t.Fatalf("filter %q: got %d results, want 1", filter, len(results))
		}
		var id types.String
		results[0].Resource.GetAttribute(t.Context(), path.Root("id"), &id)
		if id.ValueString() != want {
			t.Errorf("filter %q: got %s, want %s", filter, id, want)
		}
	}
}
