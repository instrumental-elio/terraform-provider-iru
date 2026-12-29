package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// These tests run a resource's Update and inspect the request that reaches the API:
// an attribute the configuration leaves out must not be sent as false or "".

type sentRequest struct {
	contentType string
	body        string
	form        map[string][]string
}

func capture(t *testing.T, response string) (*client.Client, *sentRequest) {
	t.Helper()
	sent := &sentRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.contentType = r.Header.Get("Content-Type")
		if strings.HasPrefix(sent.contentType, "multipart/") {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
			}
			sent.form = r.MultipartForm.Value
		} else {
			b, _ := io.ReadAll(r.Body)
			sent.body = string(b)
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)
	return client.New(srv.URL, "test-token", "test"), sent
}

func runUpdate(t *testing.T, r resource.Resource, planned map[string]any) {
	t.Helper()
	ctx := context.Background()
	state, identity := emptyStateAndIdentity(t, r)
	for name, value := range planned {
		if d := state.SetAttribute(ctx, path.Root(name), value); d.HasError() {
			t.Fatal(d)
		}
	}
	resp := &resource.UpdateResponse{State: state, Identity: identity}
	r.Update(ctx, resource.UpdateRequest{Plan: tfsdk.Plan(state), State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
}

func TestCustomProfileUpdate_OmitsUnsetFlags(t *testing.T) {
	c, sent := capture(t, `{"id":"1","name":"p","active":true,"runs_on_mac":false,"runs_on_iphone":true}`)
	runUpdate(t, &customProfileResource{client: c}, map[string]any{
		"id": "1", "name": "p", "profile_file": "<plist/>",
		"active":         types.BoolUnknown(),
		"runs_on_mac":    false,
		"runs_on_iphone": types.BoolUnknown(),
		"runs_on_ipad":   types.BoolUnknown(),
		"runs_on_tv":     types.BoolUnknown(),
	})
	for _, name := range []string{"active", "runs_on_iphone", "runs_on_ipad", "runs_on_tv"} {
		if v, ok := sent.form[name]; ok {
			t.Errorf("%s = %v was sent although unset", name, v)
		}
	}
	if v := sent.form["runs_on_mac"]; len(v) != 1 || v[0] != "false" {
		t.Errorf("runs_on_mac = %v, want an explicit false to be sent", v)
	}
}

func TestCustomProfileFlags_KeepStateInPlan(t *testing.T) {
	var resp resource.SchemaResponse
	NewCustomProfileResource().Schema(context.Background(), resource.SchemaRequest{}, &resp)
	for _, name := range []string{"active", "runs_on_mac", "runs_on_iphone", "runs_on_ipad", "runs_on_tv"} {
		if len(resp.Schema.Attributes[name].(schema.BoolAttribute).PlanModifiers) == 0 {
			t.Errorf("%s would plan as (known after apply) on every update", name)
		}
	}
}

func TestBlueprintUpdate_OmitsUnsetEnrollmentCodeIsActive(t *testing.T) {
	c, sent := capture(t, `{"id":"1","name":"b","enrollment_code":{"code":"1234","is_active":true}}`)
	enrollment := types.ObjectValueMust(enrollmentCodeAttrTypes, map[string]attr.Value{
		"code": types.StringValue("1234"), "is_active": types.BoolUnknown(),
	})
	runUpdate(t, &blueprintResource{client: c}, map[string]any{"id": "1", "name": "b", "enrollment_code": enrollment})
	form, err := url.ParseQuery(sent.body)
	if err != nil {
		t.Fatal(err)
	}
	if form.Has("enrollment_code.is_active") {
		t.Errorf("is_active = %q was sent although unset", form.Get("enrollment_code.is_active"))
	}
	if form.Get("enrollment_code.code") != "1234" {
		t.Errorf("code = %q, want 1234", form.Get("enrollment_code.code"))
	}
}
