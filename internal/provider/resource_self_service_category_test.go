package provider

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const categoryType typedResource = "iru_self_service_category"

var (
	toolsConfig = attrs{"name": "Tools", "description": "For work"}
	toolsState  = toolsConfig.with(attrs{"id": "c1", "icon": "app"})
)

// destroy deletes the resource with this state.
func (tf typedTerraform) destroy(state attrs) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.applyConfig(tf.value(state), tf.value(nil), tf.value(nil))
}

func TestCategory_Lifecycle(t *testing.T) {
	api := newCategoryServer()
	tf := categoryType.terraform(t, api)
	expectNoDiagnostics(t, tf.validate(toolsConfig))
	created, diags := tf.apply(nil, toolsConfig)
	expectNoDiagnostics(t, diags)
	expectValue(t, created, tf.value(toolsState))
	api.expectRequests(t, postCategory(`{"name":"Tools","description":"For work"}`))
	tf.expectSettled(toolsState, toolsConfig)

	imported, diags := tf.importByID("C1")
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(toolsState))
	expectValue(t, tf.plan(toolsState, toolsConfig), tf.value(toolsState))
	api.expectRequests(t, getCategory("c1"), getCategory("C1"))

	renamed := toolsConfig.with(attrs{"name": "Work tools"})
	if tf.replaces(toolsState, renamed) {
		t.Error("a new name replaces the category")
	}
	updated, diags := tf.apply(toolsState, renamed)
	expectNoDiagnostics(t, diags)
	expectValue(t, updated, tf.value(toolsState.with(renamed)))
	api.expectRequests(t, patchCategory("c1", `{"name":"Work tools"}`))

	_, diags = tf.destroy(toolsState.with(renamed))
	expectNoDiagnostics(t, diags)
	api.expectRequests(t, deleteCategory("c1"))
}

func TestCategory_ClearDescription(t *testing.T) {
	api := newCategoryServer()
	tf := categoryType.terraform(t, api)
	bare, bareState := attrs{"name": "Tools"}, toolsState.with(attrs{"description": nil})
	created, diags := tf.apply(nil, bare)
	expectNoDiagnostics(t, diags)
	expectValue(t, created, tf.value(bareState))

	_, diags = tf.apply(bareState, toolsConfig)
	expectNoDiagnostics(t, diags)
	cleared, diags := tf.apply(toolsState, bare)
	expectNoDiagnostics(t, diags)
	expectValue(t, cleared, tf.value(bareState))
	api.expectRequests(t, postCategory(`{"name":"Tools","description":null}`),
		patchCategory("c1", `{"description":"For work"}`), patchCategory("c1", `{"description":null}`))
	tf.expectSettled(bareState, bare)
}

func TestCategory_Drift(t *testing.T) {
	api := newCategoryServer(category("c1", "Tools"))
	tf := categoryType.terraform(t, api)
	description, icon := "From the console", "hammer"
	api.edit(t, "c1", func(c *client.SelfServiceCategory) { c.Description, c.Icon = &description, icon })
	changed := toolsState.with(attrs{"description": description, "icon": icon})
	expectValue(t, tf.read(toolsState), tf.value(changed))
	expectValue(t, tf.plan(changed, toolsConfig), tf.value(changed.with(toolsConfig)))
}

// A built-in section in the state would make every destroy fail.
func TestCategory_BuiltInRefused(t *testing.T) {
	tf := categoryType.terraform(t, newCategoryServer())
	_, diags := tf.importByID("all")
	expectDiagnostic(t, diags, isError, `built-in section "all"`)
	_, diags = tf.terraform.read(tf.value(attrs{"id": "recommended", "name": "Recommended", "icon": "star"}))
	expectDiagnostic(t, diags, isError, `built-in section "recommended"`)
}

func TestCategory_DeleteInUse(t *testing.T) {
	api := newCategoryServer(category("c1", "Tools"))
	api.inUse = true
	tf := categoryType.terraform(t, api)
	kept, diags := tf.destroy(toolsState)
	expectDiagnostic(t, diags, isError, "while library items use it")
	expectDiagnostic(t, diags, isError, "takes two applies")
	expectDiagnostic(t, diags, isError, "2 Library Items still reference it")
	expectValue(t, kept, tf.value(toolsState))
}

func TestCategory_Gone(t *testing.T) {
	api := newCategoryServer()
	tf := categoryType.terraform(t, api)
	expectValue(t, tf.read(toolsState), tf.value(nil))
	_, diags := tf.destroy(toolsState)
	expectNoDiagnostics(t, diags)
	_, diags = tf.apply(toolsState, attrs{"name": "Work"})
	expectDiagnostic(t, diags, isError, "not found")
}

// Terraform must not lose a category that Iru may have created.
func TestCategory_CreatedWithoutID(t *testing.T) {
	tf := categoryType.terraform(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"name":"Tools"}}`))
	}))
	state, diags := tf.apply(nil, toolsConfig)
	expectDiagnostic(t, diags, isError, "the category may exist")
	expectValue(t, state, tf.value(nil))
}

func TestCategory_Validation(t *testing.T) {
	tf := categoryType.terraform(t, newCategoryServer())
	for name, tc := range map[string]struct {
		config attrs
		want   string // "" accepts
	}{
		"longest name":      {attrs{"name": strings.Repeat("é", 255)}, ""},
		"unknown":           {attrs{"name": unknown, "description": unknown}, ""},
		"no name":           {attrs{"description": "For work"}, "name"},
		"empty name":        {attrs{"name": ""}, "between 1 and 255"},
		"long name":         {attrs{"name": strings.Repeat("é", 256)}, "between 1 and 255"},
		"empty description": {attrs{"name": "Tools", "description": ""}, "at least 1"},
	} {
		t.Run(name, func(t *testing.T) {
			diags := tf.validate(tc.config)
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isError, tc.want)
		})
	}
}

func TestCategory_List(t *testing.T) {
	api := newCategoryServer(category("c9", "Work"), category("c1", "Tools"))
	names, diags := query(t, string(categoryType), "name", api, 100)
	expectNoDiagnostics(t, diags)
	if want := []string{"Work", "Tools"}; !slices.Equal(names, want) {
		t.Errorf("listed %q, want %q", names, want)
	}
	api.expectRequests(t, itemRequest{"GET", categoriesPath, ""})

	tools, builtIn := "Tools", "All"
	c := newLocalClient(t, api)
	results := runListWith(t, c, NewSelfServiceCategoryListResource, &tools)
	if len(results) != 1 {
		t.Fatalf("name filter: got %d results, want 1", len(results))
	}
	var got selfServiceCategoryResourceModel
	results[0].Resource.Get(t.Context(), &got)
	want := selfServiceCategoryResourceModel{ID: types.StringValue("c1"), Name: types.StringValue("Tools"),
		Description: types.StringNull(), Icon: types.StringValue("app")}
	if got != want {
		t.Errorf("listed %+v, want %+v", got, want)
	}
	if results := runListWith(t, c, NewSelfServiceCategoryListResource, &builtIn); len(results) != 0 {
		t.Errorf("listed %d built-in sections", len(results))
	}
}
