package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
)

const (
	categoriesPath = "/api/v2/self-service/categories"
	// categoryInUse is the start of the answer of Iru, which goes on with the items.
	categoryInUse = `{"errors":[{"title":"Resource in use","status":409,` +
		`"detail":"Cannot delete this category because 2 Library Items still reference it."}]}`
)

// categoryServer is an API with Self Service categories, in display order. A category
// that it creates gets the ID c1, c2 and so on.
type categoryServer struct {
	requestLog
	categories []client.SelfServiceCategory
	created    int
	inUse      bool // refuses deletions
}

// newCategoryServer returns an API with the built-in sections, whose IDs are recommended
// and all, followed by custom.
func newCategoryServer(custom ...client.SelfServiceCategory) *categoryServer {
	recommended, all := "recommended", "all"
	return &categoryServer{categories: append([]client.SelfServiceCategory{
		{ID: recommended, Slug: &recommended, Name: "Recommended", Icon: "star"},
		{ID: all, Slug: &all, Name: "All", Icon: "square.grid.2x2"},
	}, custom...)}
}

// category returns a custom category without a description.
func category(id, name string) client.SelfServiceCategory {
	return client.SelfServiceCategory{ID: id, Name: name, Icon: "app"}
}

func (s *categoryServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	body := s.record(r)
	if r.URL.Path == categoriesPath {
		s.serveAll(w, r, body)
		return
	}
	// Iru finds a category by its ID in any spelling.
	id := strings.TrimPrefix(r.URL.Path, categoriesPath+"/")
	i := slices.IndexFunc(s.categories, func(c client.SelfServiceCategory) bool { return strings.EqualFold(c.ID, id) })
	if i < 0 {
		http.NotFound(w, r)
		return
	}
	s.serveOne(w, r, i, body)
}

func (s *categoryServer) serveAll(w http.ResponseWriter, r *http.Request, body []byte) {
	if r.Method != http.MethodPost {
		all := make([]client.SelfServiceCategory, len(s.categories))
		for i := range all {
			all[i] = s.at(i)
		}
		answerData(w, all)
		return
	}
	s.created++
	s.categories = append(s.categories, category(fmt.Sprintf("c%d", s.created), ""))
	s.change(len(s.categories)-1, body)
	answerData(w, s.at(len(s.categories)-1))
}

func (s *categoryServer) serveOne(w http.ResponseWriter, r *http.Request, i int, body []byte) {
	switch {
	case r.Method == http.MethodDelete && s.inUse:
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(categoryInUse))
		return
	case r.Method == http.MethodDelete:
		s.categories = slices.Delete(s.categories, i, i+1)
		w.WriteHeader(http.StatusNoContent)
		return
	case r.Method == http.MethodPatch:
		s.change(i, body)
	}
	answerData(w, s.at(i))
}

// at returns the category at i with its position.
func (s *categoryServer) at(i int) client.SelfServiceCategory {
	out := s.categories[i]
	out.Position = int64(i)
	return out
}

// change sets the fields that body has. A null clears one.
func (s *categoryServer) change(i int, body []byte) { _ = json.Unmarshal(body, &s.categories[i]) }

func answerData(w http.ResponseWriter, data any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func getCategory(id string) itemRequest { return itemRequest{"GET", categoriesPath + "/" + id, ""} }
func postCategory(body string) itemRequest {
	return itemRequest{"POST", categoriesPath, body}
}
func patchCategory(id, body string) itemRequest {
	return itemRequest{"PATCH", categoriesPath + "/" + id, body}
}
func deleteCategory(id string) itemRequest {
	return itemRequest{"DELETE", categoriesPath + "/" + id, ""}
}

// edit changes the category with this ID, as an administrator does in the console.
func (s *categoryServer) edit(t *testing.T, id string, change func(*client.SelfServiceCategory)) {
	t.Helper()
	s.Lock()
	defer s.Unlock()
	for i := range s.categories {
		if s.categories[i].ID == id {
			change(&s.categories[i])
			return
		}
	}
	t.Fatalf("no category %s", id)
}
