package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A state without an identity, as an older version of the provider or an import by ID
// leaves it, whose object was deleted in Iru. The framework refuses a read that leaves the
// identity null, even if it removes the resource, and that would block every plan.
func TestRead_MissingObjectWithoutIdentity(t *testing.T) {
	missing := http.NotFoundHandler()
	empty := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"results":[]}`)) })
	byID := attrs{"id": "i1"}
	assignment := attrs{"id": "b1:i1", "blueprint_id": "b1", "library_item_id": "i1"}
	assignmentIdentity := attrs{"blueprint_id": "b1", "library_item_id": "i1"}
	for name, tc := range map[string]struct {
		resource        typedResource
		api             http.Handler
		state, identity attrs
	}{
		"tag":                             {"iru_tag", missing, byID, byID},
		"blueprint":                       {"iru_blueprint", missing, byID, byID},
		"device":                          {"iru_device", missing, byID, byID},
		"in-house app":                    {"iru_in_house_app", missing, byID, byID},
		"category":                        {categoryType, missing, byID, byID},
		"ADE integration":                 {adeIntegrationType, missing, byID, byID},
		"ADE device":                      {adeDeviceType, missing, byID, byID},
		"assignment, no blueprint":        {"iru_blueprint_assignment", missing, assignment, assignmentIdentity},
		"assignment, item not in the map": {"iru_blueprint_assignment", empty, assignment, assignmentIdentity},
		"device note": {"iru_device_note", missing, attrs{"id": "d1:n1", "device_id": "d1", "note_id": "n1"},
			attrs{"device_id": "d1", "note_id": "n1"}},
	} {
		t.Run(name, func(t *testing.T) {
			tc.resource.terraform(t, tc.api).expectRemoved(t, tc.state, tc.identity)
		})
	}
}

// expectRemoved wants a read of state without an identity to remove the resource.
func (tf typedTerraform) expectRemoved(t *testing.T, state, identity attrs) {
	t.Helper()
	resp, err := tf.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{
		TypeName: tf.typeName, CurrentState: dynamic(t, tf.value(state)),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectNoDiagnostics(t, resp.Diagnostics)
	expectValue(t, tf.static(resp.NewState), tf.value(nil))
	expectIdentity(t, resp.NewIdentity, identity)
}

// Iru finds an object by its ID in any spelling, and answers with its own. The framework
// refuses a second read that changes the identity, and that would block every plan.
func TestRead_IDSpelling(t *testing.T) {
	item := func(object string) string { return `{"data":` + object + `}` }
	ade, _ := json.Marshal(integration("ab1", "Example MDM"))
	device, _ := json.Marshal(adeDevice("ab1", "EXAMPLE001"))
	for typeName, answer := range map[typedResource]string{
		"iru_blueprint":    `{"id":"ab1","name":"Core","type":"classic"}`,
		"iru_device":       `{"device_id":"ab1","device_name":"Mac"}`,
		"iru_in_house_app": `{"id":"ab1","name":"Field"}`,
		"iru_library_item": item(itemJSON("screensaver", `{}`, `,"id":"ab1"`)),
		categoryType:       item(`{"id":"ab1","slug":null,"name":"Tools","icon":"app","description":null,"position":2}`),
		adeIntegrationType: item(string(ade)),
		adeDeviceType:      item(string(device)),
		customScriptType:   item(scriptJSON(smallConfiguration, `,"id":"ab1"`)),
	} {
		typeName.expectSpellingAccepted(t, answer, "AB1", attrs{"id": "AB1"}, attrs{"id": "ab1"})
	}
	// The response of a note does not have the ID of its device.
	typedResource("iru_device_note").expectSpellingAccepted(t, `{"note_id":"ab1","content":"Loaner"}`, "d1:AB1",
		attrs{"device_id": "d1", "note_id": "AB1"}, attrs{"device_id": "d1", "note_id": "ab1"})
}

// expectSpellingAccepted imports an object by importID and by the identity spelled, from
// an API that gives answer, and wants two reads after each to give the identity want.
func (r typedResource) expectSpellingAccepted(t *testing.T, answer, importID string, spelled, want attrs) {
	t.Helper()
	tf := r.terraform(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(answer))
	}))
	identity := &tfprotov6.ResourceIdentityData{IdentityData: dynamic(t, spelled.valueOf(identityObject(spelled)))}
	for name, req := range map[string]*tfprotov6.ImportResourceStateRequest{
		"by ID":       {TypeName: tf.typeName, ID: importID},
		"by identity": {TypeName: tf.typeName, Identity: identity},
	} {
		t.Run(string(r)+" "+name, func(t *testing.T) {
			tf.expectReadsTwice(t, tf.importState(req), want)
		})
	}
}

// expectReadsTwice reads an imported resource and then what that read returned, as two
// runs of Terraform do, and wants the identity want after each.
func (tf typedTerraform) expectReadsTwice(t *testing.T, imported *tfprotov6.ImportedResource, want attrs) {
	t.Helper()
	state, identity, private := imported.State, imported.Identity, imported.Private
	for range 2 {
		resp, err := tf.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{
			TypeName: tf.typeName, CurrentState: state, CurrentIdentity: identity, Private: private,
		})
		if err != nil {
			t.Fatal(err)
		}
		expectNoDiagnostics(t, resp.Diagnostics)
		expectIdentity(t, resp.NewIdentity, want)
		state, identity, private = resp.NewState, resp.NewIdentity, resp.Private
	}
}

func expectIdentity(t *testing.T, got *tfprotov6.ResourceIdentityData, want attrs) {
	t.Helper()
	if got == nil || got.IdentityData == nil {
		t.Fatal("no identity")
	}
	object := identityObject(want)
	identity, err := got.IdentityData.Unmarshal(object)
	if err != nil {
		t.Fatal(err)
	}
	expectValue(t, identity, want.valueOf(object))
}

// identityObject returns the type of the identity that a is a value of.
func identityObject(a attrs) tftypes.Object {
	object := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	for name := range a {
		object.AttributeTypes[name] = tftypes.String
	}
	if _, isAssignment := a["library_item_id"]; isAssignment {
		object.AttributeTypes["assignment_node_id"] = tftypes.String
	}
	return object
}
