package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const libraryItemJSON = `{"data":{"id":"li-1","name":"n","type":"auto_app","is_active":true,` +
	`"install_on_device_families":["mac"],"catalog_reference":{"entry_id":"e-1"},"label":"l",` +
	`"icon_id":null,"configuration":{"v":26.10},"self_service":null}}`

// recordRequest answers with libraryItemJSON and records each request.
func recordRequest(method, path, body *string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sent, _ := io.ReadAll(r.Body)
		*method, *path, *body = r.Method, r.URL.EscapedPath(), string(sent)
		_, _ = w.Write([]byte(libraryItemJSON))
	}
}

func TestLibraryItemRequests(t *testing.T) {
	var method, path, body string
	c := newTestClient(t, recordRequest(&method, &path, &body))
	ctx, name, active := context.Background(), "n", false

	_, err := c.CreateLibraryItem(ctx, LibraryItemInput{Type: "auto_app", Name: &name, IsActive: &active,
		InstallOnDeviceFamilies: []string{"mac"}, CatalogReference: &CatalogReference{EntryID: "e-1"},
		Label: &name, IconID: json.RawMessage(`null`), Configuration: json.RawMessage(`{"v":26.10}`),
		SelfService: json.RawMessage(`null`), Liftoff: json.RawMessage(`{}`)})
	wantBody := `{"type":"auto_app","name":"n","is_active":false,"install_on_device_families":["mac"],` +
		`"catalog_reference":{"entry_id":"e-1"},"label":"n","icon_id":null,"configuration":{"v":26.10},` +
		`"self_service":null,"liftoff":{}}`
	if err != nil || method != http.MethodPost || path != "/api/v2/library-items" || body != wantBody {
		t.Errorf("create: %v, %s %s %s", err, method, path, body)
	}

	_, err = c.UpdateLibraryItem(ctx, "a/b?c", LibraryItemInput{Type: "auto_app",
		InstallOnDeviceFamilies: []string{}})
	wantBody = `{"type":"auto_app","install_on_device_families":[]}`
	if err != nil || method != http.MethodPatch || path != "/api/v2/library-items/a%2Fb%3Fc" || body != wantBody {
		t.Errorf("update: %v, %s %s %s", err, method, path, body)
	}
}

func TestGetLibraryItem(t *testing.T) {
	var method, path, body string
	c := newTestClient(t, recordRequest(&method, &path, &body))
	item, err := c.GetLibraryItem(context.Background(), "li-1")
	if err != nil || method != http.MethodGet || path != "/api/v2/library-items/li-1" {
		t.Fatalf("get: %v, %s %s", err, method, path)
	}
	if item.ID != "li-1" || item.Name != "n" || item.Type != "auto_app" || !item.IsActive ||
		!slices.Equal(item.InstallOnDeviceFamilies, []string{"mac"}) || item.CatalogReference.EntryID != "e-1" ||
		*item.Label != "l" || item.IconID != nil || string(item.Configuration) != `{"v":26.10}` ||
		string(item.SelfService) != "null" || item.Liftoff != nil || !item.Manageable() {
		t.Errorf("decoded = %+v", item)
	}
}

func TestCreateLibraryItem_NotReplayed(t *testing.T) {
	var calls int32
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	if _, err := c.CreateLibraryItem(context.Background(), LibraryItemInput{Type: "firewall"}); err == nil {
		t.Fatal("want an error")
	}
	if calls != 1 {
		t.Errorf("POSTs = %d, want 1", calls)
	}
}

func TestCreateLibraryItem_UnusableResponse(t *testing.T) {
	for _, body := range []string{``, `{}`, `{"data":null}`, `{"data":{"name":"n"}}`, `<html>`, `{"data":{"id":"li-1"`, `{"data":[]}`} {
		var calls int32
		c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			atomic.AddInt32(&calls, 1)
			_, _ = w.Write([]byte(body))
		}))
		item, err := c.CreateLibraryItem(context.Background(), LibraryItemInput{Type: "firewall"})
		if item != nil || err == nil || !strings.Contains(err.Error(), "check Iru before applying again") {
			t.Errorf("%q: item = %v, error = %v", body, item, err)
		}
		if calls != 1 {
			t.Errorf("%q: POSTs = %d, want 1", body, calls)
		}
	}
}

func TestDeleteLibraryItem(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/api/v2/library-items/li-1" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err := c.DeleteLibraryItem(context.Background(), "li-1"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if err := c.DeleteLibraryItem(context.Background(), "gone"); !IsNotFound(err) {
		t.Errorf("delete of a missing item = %v, want not found", err)
	}
}

func TestListLibraryItems(t *testing.T) {
	for itemType, wantType := range map[string][]string{"": nil, "firewall": {"firewall"}} {
		c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if r.URL.Path != "/api/v2/library-items" || q.Get("fields") != "configuration" ||
				!slices.Equal(q["type"], wantType) {
				t.Errorf("request = %s", r.URL)
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"a","configuration":{}},{"id":"b"},{"id":"c","configuration":null}]}`))
		}))
		items, err := c.ListLibraryItems(context.Background(), itemType)
		if err != nil || len(items) != 3 {
			t.Fatalf("list: %d items, %v", len(items), err)
		}
		if !items[0].Manageable() || items[1].Manageable() || items[2].Manageable() {
			t.Errorf("manageable = %v %v %v, want true false false",
				items[0].Manageable(), items[1].Manageable(), items[2].Manageable())
		}
	}
}
