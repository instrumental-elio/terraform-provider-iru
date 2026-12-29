package provider

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	nothingSaved = "Nothing was saved"
	unknownSaved = "may or may not have saved the change. Run terraform plan"
)

func refuse(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
}

var writeFailures = []struct {
	name  string
	write http.HandlerFunc
	text  string
}{
	{"422", refuse(http.StatusUnprocessableEntity), nothingSaved},
	{"429", refuse(http.StatusTooManyRequests), nothingSaved},
	{"502", refuse(http.StatusBadGateway), unknownSaved},
	{"dropped connection", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, unknownSaved},
	{"unreadable response", refuse(http.StatusOK), unknownSaved},
}

// A failed write is never sent again: a change made in Iru in between would be lost.
func TestAssignmentMap_FailedWriteIsSentOnce(t *testing.T) {
	priors := map[string]tftypes.Value{"create": noMap, "update": mapResource("b1", `[]`)}
	for _, failure := range writeFailures {
		for operation, prior := range priors {
			t.Run(operation+" "+failure.name, func(t *testing.T) {
				api := &mapServer{assignmentMap: emptyMap, failWrite: failure.write}
				state, diags := newTerraform(t, api).apply(prior, mapResource("b1", `[]`, "x"))
				expectDiagnostic(t, diags, isError, failure.text)
				api.expectRequests(t, getMap, patchMap)
				expectValue(t, state, prior)
			})
		}
	}
}

func TestAssignmentMap_PlanCreateCheckFailure(t *testing.T) {
	cases := map[int]tfprotov6.DiagnosticSeverity{
		http.StatusBadRequest:          isError,
		http.StatusNotFound:            isError,
		http.StatusUnprocessableEntity: isError,
		http.StatusUnauthorized:        isWarning,
		http.StatusForbidden:           isWarning,
	}
	for status, severity := range cases {
		t.Run(http.StatusText(status), func(t *testing.T) {
			api := &mapServer{assignmentMap: emptyMap, getStatus: status}
			_, diags := newTerraform(t, api).plan(noMap, mapResource("b1", `[]`, "x"))
			expectDiagnostic(t, diags, severity, "blueprint b1")
			expectDiagnostic(t, diags, severity, "refused by the API")
			api.expectRequests(t, getMap)
		})
	}
}

func TestAssignmentMap_PlanRejectsUnusableMap(t *testing.T) {
	cases := map[string]struct{ assignmentMap, text string }{
		"no map":        {`null`, "no assignment map"},
		"incomplete":    {`{"all_devices":{"library_item_ids":[]}}`, "conditional_blocks"},
		"unknown field": {mapInIru(`[{"schedule":"daily"}]`, `[]`), `"schedule"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			api := &mapServer{assignmentMap: tc.assignmentMap}
			_, diags := newTerraform(t, api).plan(noMap, mapResource("b1", `[]`, "x"))
			expectDiagnostic(t, diags, isError, tc.text)
			api.expectRequests(t, getMap)
		})
	}
}

func TestAssignmentMap_PlanRejectsDryRunThatMayHaveSaved(t *testing.T) {
	api := &mapServer{assignmentMap: emptyMap, dryRunStatus: http.StatusOK}
	_, diags := newTerraform(t, api).plan(mapResource("b1", `[]`), mapResource("b1", `[]`, "x"))
	expectDiagnostic(t, diags, isError, "may have saved")
}

// These failures are retried by the client, so they are not sent here.
func TestPlanDiagnostics_UnreachableAPIIsAWarning(t *testing.T) {
	for _, err := range []error{
		&client.TransportError{Err: errors.New("connection refused")},
		&client.APIError{StatusCode: http.StatusTooManyRequests},
		&client.APIError{StatusCode: http.StatusBadGateway},
	} {
		diags := planDiagnostics(fmt.Errorf("reading: %w", err))
		if diags.HasError() || diags.WarningsCount() != 1 {
			t.Errorf("%v: got %v, want one warning", err, diags)
		}
	}
}

// Terraform still has the old blueprint's map at this address, so an import alone
// would fail.
func TestAssignmentMap_ReplacementImportAdvice(t *testing.T) {
	const remove = "terraform state rm iru_blueprint_assignment_map.<name>"
	api := &mapServer{assignmentMap: otherMap}
	tf := newTerraform(t, api)
	_, diags := tf.plan(mapResource("b0", `[]`), mapResource("b1", `[]`, "x"))
	if len(diags) != 2 {
		t.Fatalf("got %d diagnostics, want a warning and an error", len(diags))
	}
	detail := diags[1].Detail
	removeAt, importAt := strings.Index(detail, remove), strings.Index(detail, "terraform import ")
	if removeAt < 0 || importAt < removeAt {
		t.Errorf("want state rm before import, got: %s", detail)
	}
	_, diags = tf.plan(noMap, mapResource("b1", `[]`, "x"))
	if strings.Contains(diags[0].Detail, "state rm") {
		t.Errorf("nothing is in state, got: %s", diags[0].Detail)
	}
}
