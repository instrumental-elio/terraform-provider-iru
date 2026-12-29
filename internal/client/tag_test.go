package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// answers is an API that gives a body for each "METHOD /path?query body" it knows. A
// listing always has a second page, at the cursor c2.
type answers map[string]string

func (a answers) client(t *testing.T) *Client {
	t.Helper()
	return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ := io.ReadAll(r.Body)
		body, known := a[strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(sent))]
		if !known {
			http.NotFound(w, r)
			return
		}
		if query := r.URL.Query(); query.Has("limit") && !query.Has("cursor") {
			w.Header().Set("Link", `<https://other.example`+r.URL.Path+`?cursor=c2>; rel="next"`)
		}
		_, _ = w.Write([]byte(body))
	}))
}

func TestTags_V2(t *testing.T) {
	ctx := context.Background()
	c := answers{
		`POST /api/v2/tags {"name":"Eng"}`:      `{"data":{"id":"t1","name":"Eng","created_at":"2026-01-01T00:00:00Z"}}`,
		`GET /api/v2/tags/t1`:                   `{"data":{"id":"t1","name":"Eng","rule_usage_count":0}}`,
		`PATCH /api/v2/tags/t1 {"name":"Labs"}`: `{"data":{"id":"t1","name":"Labs"}}`,
		`DELETE /api/v2/tags/t1`:                ``,
	}.client(t)

	eng := Tag{ID: "t1", Name: "Eng"}
	if got, err := c.CreateTag(ctx, Tag{Name: "Eng"}); err != nil || *got != eng {
		t.Errorf("created %+v, %v", got, err)
	}
	if got, err := c.GetTag(ctx, "t1"); err != nil || *got != eng {
		t.Errorf("read %+v, %v", got, err)
	}
	if got, err := c.UpdateTag(ctx, "t1", Tag{Name: "Labs"}); err != nil || *got != (Tag{ID: "t1", Name: "Labs"}) {
		t.Errorf("renamed %+v, %v", got, err)
	}
	if err := c.DeleteTag(ctx, "t1"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if got, err := c.GetTag(ctx, "gone"); !IsNotFound(err) {
		t.Errorf("a missing tag gave %+v, %v", got, err)
	}
}

func TestTags_V2ListsEveryPage(t *testing.T) {
	got, err := answers{
		`GET /api/v2/tags?limit=500`:           `{"data":[{"id":"t1","name":"Eng"}]}`,
		`GET /api/v2/tags?cursor=c2&limit=500`: `{"data":[{"id":"t2","name":"Labs"}]}`,
	}.client(t).ListTags(context.Background())
	if want := []Tag{{"t1", "Eng"}, {"t2", "Labs"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("listed %+v, %v, want %+v", got, err, want)
	}
}

// State must never hold a tag without an ID.
func TestTags_V2CreatedWithoutID(t *testing.T) {
	c := answers{`POST /api/v2/tags {"name":"Eng"}`: `{"data":{"name":"Eng"}}`}.client(t)
	if got, err := c.CreateTag(context.Background(), Tag{Name: "Eng"}); !errors.Is(err, errNoID) {
		t.Errorf("created %+v, %v, want %v", got, err, errNoID)
	}
}
