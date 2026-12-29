package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	isError   = tfprotov6.DiagnosticSeverityError
	isWarning = tfprotov6.DiagnosticSeverityWarning

	emptyMap = `{"all_devices":{"library_item_ids":[]},"conditional_blocks":[]}`
	otherMap = `{"all_devices":{"library_item_ids":["other"]},"conditional_blocks":[]}`
)

// macRule is one block that gives items (a JSON array) to supervised devices, as a
// person would write it: without IDs or empty fields.
func macRule(items string) string {
	return `[{"conditional_nodes":[{"conditions":{"type":"condition","attribute_id":"device.supervised",` +
		`"operator":"is","value":true},"library_item_ids":` + items + `}]}]`
}

// macRuleInIru is the same block as the API returns it and the provider formats it.
func macRuleInIru(items string) string {
	return `[{"conditional_nodes":[{"conditions":{"attribute_id":"device.supervised","operator":"is",` +
		`"type":"condition","value":true},"id":"n1","library_item_ids":` + items + `,"nested_block":null}],` +
		`"else_node":{"id":"e1","library_item_ids":[],"nested_block":null},"id":"c1"}]`
}

func mapInIru(blocks, items string) string {
	return `{"all_devices":{"library_item_ids":` + items + `},"conditional_blocks":` + blocks + `}`
}

func TestAssignmentMap_CreateRefusesToOverwrite(t *testing.T) {
	const command = "terraform import iru_blueprint_assignment_map.<name> b1"
	api := &mapServer{assignmentMap: otherMap}
	tf := newTerraform(t, api)
	config := mapResource("b1", macRule(`["a"]`), "x")

	_, diags := tf.plan(noMap, config)
	expectDiagnostic(t, diags, isError, command)
	api.expectRequests(t, getMap)

	state, diags := tf.apply(noMap, config)
	expectDiagnostic(t, diags, isError, command)
	api.expectRequests(t, getMap)
	expectValue(t, state, noMap)
}

func TestAssignmentMap_CreateAdoptsEqualMap(t *testing.T) {
	api := &mapServer{assignmentMap: mapInIru(macRuleInIru(`["b","a"]`), `["y","x"]`)}
	tf := newTerraform(t, api)
	config := mapResource("b1", macRule(`["a","b"]`), "x", "y")

	planned, diags := tf.plan(noMap, config)
	expectNoDiagnostics(t, diags)
	state, diags := tf.apply(noMap, planned)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, getMap, getMap)
	expectValue(t, state, config)
}

func TestAssignmentMap_CreateOnEmptyMapWrites(t *testing.T) {
	api := &mapServer{assignmentMap: emptyMap}
	tf := newTerraform(t, api)
	config := mapResource("b1", macRule(`["a"]`), "x")

	planned, diags := tf.plan(noMap, config)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, getMap, dryRunMap)
	state, diags := tf.apply(noMap, planned)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, getMap, patchMap)
	expectValue(t, state, config)
	if !strings.Contains(api.written, `["x"]`) || !strings.Contains(api.written, `["a"]`) {
		t.Errorf("wrote %s", api.written)
	}
}

func TestAssignmentMap_CreateReportsDifferentResult(t *testing.T) {
	api := &mapServer{assignmentMap: emptyMap, saveAs: otherMap}
	state, diags := newTerraform(t, api).apply(noMap, mapResource("b1", `[]`, "x"))
	expectDiagnostic(t, diags, isError, "different assignment map")
	api.expectRequests(t, getMap, patchMap)
	expectValue(t, state, noMap)
}

func TestAssignmentMap_UpdateRefusesStaleState(t *testing.T) {
	api := &mapServer{assignmentMap: otherMap}
	prior := mapResource("b1", `[]`, "x")
	state, diags := newTerraform(t, api).apply(prior, mapResource("b1", `[]`, "x", "y"))
	expectDiagnostic(t, diags, isError, "Run terraform plan again")
	api.expectRequests(t, getMap)
	expectValue(t, state, prior)
}

func TestAssignmentMap_UpdateAdoptsMapEqualToPlan(t *testing.T) {
	api := &mapServer{assignmentMap: mapInIru(`[]`, `["y","x"]`)}
	planned := mapResource("b1", `[]`, "x", "y")
	state, diags := newTerraform(t, api).apply(mapResource("b1", `[]`, "x"), planned)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, getMap)
	expectValue(t, state, planned)
}

func TestAssignmentMap_UpdateReportsDifferentResult(t *testing.T) {
	api := &mapServer{assignmentMap: mapInIru(`[]`, `["x"]`), saveAs: otherMap}
	prior := mapResource("b1", `[]`, "x")
	state, diags := newTerraform(t, api).apply(prior, mapResource("b1", `[]`, "x", "y"))
	expectDiagnostic(t, diags, isError, "different assignment map")
	api.expectRequests(t, getMap, patchMap)
	expectValue(t, state, prior)
}

func TestAssignmentMap_UpdateKeepsConfiguredJSON(t *testing.T) {
	api := &mapServer{
		assignmentMap: mapInIru(macRuleInIru(`["a"]`), `[]`),
		saveAs:        mapInIru(macRuleInIru(`["b","a"]`), `[]`),
	}
	tf := newTerraform(t, api)
	config := mapResource("b1", macRule(`["a","b"]`))

	planned, diags := tf.plan(mapResource("b1", macRule(`["a"]`)), config)
	expectNoDiagnostics(t, diags)
	state, diags := tf.apply(mapResource("b1", macRule(`["a"]`)), planned)
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, dryRunMap, getMap, patchMap)
	expectValue(t, state, config)
}

func TestAssignmentMap_ReadDetectsConsoleChange(t *testing.T) {
	api := &mapServer{assignmentMap: mapInIru(macRuleInIru(`["b","a"]`), `["x"]`)}
	tf := newTerraform(t, api)
	prior := mapResource("b1", macRule(`["a","b"]`), "x")

	state, diags := tf.read(prior)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, prior)

	api.assignmentMap = mapInIru(macRuleInIru(`["a"]`), `["x"]`)
	state, diags = tf.read(prior)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, mapResource("b1", macRuleInIru(`["a"]`), "x"))
}

func TestAssignmentMap_ReadAfterImport(t *testing.T) {
	api := &mapServer{assignmentMap: mapInIru(macRuleInIru(`["a"]`), `["x"]`)}
	imported := tftypes.NewValue(assignmentMapObject, map[string]tftypes.Value{
		"blueprint_id":                 tftypes.NewValue(tftypes.String, "b1"),
		"all_devices_library_item_ids": tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, nil),
		"conditional_blocks":           tftypes.NewValue(tftypes.String, nil),
	})
	state, diags := newTerraform(t, api).read(imported)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, mapResource("b1", macRuleInIru(`["a"]`), "x"))
}

func TestAssignmentMap_ReadRemovesMissingBlueprint(t *testing.T) {
	state, diags := newTerraform(t, &mapServer{}).read(mapResource("b1", `[]`))
	expectNoDiagnostics(t, diags)
	expectValue(t, state, noMap)
}

func TestAssignmentMap_ReadRefusesUnknownField(t *testing.T) {
	api := &mapServer{assignmentMap: mapInIru(`[{"schedule":"daily"}]`, `[]`)}
	prior := mapResource("b1", `[]`)
	_, diags := newTerraform(t, api).read(prior)
	expectDiagnostic(t, diags, isError, `"schedule"`)
}

func TestAssignmentMap_PlanSuppressesEquivalentJSON(t *testing.T) {
	api := &mapServer{assignmentMap: emptyMap}
	prior := mapResource("b1", macRuleInIru(`["b","a"]`), "x")
	planned, diags := newTerraform(t, api).plan(prior, mapResource("b1", macRule(`["a","b"]`), "x"))
	expectNoDiagnostics(t, diags)
	api.expectRequests(t)
	expectValue(t, planned, prior)
}

func TestAssignmentMap_PlanDryRun(t *testing.T) {
	cases := []struct {
		status   int
		severity tfprotov6.DiagnosticSeverity
	}{
		{http.StatusNoContent, tfprotov6.DiagnosticSeverityInvalid},
		{http.StatusBadRequest, isError},
		{http.StatusNotFound, isError},
		{http.StatusConflict, isError},
		{http.StatusUnprocessableEntity, isError},
		{http.StatusForbidden, isWarning},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			api := &mapServer{assignmentMap: emptyMap}
			if tc.severity != tfprotov6.DiagnosticSeverityInvalid {
				api.dryRunStatus = tc.status
			}
			_, diags := newTerraform(t, api).plan(mapResource("b1", `[]`), mapResource("b1", `[]`, "x"))
			api.expectRequests(t, dryRunMap)
			if tc.severity == tfprotov6.DiagnosticSeverityInvalid {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, tc.severity, "validating the assignment map of blueprint b1")
		})
	}
}

func TestAssignmentMap_PlanCreateCheckFailure(t *testing.T) {
	cases := map[int]tfprotov6.DiagnosticSeverity{
		http.StatusNotFound:            isError,
		http.StatusUnprocessableEntity: isError,
		http.StatusForbidden:           isWarning,
	}
	for status, severity := range cases {
		t.Run(http.StatusText(status), func(t *testing.T) {
			api := &mapServer{assignmentMap: emptyMap, getStatus: status}
			_, diags := newTerraform(t, api).plan(noMap, mapResource("b1", `[]`, "x"))
			expectDiagnostic(t, diags, severity, "b1")
			api.expectRequests(t, getMap)
		})
	}
}

func TestAssignmentMap_PlanSkipsUnknown(t *testing.T) {
	cases := map[string]tftypes.Value{
		"set element":        mapResource("b1", `[]`, "x", tftypes.UnknownValue),
		"conditional_blocks": mapResource("b1", tftypes.UnknownValue, "x"),
		"blueprint_id":       mapResource(tftypes.UnknownValue, `[]`, "x"),
	}
	for name, config := range cases {
		t.Run(name, func(t *testing.T) {
			api := &mapServer{assignmentMap: otherMap}
			tf := newTerraform(t, api)
			planned, diags := tf.plan(noMap, config)
			expectNoDiagnostics(t, diags)
			expectValue(t, planned, config)
			_, diags = tf.plan(mapResource("b1", `[]`), config)
			for _, d := range diags {
				if d.Severity == isError {
					t.Errorf("%s: %s", d.Summary, d.Detail)
				}
			}
			api.expectRequests(t)
		})
	}
}

// A replacement is checked like a create, and must not carry over the IDs that the
// state holds for the old blueprint's blocks.
func TestAssignmentMap_PlanReplacement(t *testing.T) {
	prior := mapResource("b0", macRuleInIru(`["a"]`), "x")
	config := mapResource("b1", macRule(`["a"]`), "x")

	api := &mapServer{assignmentMap: emptyMap}
	planned, diags := newTerraform(t, api).plan(prior, config)
	expectDiagnostic(t, diags, isWarning, "b0")
	api.expectRequests(t, getMap, dryRunMap)
	expectValue(t, planned, config)

	api = &mapServer{assignmentMap: otherMap}
	_, diags = newTerraform(t, api).plan(prior, config)
	if len(diags) != 2 || diags[1].Severity != isError {
		t.Errorf("got %d diagnostics, want the warning and an error", len(diags))
	}
	api.expectRequests(t, getMap)
}

func TestAssignmentMap_DestroySendsNothing(t *testing.T) {
	api := &mapServer{assignmentMap: otherMap}
	tf := newTerraform(t, api)
	prior := mapResource("b1", `[]`, "other")
	planned, diags := tf.plan(prior, noMap)
	expectDiagnostic(t, diags, isWarning, "stay in Iru")
	state, diags := tf.apply(prior, planned)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, noMap)
	api.expectRequests(t)
}

func TestAssignmentMap_InvalidJSONFailsValidation(t *testing.T) {
	tf := newTerraform(t, &mapServer{})
	diags := tf.validate(mapResource("b1", `[{"conditional_nodes":[{"librry_item_ids":["a"]}]}]`))
	expectDiagnostic(t, diags, isError, `"librry_item_ids"`)
	if want := tftypes.NewAttributePath().WithAttributeName("conditional_blocks"); !diags[0].Attribute.Equal(want) {
		t.Errorf("error is on %s, want %s", diags[0].Attribute, want)
	}
	expectNoDiagnostics(t, tf.validate(mapResource("b1", macRule(`["a"]`))))
	expectNoDiagnostics(t, tf.validate(mapResource("b1", tftypes.UnknownValue)))
}
