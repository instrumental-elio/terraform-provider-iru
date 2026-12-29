package client

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func respond(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}
}

func TestGetV2_UnwrapsData(t *testing.T) {
	c := newTestClient(t, respond(`{"data":{"id":"a","name":"n"}}`))
	tag, err := getV2[Tag](context.Background(), c, "/api/v2/x/a")
	if err != nil {
		t.Fatalf("getV2: %v", err)
	}
	if tag.ID != "a" || tag.Name != "n" {
		t.Errorf("decoded = %+v", tag)
	}
}

func TestGetV2_MissingDataIsAnError(t *testing.T) {
	c := newTestClient(t, respond(`{}`))
	if tag, err := getV2[Tag](context.Background(), c, "/api/v2/x/a"); err == nil {
		t.Fatalf("want an error, got %+v", tag)
	}
}

func TestPatchOnceV2_SendsBodyAndUnwrapsData(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPatch || !strings.Contains(string(body), `"name":"new"`) {
			t.Errorf("request = %s %s", r.Method, body)
		}
		_, _ = w.Write([]byte(`{"data":{"id":"a","name":"new"}}`))
	}))
	tag, err := patchOnceV2[Tag](context.Background(), c, "/api/v2/x/a", Tag{Name: "new"})
	if err != nil {
		t.Fatalf("patchOnceV2: %v", err)
	}
	if tag.ID != "a" || tag.Name != "new" {
		t.Errorf("decoded = %+v", tag)
	}
}

func TestListV2_FollowsCursorOnSameHost(t *testing.T) {
	var calls int32
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("filter") != "f" || q.Get("limit") != "500" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Header().Set("Link", `<https://other.example/api/v2/x?cursor=abc%3D&limit=500>; rel="next"`)
			_, _ = w.Write([]byte(`{"data":[{"id":"a"},{"id":"b"}]}`))
			return
		}
		if got := q.Get("cursor"); got != "abc=" {
			t.Errorf("cursor = %q, want abc=", got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"c"}]}`))
	}))
	query := url.Values{"filter": {"f"}}
	tags, err := listV2[Tag](context.Background(), c, "/api/v2/x", query)
	if err != nil {
		t.Fatalf("listV2: %v", err)
	}
	if len(tags) != 3 || calls != 2 {
		t.Errorf("items = %d, calls = %d, want 3 and 2", len(tags), calls)
	}
	if query.Encode() != "filter=f" {
		t.Errorf("caller query was changed: %q", query.Encode())
	}
}

func TestListV2_BadResponsesAreErrors(t *testing.T) {
	cases := map[string]struct{ link, body string }{
		"repeated cursor":     {`</api/v2/x?cursor=same>; rel="next"`, `{"data":[]}`},
		"next without cursor": {`</api/v2/x?limit=500>; rel="next"`, `{"data":[]}`},
		"unparsable next URL": {`<%zz>; rel="next"`, `{"data":[]}`},
		"missing data":        {"", `{}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var calls int32
			c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if atomic.AddInt32(&calls, 1) > 5 {
					w.WriteHeader(http.StatusBadRequest) // stops a looping client
					return
				}
				w.Header().Set("Link", tc.link)
				_, _ = w.Write([]byte(tc.body))
			}))
			_, err := listV2[Tag](context.Background(), c, "/api/v2/x", nil)
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			if calls > 2 {
				t.Errorf("calls = %d, want at most 2", calls)
			}
		})
	}
}

func TestNextCursor_LinkForms(t *testing.T) {
	const next = `</x?cursor=n>; `
	cases := []struct{ link, want string }{
		{next + `rel="next"`, "n"},
		{next + `rel=next`, "n"},
		{next + `rel="next last"`, "n"},
		{next + `rel="last next"`, "n"},
		{next + `REL="Next"`, "n"},
		{next + `title="t"; rel = next`, "n"},
		{`</x?cursor=p>; rel="prev", ` + next + `rel="next"`, "n"},
		{`</x?cursor=p>; rel=prev, ` + next + `rel=next, </x?cursor=l>; rel=last`, "n"},
		{`</x?cursor=p>; rel="prev"`, ""},
		{`</x?cursor=p>; rel="nextish"`, ""},
		{`</x?cursor=p>; title="next"; rel=prev`, ""},
	}
	for _, tc := range cases {
		got, err := nextCursor(http.Header{"Link": {tc.link}})
		if err != nil || got != tc.want {
			t.Errorf("%s: cursor = %q, %v, want %q", tc.link, got, err, tc.want)
		}
	}
}

// Any other success could mean that the API ignored dry_run and saved the change.
func TestDryRunV2_RequiresNoContent(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusAccepted} {
		c := newTestClient(t, answer(status))
		err := c.dryRunV2(context.Background(), http.MethodPatch, "/api/v2/x/a", Tag{})
		if err == nil || !strings.Contains(err.Error(), "may have saved") {
			t.Errorf("%d: error = %v", status, err)
		}
	}
}

func TestDryRunV2_SendsFlag(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Query().Get("dry_run") != "true" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err := c.dryRunV2(context.Background(), http.MethodPatch, "/api/v2/x/a", Tag{Name: "n"}); err != nil {
		t.Fatalf("dryRunV2: %v", err)
	}
}

func TestNotFoundError_ShowsDetail(t *testing.T) {
	cases := map[string]string{
		`{"errors":[{"detail":"No such item.","pointer":"/a"}]}`: "iru API error: not found: No such item. (/a)",
		`<html>`: "iru API error: not found",
		``:       "iru API error: not found",
	}
	for body, want := range cases {
		if got := (&NotFoundError{Body: body}).Error(); got != want {
			t.Errorf("%q: Error() = %q, want %q", body, got, want)
		}
	}
}

func TestAPIError_FormatsProblem(t *testing.T) {
	const prefix = "iru API error: status=422"
	cases := map[string]struct{ body, want string }{
		"detail and pointer": {
			`{"errors":[{"title":"Invalid field","detail":"Bad value.","pointer":"/name"}]}`,
			": Bad value. (/name)",
		},
		"several entries, title fallback": {
			`{"errors":[{"detail":"One.","pointer":"/a"},{"title":"Two"}]}`,
			": One. (/a); Two",
		},
		"other JSON":    {`{"detail":"nope"}`, ` body={"detail":"nope"}`},
		"empty entries": {`{"errors":[{}]}`, ` body={"errors":[{}]}`},
		"not JSON":      {`<html>`, " body=<html>"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := &APIError{StatusCode: http.StatusUnprocessableEntity, Body: tc.body}
			if got := err.Error(); got != prefix+tc.want {
				t.Errorf("Error() = %q, want %q", got, prefix+tc.want)
			}
		})
	}
}
