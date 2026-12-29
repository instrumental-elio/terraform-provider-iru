package client

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestAffectsEveryRequest(t *testing.T) {
	orig := baseRetryDelay
	baseRetryDelay = time.Millisecond
	t.Cleanup(func() { baseRetryDelay = orig })
	for name, tc := range map[string]struct {
		status int
		body   string
		want   bool
	}{
		"missing":       {http.StatusNotFound, ``, false},
		"conflict":      {http.StatusConflict, ``, false},
		"unprocessable": {http.StatusUnprocessableEntity, ``, false},
		"token":         {http.StatusUnauthorized, ``, true},
		"permission":    {http.StatusForbidden, ``, true},
		"timeout":       {http.StatusRequestTimeout, ``, true},
		"rate limit":    {http.StatusTooManyRequests, ``, true},
		"server":        {http.StatusInternalServerError, ``, true},
		"gateway":       {http.StatusBadGateway, ``, true},
		"not JSON":      {http.StatusOK, `<html>`, true},
		"no data":       {http.StatusOK, `{}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			_, err := c.GetLibraryItem(context.Background(), "li-1")
			if err == nil || AffectsEveryRequest(err) != tc.want {
				t.Errorf("AffectsEveryRequest(%v) = %t, want %t", err, !tc.want, tc.want)
			}
		})
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, err := range []error{&TransportError{errors.New("reset")}, canceled.Err(), context.DeadlineExceeded} {
		if !AffectsEveryRequest(err) {
			t.Errorf("AffectsEveryRequest(%v) = false", err)
		}
	}
	if AffectsEveryRequest(errors.New("a value of another kind")) {
		t.Error("an item that cannot be converted counts as a failure of every request")
	}
}
