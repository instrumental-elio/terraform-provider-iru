package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestLibraryItemsDataSource(t *testing.T) {
	for name, tc := range map[string]struct {
		filters map[string]any
		want    []string // type, name, is_active and manageable of each result
	}{
		"all": {nil, []string{
			"auto_app Editor true true", "custom_app Lock true true", "custom_profile Lock true true",
			"custom_script Lock true true", "opaque Opaque false false", "screensaver Lock true true",
			"windows_custom_script Lock true true",
		}},
		"type":             {map[string]any{"type": "opaque"}, []string{"opaque Opaque false false"}},
		"name":             {map[string]any{"name": "Editor"}, []string{"auto_app Editor true true"}},
		"type and name":    {map[string]any{"type": "screensaver", "name": "Lock"}, []string{"screensaver Lock true true"}},
		"only part of one": {map[string]any{"name": "Edit"}, []string{}},
		"no match of both": {map[string]any{"type": "screensaver", "name": "Editor"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			var requests []string
			state, ok := readDataSource(t, NewLibraryItemsDataSource(), libraryServer(t, &requests), tc.filters)
			if !ok {
				t.Fatal("read failed")
			}
			var got libraryItemsModel
			if diags := state.Get(context.Background(), &got); diags.HasError() {
				t.Fatal(diags)
			}
			items := []string{}
			for _, item := range got.Results {
				if item.ID != item.Type { // as in libraryItems
					t.Errorf("id = %s, want %s", item.ID, item.Type)
				}
				items = append(items, fmt.Sprintf("%s %s %t %t", item.Type.ValueString(), item.Name.ValueString(),
					item.IsActive.ValueBool(), item.Manageable.ValueBool()))
			}
			slices.Sort(items)
			if got.Results == nil || !slices.Equal(items, tc.want) {
				t.Errorf("results = %q, want %q", items, tc.want)
			}
			if !slices.Equal(requests, []string{"GET /api/v2/library-items"}) {
				t.Errorf("requests = %q, want only the listing", requests)
			}
		})
	}
}

func TestLibraryItemsDataSource_Error(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	if _, ok := readDataSource(t, NewLibraryItemsDataSource(), srv, nil); ok {
		t.Error("the read succeeded; want an error")
	}
}
