package client

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	adeIntegrationJSON = `{"id":"a1","device_assignment":{"mode":"blueprint","blueprint_id":"b1"},` +
		`"support_email":"it@example.com","support_phone":null,` +
		`"apple":{"server_name":"Example MDM","server_uuid":null},` +
		`"server_token":{"expires_at":"2027-01-01T00:00:00Z","generated_by":"admin@example.com"},` +
		`"sync":{"status":"active"},"device_counts":{"mac":1}}`
	fakeToken = "RkFLRS1UT0tFTg=="
)

func exampleIntegration() ADEIntegration {
	return ADEIntegration{
		ID:               "a1",
		DeviceAssignment: DeviceAssignment{Mode: "blueprint", BlueprintID: pointerTo("b1")},
		SupportEmail:     pointerTo("it@example.com"),
		Apple:            ADEAppleServer{ServerName: pointerTo("Example MDM")},
		ServerToken:      ADEServerToken{ExpiresAt: "2027-01-01T00:00:00Z"},
	}
}

func TestADEIntegration_V2(t *testing.T) {
	ctx := context.Background()
	const one = `{"data":` + adeIntegrationJSON + `}`
	c := answers{
		`POST /api/v2/ade-integrations {"device_assignment":{"mode":"blueprint","blueprint_id":"b1"},` +
			`"support_email":"it@example.com","support_phone":"1","server_token":"` + fakeToken + `"}`: one,
		`GET /api/v2/ade-integrations/a1`: one,
		`PATCH /api/v2/ade-integrations/a1 {"device_assignment":{"mode":"blueprint_routing"}}`: one,
		`PATCH /api/v2/ade-integrations/a1 {"support_phone":"1"}`:                              one,
		`POST /api/v2/ade-integrations/a1/renew {"server_token":"` + fakeToken + `"}`:          one,
	}.client(t)
	assignment := exampleIntegration().DeviceAssignment
	for operation, call := range map[string]func() (*ADEIntegration, error){
		"create": func() (*ADEIntegration, error) {
			return c.CreateADEIntegration(ctx, fakeToken, ADEIntegrationInput{
				DeviceAssignment: &assignment, SupportEmail: pointerTo("it@example.com"), SupportPhone: pointerTo("1"),
			})
		},
		"read": func() (*ADEIntegration, error) { return c.GetADEIntegration(ctx, "a1") },
		"move": func() (*ADEIntegration, error) {
			return c.UpdateADEIntegration(ctx, "a1", ADEIntegrationInput{DeviceAssignment: &DeviceAssignment{Mode: "blueprint_routing"}})
		},
		"change the phone": func() (*ADEIntegration, error) {
			return c.UpdateADEIntegration(ctx, "a1", ADEIntegrationInput{SupportPhone: pointerTo("1")})
		},
		"renew": func() (*ADEIntegration, error) { return c.RenewADEIntegration(ctx, "a1", fakeToken) },
	} {
		if got, err := call(); err != nil || !reflect.DeepEqual(*got, exampleIntegration()) {
			t.Errorf("%s: got %+v, %v", operation, got, err)
		}
	}
}

func TestADEIntegration_V2ListAndDelete(t *testing.T) {
	ctx := context.Background()
	c := answers{
		`GET /api/v2/ade-integrations?limit=500`:           `{"data":[` + adeIntegrationJSON + `]}`,
		`GET /api/v2/ade-integrations?cursor=c2&limit=500`: `{"data":[{"id":"a2"}]}`,
		`DELETE /api/v2/ade-integrations/a1`:               ``,
	}.client(t)
	got, err := c.ListADEIntegrations(ctx)
	if want := []ADEIntegration{exampleIntegration(), {ID: "a2"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("listed %+v, %v, want %+v", got, err, want)
	}
	if err := c.DeleteADEIntegration(ctx, "a1"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if err := c.DeleteADEIntegration(ctx, "gone"); !IsNotFound(err) {
		t.Errorf("deleting a missing integration gave %v", err)
	}
}

// State must never hold an integration without an ID.
func TestADEIntegration_V2CreatedWithoutID(t *testing.T) {
	for answer, want := range map[string]error{`{"data":{}}`: errNoID, `{}`: errNoData, `<html>`: errDecode} {
		_, err := newTestClient(t, respond(answer)).CreateADEIntegration(context.Background(), fakeToken, ADEIntegrationInput{})
		if !errors.Is(err, want) || !strings.Contains(err.Error(), "the ADE integration may exist") {
			t.Errorf("%s: error %v, want %v", answer, err, want)
		}
	}
}

// Iru may have taken the token when no usable answer comes back.
func TestRenewADEIntegration_SentOnce(t *testing.T) {
	orig := baseRetryDelay
	baseRetryDelay = time.Millisecond
	t.Cleanup(func() { baseRetryDelay = orig })
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"502":       {answer(http.StatusBadGateway), "may have already applied it"},
		"dropped":   {dropConnection, "may have already applied it"},
		"truncated": {truncateBody, "may have already applied it"},
		"not JSON":  {respond(`<html>`), "may have the new server token"},
		"no data":   {respond(`{}`), "may have the new server token"},
		"no ID":     {respond(`{"data":{}}`), "may have the new server token"},
	} {
		var calls int32
		c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&calls, 1)
			tc.handler(w, r)
		}))
		_, err := c.RenewADEIntegration(context.Background(), "a1", fakeToken)
		if err == nil || !strings.Contains(err.Error(), tc.want) || atomic.LoadInt32(&calls) != 1 {
			t.Errorf("%s: %d calls, error %v; want one call and %q", name, calls, err, tc.want)
		}
	}
}
