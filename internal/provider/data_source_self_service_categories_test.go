package provider

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The data source returns the built-in sections too, unlike the resource of a category.
func TestSelfServiceCategoriesDataSource(t *testing.T) {
	srv := httptest.NewServer(newCategoryServer(category("c1", "Tools")))
	t.Cleanup(srv.Close)
	entry := func(id, name string) selfServiceCategoryModel {
		return selfServiceCategoryModel{ID: types.StringValue(id), Name: types.StringValue(name)}
	}
	for filter, want := range map[string][]selfServiceCategoryModel{
		"":      {entry("recommended", "Recommended"), entry("all", "All"), entry("c1", "Tools")},
		"Tools": {entry("c1", "Tools")},
		"Other": {},
	} {
		config := map[string]any{}
		if filter != "" {
			config["name"] = filter
		}
		state, ok := readDataSource(t, NewSelfServiceCategoriesDataSource(), srv, config)
		if !ok {
			t.Fatal("read failed")
		}
		var got selfServiceCategoriesModel
		state.Get(t.Context(), &got)
		if !slices.Equal(got.Results, want) {
			t.Errorf("name %q: got %+v, want %+v", filter, got.Results, want)
		}
	}
}
