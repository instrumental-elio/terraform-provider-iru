package client

import (
	"context"
	"slices"
	"testing"
)

func TestSelfServiceCategories_V2(t *testing.T) {
	got, err := answers{
		`GET /api/v2/self-service/categories?limit=500`: `{"data":[{"id":"c1","slug":"all","name":"All",` +
			`"icon":"app","description":null,"position":1}]}`,
		`GET /api/v2/self-service/categories?cursor=c2&limit=500`: `{"data":[{"id":"c2","slug":null,"name":"Tools"}]}`,
	}.client(t).ListSelfServiceCategories(context.Background())
	if want := []SelfServiceCategory{{"c1", "All"}, {"c2", "Tools"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("listed %+v, %v, want %+v", got, err, want)
	}
}
