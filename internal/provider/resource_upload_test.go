package provider

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var uploadObject = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
	"id":            tftypes.String,
	"file_type":     tftypes.String,
	"source":        tftypes.String,
	"source_sha256": tftypes.String,
	"filename":      tftypes.String,
}}

var noUpload = tftypes.NewValue(uploadObject, nil)

// uploadValue is a configuration, plan or state. Any argument may be nil or unknown.
func uploadValue(id, source, sum any) tftypes.Value {
	values := map[string]any{"id": id, "file_type": "webclip_icon", "source": source, "source_sha256": sum, "filename": nil}
	out := map[string]tftypes.Value{}
	for name, value := range values {
		out[name] = tftypes.NewValue(tftypes.String, value)
	}
	return tftypes.NewValue(uploadObject, out)
}

// uploadServer is the Iru API and the storage of one upload, up-1.
type uploadServer struct {
	storageURL string
	missing    bool
	requests   []string
	filenames  []string // of each POST
	state      string   // of the upload, "uploaded" if empty
	sha256     string
	refuse     bool   // the file, by storage
	onRead     func() // runs before a read is answered
}

func (s *uploadServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	switch {
	case r.Method == http.MethodPost:
		var body struct{ Filename string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.filenames = append(s.filenames, body.Filename)
		_, _ = w.Write([]byte(`{"data":{"id":"up-1","upload":{"strategy":"s3_presigned_post","url":"` +
			s.storageURL + `","fields":{"policy":"secret-policy"}}}}`))
	case s.missing:
		http.NotFound(w, r)
	default:
		s.writeUpload(w)
	}
}

func (s *uploadServer) writeUpload(w http.ResponseWriter) {
	if s.onRead != nil {
		s.onRead()
	}
	upload := map[string]any{"id": "up-1", "state": cmp.Or(s.state, "uploaded"), "sha256": nil}
	if s.sha256 != "" {
		upload["sha256"] = s.sha256
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": upload})
}

func (s *uploadServer) expectRequests(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.requests, want) {
		t.Errorf("requests = %q, want %q", s.requests, want)
	}
	s.requests = nil
}

func newUploadTerraform(t *testing.T) (terraform, *uploadServer) {
	t.Helper()
	api := &uploadServer{}
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if api.refuse {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<Error><Policy>secret-policy</Policy></Error>`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(storage.Close)
	api.storageURL = storage.URL + "/signed-path"
	tf := newTerraform(t, api)
	tf.typeName, tf.object = "iru_upload", uploadObject
	return tf, api
}

func sourceFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// planUpload plans a change of prior to source.
func planUpload(t *testing.T, tf terraform, prior tftypes.Value, source any) *tfprotov6.PlanResourceChangeResponse {
	t.Helper()
	return planConfig(t, tf, prior, uploadValue(nil, source, nil))
}

// planConfig plans config, proposing as Terraform does the prior computed values.
func planConfig(t *testing.T, tf terraform, prior, config tftypes.Value) *tfprotov6.PlanResourceChangeResponse {
	t.Helper()
	proposed := config
	if !prior.IsNull() {
		values := attributesOf(t, prior)
		proposed = with(t, with(t, config, "id", values["id"]), "source_sha256", values["source_sha256"])
	}
	resp, err := tf.server.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName: tf.typeName, PriorState: dynamic(t, prior),
		ProposedNewState: dynamic(t, proposed), Config: dynamic(t, config),
	})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func attributesOf(t *testing.T, value tftypes.Value) map[string]tftypes.Value {
	t.Helper()
	values := map[string]tftypes.Value{}
	if err := value.As(&values); err != nil {
		t.Fatal(err)
	}
	return values
}

// with returns a copy of value with one attribute replaced by a string or a Value.
func with(t *testing.T, value tftypes.Value, name string, attribute any) tftypes.Value {
	t.Helper()
	values := maps.Clone(attributesOf(t, value)) // As shares the map of value
	replacement, ok := attribute.(tftypes.Value)
	if !ok {
		replacement = tftypes.NewValue(tftypes.String, attribute)
	}
	values[name] = replacement
	return tftypes.NewValue(uploadObject, values)
}

func expectReplace(t *testing.T, resp *tfprotov6.PlanResourceChangeResponse, want bool) {
	t.Helper()
	expectNoDiagnostics(t, resp.Diagnostics)
	if got := len(resp.RequiresReplace) > 0; got != want {
		t.Errorf("requires replacement = %v (%v), want %v", got, resp.RequiresReplace, want)
	}
}

func createUpload(t *testing.T, tf terraform, source string) tftypes.Value {
	t.Helper()
	resp := planUpload(t, tf, noUpload, source)
	expectNoDiagnostics(t, resp.Diagnostics)
	state, diags := tf.applyConfig(noUpload, tf.static(resp.PlannedState), uploadValue(nil, source, nil))
	expectNoDiagnostics(t, diags)
	return state
}

func TestUpload_Lifecycle(t *testing.T) {
	tf, api := newUploadTerraform(t)
	source := sourceFile(t, "icon.png", "png")
	sum, err := fileSHA256(source)
	if err != nil {
		t.Fatal(err)
	}
	state := createUpload(t, tf, source)
	if want := uploadValue("up-1", source, sum); !state.Equal(want) {
		t.Fatalf("created %v, want %v", state, want)
	}
	api.expectRequests(t, "POST /api/v2/uploads", "GET /api/v2/uploads/up-1")
	if !slices.Equal(api.filenames, []string{"icon.png"}) {
		t.Errorf("file names = %q, want the base name", api.filenames)
	}
	resp := planUpload(t, tf, state, source)
	expectReplace(t, resp, false)
	if planned := tf.static(resp.PlannedState); !planned.Equal(state) {
		t.Errorf("unchanged plan = %v, want %v", planned, state)
	}
	expectReplace(t, planUpload(t, tf, state, sourceFile(t, "icon.png", "other")), true)
	expectReplace(t, planUpload(t, tf, state, tftypes.UnknownValue), true)
	expectMoved(t, tf, state, sum)
	api.expectRequests(t)
	expectReadAndDestroy(t, tf, api, state)
}

// expectMoved checks that another path to the same content only updates the state.
func expectMoved(t *testing.T, tf terraform, state tftypes.Value, sum string) {
	t.Helper()
	moved := sourceFile(t, "renamed.png", "png")
	resp := planUpload(t, tf, state, moved)
	expectReplace(t, resp, false)
	got, diags := tf.applyConfig(state, tf.static(resp.PlannedState), uploadValue(nil, moved, nil))
	expectNoDiagnostics(t, diags)
	if want := uploadValue("up-1", moved, sum); !got.Equal(want) {
		t.Errorf("moved %v, want %v", got, want)
	}
}

func expectReadAndDestroy(t *testing.T, tf terraform, api *uploadServer, state tftypes.Value) {
	t.Helper()
	read, diags := tf.read(state)
	expectNoDiagnostics(t, diags)
	if !read.Equal(state) {
		t.Errorf("read %v, want %v", read, state)
	}
	api.missing = true
	read, diags = tf.read(state)
	expectNoDiagnostics(t, diags)
	if !read.IsNull() {
		t.Errorf("read of a missing upload = %v, want it removed", read)
	}
	api.expectRequests(t, "GET /api/v2/uploads/up-1", "GET /api/v2/uploads/up-1")
	destroyed, diags := tf.applyConfig(state, noUpload, noUpload)
	expectNoDiagnostics(t, diags)
	if !destroyed.IsNull() {
		t.Errorf("destroyed = %v", destroyed)
	}
	api.expectRequests(t)
}

func TestUpload_Filename(t *testing.T) {
	tf, api := newUploadTerraform(t)
	named := with(t, uploadValue(nil, sourceFile(t, "icon.png", "png"), nil), "filename", "logo.png")

	planned, diags := tf.plan(noUpload, named)
	expectNoDiagnostics(t, diags)
	_, diags = tf.applyConfig(noUpload, planned, named)
	expectNoDiagnostics(t, diags)
	if !slices.Equal(api.filenames, []string{"logo.png"}) {
		t.Errorf("file names = %q, want logo.png", api.filenames)
	}
}

func TestUpload_AttributesThatReplace(t *testing.T) {
	tf, _ := newUploadTerraform(t)
	source := sourceFile(t, "icon.png", "png")
	state := createUpload(t, tf, source)
	config := uploadValue(nil, source, nil)

	for name, value := range map[string]string{"filename": "logo.png", "file_type": "wallpaper_image"} {
		t.Run(name, func(t *testing.T) {
			resp := planConfig(t, tf, state, with(t, config, name, value))
			expectReplace(t, resp, true)
			if got := resp.RequiresReplace; len(got) != 1 || !got[0].Equal(tftypes.NewAttributePath().WithAttributeName(name)) {
				t.Errorf("replaced by %v, want %s", got, name)
			}
		})
	}
}

func TestUpload_UnreadableSource(t *testing.T) {
	tf, api := newUploadTerraform(t)
	resp := planUpload(t, tf, noUpload, filepath.Join(t.TempDir(), "absent.png"))
	if len(resp.Diagnostics) != 1 || resp.Diagnostics[0].Summary != "Cannot read source file" {
		t.Errorf("diagnostics = %v", resp.Diagnostics)
	}
	api.expectRequests(t)
}

func TestUpload_FileChangedAfterPlan(t *testing.T) {
	tf, api := newUploadTerraform(t)
	source := sourceFile(t, "icon.png", "png")
	resp := planUpload(t, tf, noUpload, source)
	expectNoDiagnostics(t, resp.Diagnostics)
	if err := os.WriteFile(source, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, diags := tf.applyConfig(noUpload, tf.static(resp.PlannedState), uploadValue(nil, source, nil))
	if len(diags) != 1 || !strings.Contains(diags[0].Summary, "changed since plan") {
		t.Errorf("diagnostics = %v", diags)
	}
	api.expectRequests(t)
}
