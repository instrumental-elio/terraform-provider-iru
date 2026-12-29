package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The assignment map tests go through the provider server, as Terraform does, so
// that validation, plan modifiers and semantic equality all take part.

const assignmentMapType = "iru_blueprint_assignment_map"

var assignmentMapObject = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
	"blueprint_id":                 tftypes.String,
	"all_devices_library_item_ids": tftypes.Set{ElementType: tftypes.String},
	"conditional_blocks":           tftypes.String,
}}

// Requests recorded by mapServer.
const (
	getMap    = "GET"
	dryRunMap = "DRY RUN"
	patchMap  = "PATCH"
)

// mapServer is an API with one assignment map, for blueprint b1.
type mapServer struct {
	mu            sync.Mutex
	assignmentMap string           // "" makes the blueprint missing
	getStatus     int              // answers reads with this error, if set
	dryRunStatus  int              // 204 if unset
	saveAs        string           // what a write stores, if not the map it sent
	failWrite     http.HandlerFunc // answers writes, if set
	requests      []string
	written       string
}

func (s *mapServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kind := r.Method
	if r.URL.Query().Get("dry_run") == "true" {
		kind = dryRunMap
	}
	s.requests = append(s.requests, kind)
	status := map[string]int{getMap: s.getStatus, dryRunMap: s.dryRunStatus}[kind]
	switch {
	case status != 0:
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"errors":[{"detail":"refused by the API"}]}`))
		return
	case r.URL.Path != "/api/v2/blueprints/b1" || s.assignmentMap == "":
		http.NotFound(w, r)
		return
	case kind == dryRunMap:
		w.WriteHeader(http.StatusNoContent)
		return
	case kind == patchMap && s.failWrite != nil:
		s.failWrite(w, r)
		return
	case kind == patchMap:
		s.save(r)
	}
	_, _ = w.Write([]byte(`{"data":{"id":"b1","name":"Core","assignment_map":` + s.assignmentMap + `}}`))
}

func (s *mapServer) save(r *http.Request) {
	var body struct {
		AssignmentMap json.RawMessage `json:"assignment_map"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.written = string(body.AssignmentMap)
	s.assignmentMap = s.written
	if s.saveAs != "" {
		s.assignmentMap = s.saveAs
	}
}

func (s *mapServer) expectRequests(t *testing.T, want ...string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.requests, want) {
		t.Errorf("requests = %q, want %q", s.requests, want)
	}
	s.requests = nil
}

// localProvider is the provider with a client for a local server.
type localProvider struct {
	*iruProvider
	client *client.Client
}

func (p localProvider) Configure(_ context.Context, _ provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	resp.ResourceData = p.client
	resp.ListResourceData = p.client
}

// terraform sends the requests Terraform core would for one resource type.
type terraform struct {
	t        *testing.T
	server   tfprotov6.ProviderServer
	typeName string
	object   tftypes.Object
}

// newLocalClient returns a client for a server with api.
func newLocalClient(t *testing.T, api http.Handler) *client.Client {
	t.Helper()
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	return client.New(srv.URL, "test-token", "test")
}

func newTerraform(t *testing.T, api http.Handler) terraform {
	t.Helper()
	local := localProvider{&iruProvider{}, newLocalClient(t, api)}
	server, err := providerserver.NewProtocol6WithError(local)()
	if err != nil {
		t.Fatal(err)
	}
	config := tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"api_url": tftypes.String, "api_token": tftypes.String,
	}}, map[string]tftypes.Value{
		"api_url": tftypes.NewValue(tftypes.String, nil), "api_token": tftypes.NewValue(tftypes.String, nil),
	})
	_, err = server.ConfigureProvider(context.Background(), &tfprotov6.ConfigureProviderRequest{Config: dynamic(t, config)})
	if err != nil {
		t.Fatal(err)
	}
	return terraform{t, server, assignmentMapType, assignmentMapObject}
}

func (tf terraform) validate(config tftypes.Value) []*tfprotov6.Diagnostic {
	tf.t.Helper()
	resp, err := tf.server.ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
		TypeName: tf.typeName, Config: dynamic(tf.t, config),
		ClientCapabilities: &tfprotov6.ValidateResourceConfigClientCapabilities{WriteOnlyAttributesAllowed: true},
	})
	if err != nil {
		tf.t.Fatal(err)
	}
	return resp.Diagnostics
}

func (tf terraform) plan(prior, config tftypes.Value) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.planProposed(prior, config, config)
}

func (tf terraform) planProposed(prior, proposed, config tftypes.Value) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	resp := tf.planChange(prior, proposed, config)
	return tf.static(resp.PlannedState), resp.Diagnostics
}

// replaces reports whether the change replaces the resource.
func (tf terraform) replaces(prior, proposed, config tftypes.Value) bool {
	tf.t.Helper()
	resp := tf.planChange(prior, proposed, config)
	expectNoDiagnostics(tf.t, resp.Diagnostics)
	return len(resp.RequiresReplace) > 0
}

func (tf terraform) planChange(prior, proposed, config tftypes.Value) *tfprotov6.PlanResourceChangeResponse {
	tf.t.Helper()
	resp, err := tf.server.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName: tf.typeName, PriorState: dynamic(tf.t, prior),
		ProposedNewState: dynamic(tf.t, proposed), Config: dynamic(tf.t, config),
	})
	if err != nil {
		tf.t.Fatal(err)
	}
	return resp
}

func (tf terraform) apply(prior, planned tftypes.Value) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.applyConfig(prior, planned, planned)
}

func (tf terraform) applyConfig(prior, planned, config tftypes.Value) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	resp, err := tf.server.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName: tf.typeName, PriorState: dynamic(tf.t, prior),
		PlannedState: dynamic(tf.t, planned), Config: dynamic(tf.t, config),
	})
	if err != nil {
		tf.t.Fatal(err)
	}
	return tf.static(resp.NewState), resp.Diagnostics
}

func (tf terraform) read(state tftypes.Value) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	resp, err := tf.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{
		TypeName: tf.typeName, CurrentState: dynamic(tf.t, state),
	})
	if err != nil {
		tf.t.Fatal(err)
	}
	return tf.static(resp.NewState), resp.Diagnostics
}

func dynamic(t *testing.T, value tftypes.Value) *tfprotov6.DynamicValue {
	t.Helper()
	out, err := tfprotov6.NewDynamicValue(value.Type(), value)
	if err != nil {
		t.Fatal(err)
	}
	return &out
}

func (tf terraform) static(value *tfprotov6.DynamicValue) tftypes.Value {
	tf.t.Helper()
	if value == nil {
		return tftypes.NewValue(tf.object, nil)
	}
	out, err := value.Unmarshal(tf.object)
	if err != nil {
		tf.t.Fatal(err)
	}
	return out
}

var noMap = tftypes.NewValue(assignmentMapObject, nil)

// mapResource is a configuration, plan or state. Any argument may be unknown.
func mapResource(blueprintID, blocks any, items ...any) tftypes.Value {
	elements := make([]tftypes.Value, len(items))
	for i, item := range items {
		elements[i] = tftypes.NewValue(tftypes.String, item)
	}
	return tftypes.NewValue(assignmentMapObject, map[string]tftypes.Value{
		"blueprint_id":                 tftypes.NewValue(tftypes.String, blueprintID),
		"all_devices_library_item_ids": tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, elements),
		"conditional_blocks":           tftypes.NewValue(tftypes.String, blocks),
	})
}

func expectValue(t *testing.T, got, want tftypes.Value) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func expectNoDiagnostics(t *testing.T, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	for _, d := range diags {
		t.Errorf("unexpected %s: %s: %s", d.Severity, d.Summary, d.Detail)
	}
}

// expectDiagnostic wants exactly one diagnostic, of this severity, containing text.
func expectDiagnostic(t *testing.T, diags []*tfprotov6.Diagnostic, severity tfprotov6.DiagnosticSeverity, text string) {
	t.Helper()
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diags))
	}
	d := diags[0]
	if d.Severity != severity || !strings.Contains(d.Summary+"\n"+d.Detail, text) {
		t.Errorf("got %s: %s: %s\nwant %s containing %q", d.Severity, d.Summary, d.Detail, severity, text)
	}
}
