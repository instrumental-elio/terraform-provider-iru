package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// libraryItems are the items of a tenant by ID. The ID of each is its type.
var libraryItems = map[string]string{
	"auto_app":              itemJSON("auto_app", `{"mode":"a"}`, `,"id":"auto_app","name":"Editor","label":"Sales","catalog_reference":{"entry_id":"e1"}`),
	"screensaver":           itemJSON("screensaver", `{"idle":5}`, `,"id":"screensaver"`),
	"custom_app":            itemJSON("custom_app", `{}`, `,"id":"custom_app"`),
	"custom_profile":        itemJSON("custom_profile", `{}`, `,"id":"custom_profile"`),
	"custom_script":         itemJSON("custom_script", `{}`, `,"id":"custom_script"`),
	"windows_custom_script": itemJSON("windows_custom_script", `{}`, `,"id":"windows_custom_script"`),
	"opaque":                `{"id":"opaque","name":"Opaque","type":"opaque","is_active":false}`,
}

// libraryServer lists libraryItems, filtered by type as Iru does, and serves each by
// ID. It records the path of every request.
func libraryServer(t *testing.T, requests *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.URL.Path)
		if id, one := strings.CutPrefix(r.URL.Path, "/api/v2/library-items/"); one {
			_, _ = w.Write([]byte(`{"data":` + libraryItems[id] + `}`))
			return
		}
		var listed []string
		for itemType, item := range libraryItems {
			if want := r.URL.Query().Get("type"); want == "" || want == itemType {
				listed = append(listed, item)
			}
		}
		slices.Sort(listed)
		_, _ = w.Write([]byte(`{"data":[` + strings.Join(listed, ",") + `]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLibraryItemList(t *testing.T) {
	catalogItem := attrs{
		"id": "auto_app", "type": "auto_app", "is_active": true, "install_on_device_families": []string{"mac"},
		"catalog_entry_id": "e1", "label": "Sales", "configuration": `{"mode":"a"}`,
	}
	namedItem := screensaverState.with(attrs{"id": "screensaver"})
	for filter, want := range map[string]map[string]attrs{
		"":                      {"Editor (Sales)": catalogItem, "Lock": namedItem},
		"screensaver":           {"Lock": namedItem},
		"custom_script":         {},
		"windows_custom_script": {},
		"opaque":                {},
	} {
		t.Run("type "+filter, func(t *testing.T) {
			var requests []string
			c := client.New(libraryServer(t, &requests).URL, "test-token", "test")
			results := runListWith(t, c, NewLibraryItemListResource, &filter)
			if len(results) != len(want) {
				t.Fatalf("got %d results, want %d", len(results), len(want))
			}
			wantRequests := []string{"GET /api/v2/library-items"}
			for _, result := range results {
				item, ok := want[result.DisplayName]
				if !ok {
					t.Fatalf("unexpected result %q", result.DisplayName)
				}
				expectValue(t, result.Resource.Raw, item.value())
				var id types.String
				result.Identity.GetAttribute(context.Background(), path.Root("id"), &id)
				if id.ValueString() != item["id"] {
					t.Errorf("identity = %s, want %s", id, item["id"])
				}
				wantRequests = append(wantRequests, "GET /api/v2/library-items/"+id.ValueString())
			}
			if !slices.Equal(requests, wantRequests) {
				t.Errorf("requests = %q, want %q", requests, wantRequests)
			}
		})
	}
}
