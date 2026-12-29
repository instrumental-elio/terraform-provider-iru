package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// listItems serves a page of items, and records what was listed in query.
func listItems(t *testing.T, items string, query *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*query = r.URL.Path + "?type=" + r.URL.Query().Get("type")
		_, _ = w.Write([]byte(`{"data":[` + items + `]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCustomScriptsDataSource(t *testing.T) {
	items := scriptJSON(smallConfiguration, ``) + `,` +
		scriptJSON(`{"execution_frequency":null,"audit_script":"a"}`, `,"id":"i2","name":"Old","is_active":false`) + `,` +
		scriptJSON(`null`, `,"id":"i3","name":"Opaque"`)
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
			state, ok := readDataSource(t, NewCustomScriptsDataSource(), listItems(t, items, &query), filters)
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

// Such a detail may quote a part of the script or profile.
func TestDataSources_HideBodyDetails(t *testing.T) {
	for field, d := range map[string]datasource.DataSource{
		"audit_script": NewCustomScriptsDataSource(), "mobileconfig": NewCustomProfilesDataSource(),
	} {
		t.Run(field, func(t *testing.T) {
			srv := httptest.NewServer(refuseAll(
				`{"errors":[{"detail":"near 'rm x'","pointer":"/configuration/` + field + `"}]}`))
			t.Cleanup(srv.Close)
			got := fmt.Sprint(dataSourceResponse(t, d, srv, nil).Diagnostics)
			if !strings.Contains(got, "details hidden (/configuration/"+field+")") || strings.Contains(got, "rm x") {
				t.Errorf("diagnostics = %s", got)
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
