package provider

import (
	"context"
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
		"assignment, no blueprint":        {"iru_blueprint_assignment", missing, assignment, assignmentIdentity},
		"assignment, item not in the map": {"iru_blueprint_assignment", empty, assignment, assignmentIdentity},
		"device note": {"iru_device_note", missing, attrs{"id": "d1:n1", "device_id": "d1", "note_id": "n1"},
			attrs{"device_id": "d1", "note_id": "n1"}},
	} {
		t.Run(name, func(t *testing.T) {
			tf := tc.resource.terraform(t, tc.api)
			resp, err := tf.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{
				TypeName: tf.typeName, CurrentState: dynamic(t, tf.value(tc.state)),
			})
			if err != nil {
				t.Fatal(err)
			}
			expectNoDiagnostics(t, resp.Diagnostics)
			expectValue(t, tf.static(resp.NewState), tf.value(nil))
			expectIdentity(t, resp.NewIdentity, tc.identity)
		})
	}
}

func expectIdentity(t *testing.T, got *tfprotov6.ResourceIdentityData, want attrs) {
	t.Helper()
	if got == nil || got.IdentityData == nil {
		t.Fatal("no identity")
	}
	object := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	for name := range want {
		object.AttributeTypes[name] = tftypes.String
	}
	if _, isAssignment := want["library_item_id"]; isAssignment {
		object.AttributeTypes["assignment_node_id"] = tftypes.String
	}
	identity, err := got.IdentityData.Unmarshal(object)
	if err != nil {
		t.Fatal(err)
	}
	expectValue(t, identity, want.valueOf(object))
}
