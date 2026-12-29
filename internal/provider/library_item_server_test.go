package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The library item tests go through the provider server, as Terraform does.

const libraryItemType = "iru_library_item"

var (
	familySet         = tftypes.Set{ElementType: tftypes.String}
	libraryItemObject = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"id":                         tftypes.String,
		"type":                       tftypes.String,
		"name":                       tftypes.String,
		"is_active":                  tftypes.Bool,
		"install_on_device_families": familySet,
		"catalog_entry_id":           tftypes.String,
		"label":                      tftypes.String,
		"icon_id":                    tftypes.String,
		"configuration":              tftypes.String,
		"self_service":               tftypes.String,
		"liftoff":                    tftypes.String,
		"configuration_wo":           tftypes.String,
		"configuration_wo_version":   tftypes.Number,
	}}
	noItem  = tftypes.NewValue(libraryItemObject, nil)
	unknown = tftypes.UnknownValue
)

// attrs are the attributes of an item that are not null. A value may be unknown.
type attrs map[string]any

// with returns a copy of a with changes laid over it.
func (a attrs) with(changes attrs) attrs {
	out := attrs{}
	for _, layer := range []attrs{a, changes} {
		for name, value := range layer {
			out[name] = value
		}
	}
	return out
}

func (a attrs) value() tftypes.Value { return a.valueOf(libraryItemObject) }

// valueOf returns a as a value of object. A nested attrs is a nested object.
func (a attrs) valueOf(object tftypes.Object) tftypes.Value {
	for name := range a {
		if object.AttributeTypes[name] == nil {
			panic("no attribute " + name)
		}
	}
	values := map[string]tftypes.Value{}
	for name, attributeType := range object.AttributeTypes {
		switch value := a[name].(type) {
		case attrs:
			values[name] = value.valueOf(attributeType.(tftypes.Object))
		case []string:
			elements := []tftypes.Value{}
			for _, element := range value {
				elements = append(elements, tftypes.NewValue(tftypes.String, element))
			}
			values[name] = tftypes.NewValue(attributeType, elements)
		default:
			values[name] = tftypes.NewValue(attributeType, value)
		}
	}
	return tftypes.NewValue(object, values)
}

// itemRequest is a request without its host. body is "" for GET and DELETE.
type itemRequest struct{ method, path, body string }

// requestLog holds the requests that a fake API received. Its owner locks it.
type requestLog struct {
	sync.Mutex
	requests []itemRequest
}

// record adds r and returns its body.
func (l *requestLog) record(r *http.Request) []byte {
	body, _ := io.ReadAll(r.Body)
	l.requests = append(l.requests, itemRequest{r.Method, r.URL.Path, string(body)})
	return body
}

// itemServer is an API that answers every read and write with item.
type itemServer struct {
	requestLog
	item   string // "" makes the item missing
	status int    // answers writes with this status and error, if set
	error  string
}

func (s *itemServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	s.record(r)
	switch {
	case s.status != 0 && r.Method != http.MethodGet:
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(s.error))
	case s.item == "":
		http.NotFound(w, r)
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		_, _ = w.Write([]byte(`{"data":` + s.item + `}`))
	}
}

// expectRequests compares the requests since the last call. Bodies are compared as JSON.
func (l *requestLog) expectRequests(t *testing.T, want ...itemRequest) {
	t.Helper()
	l.Lock()
	defer l.Unlock()
	got := l.requests
	l.requests = nil
	if !slices.EqualFunc(got, want, func(a, b itemRequest) bool {
		return a.method == b.method && a.path == b.path && canonicalBody(a.body) == canonicalBody(b.body)
	}) {
		t.Errorf("requests = %q\nwant       %q", got, want)
	}
}

func canonicalBody(body string) string {
	var value any
	if json.Unmarshal([]byte(body), &value) != nil {
		return body
	}
	out, _ := json.Marshal(value)
	return string(out)
}

func getItem() itemRequest { return itemRequest{"GET", "/api/v2/library-items/i1", ""} }
func postItem(body string) itemRequest {
	return itemRequest{"POST", "/api/v2/library-items", body}
}
func patchItem(body string) itemRequest {
	return itemRequest{"PATCH", "/api/v2/library-items/i1", body}
}

type itemTerraform struct{ terraform }

func newItemTerraform(t *testing.T, api http.Handler) itemTerraform {
	t.Helper()
	tf := newTerraform(t, api)
	tf.typeName, tf.object = libraryItemType, libraryItemObject
	return itemTerraform{tf}
}

func (tf itemTerraform) validate(config attrs) []*tfprotov6.Diagnostic {
	tf.t.Helper()
	return tf.terraform.validate(config.value())
}

// plan proposes, as Terraform does, the prior value of each computed attribute that
// is not configured. The write-only attribute is never proposed. A nil prior creates.
func (tf itemTerraform) plan(prior, config attrs) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.planProposed(prior.stateValue(), propose(prior, config), config.value())
}

func propose(prior, config attrs) tftypes.Value {
	proposed := config.with(attrs{"configuration_wo": nil})
	for _, name := range []string{"id", "name", "is_active", "install_on_device_families", "catalog_entry_id"} {
		if proposed[name] == nil {
			proposed[name] = prior[name]
		}
	}
	return proposed.value()
}

// replaces reports whether a change from prior to config replaces the item.
func (tf itemTerraform) replaces(prior, config attrs) bool {
	tf.t.Helper()
	return tf.terraform.replaces(prior.value(), propose(prior, config), config.value())
}

func (a attrs) stateValue() tftypes.Value {
	if a == nil {
		return noItem
	}
	return a.value()
}

// apply plans config and applies the plan. A warning of the plan is not checked.
func (tf itemTerraform) apply(prior, config attrs) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	planned, diags := tf.plan(prior, config)
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			tf.t.Fatalf("plan: %s: %s", d.Summary, d.Detail)
		}
	}
	return tf.applyConfig(prior.stateValue(), planned, config.value())
}

func (tf itemTerraform) read(state attrs) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.terraform.read(state.value())
}

// importItem imports item i1 and reads it, as Terraform does.
func (tf terraform) importItem() (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.importByID("i1")
}

// importByID imports the resource with this ID and reads it, as Terraform does.
func (tf terraform) importByID(id string) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	imported := tf.importState(&tfprotov6.ImportResourceStateRequest{TypeName: tf.typeName, ID: id})
	return tf.read(tf.static(imported.State))
}

func (tf terraform) importState(req *tfprotov6.ImportResourceStateRequest) *tfprotov6.ImportedResource {
	tf.t.Helper()
	resp, err := tf.server.ImportResourceState(context.Background(), req)
	if err != nil {
		tf.t.Fatal(err)
	}
	expectNoDiagnostics(tf.t, resp.Diagnostics)
	if len(resp.ImportedResources) != 1 {
		tf.t.Fatalf("imported %d resources", len(resp.ImportedResources))
	}
	return resp.ImportedResources[0]
}

func expectNoSecret(t *testing.T, state tftypes.Value, diags []*tfprotov6.Diagnostic, secrets ...string) {
	t.Helper()
	text := state.String()
	for _, d := range diags {
		text += d.Summary + d.Detail
	}
	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Errorf("the state or a diagnostic contains the secret %q", secret)
		}
	}
}
