package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// listScripts serves three scripts, and records what was listed in query.
func listScripts(t *testing.T, query *string) *httptest.Server {
	t.Helper()
	old := scriptJSON(`{"execution_frequency":null,"audit_script":"a"}`, `,"id":"i2","name":"Old","is_active":false`)
	opaque := scriptJSON(`null`, `,"id":"i3","name":"Opaque"`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*query = r.URL.Path + "?type=" + r.URL.Query().Get("type")
		_, _ = w.Write([]byte(`{"data":[` + scriptJSON(smallConfiguration, ``) + `,` + old + `,` + opaque + `]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCustomScriptsDataSource(t *testing.T) {
	want := map[string]attrs{
		"Lock":   {"id": "i1", "name": "Lock", "execution_frequency": "once", "is_active": true},
		"Old":    {"id": "i2", "name": "Old", "is_active": false},
		"Opaque": {"id": "i3", "name": "Opaque", "is_active": true},
	}
	for filter, names := range map[string][]string{"": {"Lock", "Old", "Opaque"}, "Old": {"Old"}, "Ol": {}} {
		t.Run("name "+filter, func(t *testing.T) {
			var query string
			filters := map[string]any{}
			if filter != "" {
				filters["name"] = filter
			}
			state, ok := readDataSource(t, NewCustomScriptsDataSource(), listScripts(t, &query), filters)
			if !ok {
				t.Fatal("read failed")
			}
			expectResults(t, state.Raw, want, names)
			if query != "/api/v2/library-items?type=custom_script" {
				t.Errorf("listed %s", query)
			}
		})
	}
}

// expectResults compares the results of a data source with those of want that are named.
func expectResults(t *testing.T, state tftypes.Value, want map[string]attrs, names []string) {
	t.Helper()
	var values map[string]tftypes.Value
	var results []tftypes.Value
	if err := state.As(&values); err != nil {
		t.Fatal(err)
	}
	if err := values["results"].As(&results); err != nil {
		t.Fatal(err)
	}
	if len(results) != len(names) {
		t.Fatalf("got %d results, want %d", len(results), len(names))
	}
	for i, name := range names {
		expectValue(t, results[i], want[name].valueOf(results[i].Type().(tftypes.Object)))
	}
}
