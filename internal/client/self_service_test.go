package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const toolsJSON = `{"id":"c2","slug":null,"name":"Tools","icon":"app","description":"For work","position":2}`

func toolsCategory() SelfServiceCategory {
	return SelfServiceCategory{ID: "c2", Name: "Tools", Icon: "app", Description: pointerTo("For work"), Position: 2}
}

func pointerTo[T any](value T) *T { return &value }

func TestSelfServiceCategories_V2(t *testing.T) {
	got, err := answers{
		`GET /api/v2/self-service/categories?limit=500`: `{"data":[{"id":"c1","slug":"all","name":"All",` +
			`"icon":"star","description":null,"position":1}]}`,
		`GET /api/v2/self-service/categories?cursor=c2&limit=500`: `{"data":[` + toolsJSON + `]}`,
	}.client(t).ListSelfServiceCategories(context.Background())
	want := []SelfServiceCategory{
		{ID: "c1", Slug: pointerTo("all"), Name: "All", Icon: "star", Position: 1}, toolsCategory(),
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("listed %+v, %v, want %+v", got, err, want)
	}
}

func TestSelfServiceCategory_V2(t *testing.T) {
	ctx := context.Background()
	c := answers{
		`POST /api/v2/self-service/categories {"name":"Tools","description":"For work"}`: `{"data":` + toolsJSON + `}`,
		`GET /api/v2/self-service/categories/c2`:                                         `{"data":` + toolsJSON + `}`,
		`PATCH /api/v2/self-service/categories/c2 {"description":null}`:                  `{"data":` + toolsJSON + `}`,
		`PATCH /api/v2/self-service/categories/c2 {"name":"Tools"}`:                      `{"data":` + toolsJSON + `}`,
	}.client(t)
	name := pointerTo("Tools")
	for operation, call := range map[string]func() (*SelfServiceCategory, error){
		"create": func() (*SelfServiceCategory, error) {
			return c.CreateSelfServiceCategory(ctx, SelfServiceCategoryInput{Name: name, Description: json.RawMessage(`"For work"`)})
		},
		"read": func() (*SelfServiceCategory, error) { return c.GetSelfServiceCategory(ctx, "c2") },
		"clear": func() (*SelfServiceCategory, error) {
			return c.UpdateSelfServiceCategory(ctx, "c2", SelfServiceCategoryInput{Description: json.RawMessage(`null`)})
		},
		"rename": func() (*SelfServiceCategory, error) {
			return c.UpdateSelfServiceCategory(ctx, "c2", SelfServiceCategoryInput{Name: name})
		},
	} {
		if got, err := call(); err != nil || !reflect.DeepEqual(*got, toolsCategory()) {
			t.Errorf("%s: got %+v, %v", operation, got, err)
		}
	}
}

func TestSelfServiceCategory_V2Delete(t *testing.T) {
	ctx := context.Background()
	c := answers{`DELETE /api/v2/self-service/categories/c2`: ``}.client(t)
	if err := c.DeleteSelfServiceCategory(ctx, "c2"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if got, err := c.GetSelfServiceCategory(ctx, "gone"); !IsNotFound(err) {
		t.Errorf("a missing category gave %+v, %v", got, err)
	}
}

// State must never hold a category without an ID.
func TestSelfServiceCategory_V2CreatedWithoutID(t *testing.T) {
	for answer, want := range map[string]error{`{"data":{"name":"Tools"}}`: errNoID, `{}`: errNoData, `<html>`: errDecode} {
		c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) }))
		got, err := c.CreateSelfServiceCategory(context.Background(), SelfServiceCategoryInput{Name: pointerTo("Tools")})
		if !errors.Is(err, want) || !strings.Contains(err.Error(), "the category may exist") {
			t.Errorf("%s: created %+v, %v, want %v", answer, got, err, want)
		}
	}
}

func TestReorderSelfServiceCategories(t *testing.T) {
	c := answers{`POST /api/v2/self-service/categories/reorder {"ids":["c1","c2"]}`: `{"data":[` + toolsJSON + `]}`}.client(t)
	if err := c.ReorderSelfServiceCategories(context.Background(), []string{"c1", "c2"}); err != nil {
		t.Error(err)
	}
}

func TestSelfServiceBranding(t *testing.T) {
	const answer = `{"data":{"text":"Acme","subtext":null,"logo_id":"u1","dark_logo_id":null}}`
	c := answers{
		`GET /api/v2/self-service/branding`:                                  answer,
		`PATCH /api/v2/self-service/branding {"text":"Acme","subtext":null}`: answer,
	}.client(t)
	got, err := c.GetSelfServiceBranding(context.Background())
	want := SelfServiceBranding{Text: pointerTo("Acme"), LogoID: pointerTo("u1")}
	if err != nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("read %+v, %v, want %+v", got, err, want)
	}
	in := SelfServiceBrandingInput{Text: json.RawMessage(`"Acme"`), Subtext: json.RawMessage(`null`)}
	if err := c.UpdateSelfServiceBranding(context.Background(), in); err != nil {
		t.Error(err)
	}
}
