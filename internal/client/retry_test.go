package client

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

// callsUntilDone sends one request to a server that always runs handler and
// returns how many times the server was called.
func callsUntilDone(t *testing.T, method string, handler http.HandlerFunc) (int32, error) {
	t.Helper()
	orig := baseRetryDelay
	baseRetryDelay = time.Millisecond
	t.Cleanup(func() { baseRetryDelay = orig })

	var calls int32
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		handler(w, r)
	}))
	var out Tag
	err := c.DoJSON(context.Background(), method, "/x", nil, &out)
	return atomic.LoadInt32(&calls), err
}

func dropConnection(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

func truncateBody(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Length", "100")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{`))
	w.(http.Flusher).Flush()
	panic(http.ErrAbortHandler)
}

func answer(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
}

// A POST may have been committed before the failure, so replaying it can create a
// duplicate object. Only a 429, which is refused before processing, is safe to replay.
func TestRetryPolicy(t *testing.T) {
	const all = maxRetries + 1
	cases := []struct {
		name    string
		method  string
		handler http.HandlerFunc
		want    int32
	}{
		{"POST 502", http.MethodPost, answer(http.StatusBadGateway), 1},
		{"POST dropped connection", http.MethodPost, dropConnection, 1},
		{"POST truncated response", http.MethodPost, truncateBody, 1},
		{"POST 429", http.MethodPost, answer(http.StatusTooManyRequests), all},
		{"PATCH 502", http.MethodPatch, answer(http.StatusBadGateway), all},
		{"GET truncated response", http.MethodGet, truncateBody, all},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, err := callsUntilDone(t, tc.method, tc.handler)
			if err == nil {
				t.Error("want an error, got nil")
			}
			if calls != tc.want {
				t.Errorf("calls = %d, want %d", calls, tc.want)
			}
		})
	}
}

func TestPOST5xxKeepsAPIError(t *testing.T) {
	_, err := callsUntilDone(t, http.MethodPost, answer(http.StatusBadGateway))
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadGateway {
		t.Errorf("err = %v, want a 502 APIError", err)
	}
}

func TestNoResponseIsATransportError(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{"dropped": dropConnection, "truncated": truncateBody} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			_, err := callsUntilDone(t, method, handler)
			var transport *TransportError
			if !errors.As(err, &transport) {
				t.Errorf("%s %s: err = %v, want a TransportError", method, name, err)
			}
		}
	}
}

// A replayed map write could overwrite a change made in between.
func TestUpdateBlueprintMap_SentOnce(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"429":       answer(http.StatusTooManyRequests),
		"502":       answer(http.StatusBadGateway),
		"dropped":   dropConnection,
		"truncated": truncateBody,
	}
	orig := baseRetryDelay
	baseRetryDelay = time.Millisecond
	t.Cleanup(func() { baseRetryDelay = orig })
	for name, handler := range cases {
		var calls int32
		c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&calls, 1)
			handler(w, r)
		}))
		_, err := c.UpdateBlueprintMap(context.Background(), "b1", AssignmentMap{})
		if err == nil || atomic.LoadInt32(&calls) != 1 {
			t.Errorf("%s: %d calls, error %v; want one call and an error", name, calls, err)
		}
	}
}
