package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// These tests run a resource's Update and inspect the request that reaches the API:
// an attribute the configuration leaves out must not be sent as false or "".

type sentRequest struct{ body string }

func capture(t *testing.T, response string) (*client.Client, *sentRequest) {
	t.Helper()
	sent := &sentRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent.body = string(b)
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
