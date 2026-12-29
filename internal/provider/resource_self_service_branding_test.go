package provider

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

const brandingType typedResource = "iru_self_service_branding"

const (
	brandingID   = "self_service_branding"
	brandingPath = "/api/v2/self-service/branding"
)

var brandingConfig = attrs{"text": "Acme", "subtext": "Apps for work", "logo_id": "u1", "dark_logo_id": "u2"}

func brandingState(config attrs) attrs { return config.with(attrs{"id": brandingID}) }

func getBranding() itemRequest              { return itemRequest{"GET", brandingPath, ""} }
func patchBranding(body string) itemRequest { return itemRequest{"PATCH", brandingPath, body} }

// brandingServer is an API with the Self Service branding. A null in a change clears a value.
type brandingServer struct {
	requestLog
	branding client.SelfServiceBranding
}

// newBrandingServer returns an API with the branding of brandingConfig.
func newBrandingServer() *brandingServer {
	text, subtext, logo, dark := "Acme", "Apps for work", "u1", "u2"
	return &brandingServer{branding: client.SelfServiceBranding{Text: &text, Subtext: &subtext, LogoID: &logo, DarkLogoID: &dark}}
}

func (s *brandingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	body := s.record(r)
	if r.URL.Path != brandingPath {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPatch {
		_ = json.Unmarshal(body, &s.branding)
	}
	answerData(w, s.branding)
}

func TestBranding_Import(t *testing.T) {
	unset := attrs{"text": nil, "subtext": nil, "logo_id": nil, "dark_logo_id": nil}
	for name, tc := range map[string]struct {
		api    *brandingServer
		config attrs
	}{
		"everything set": {newBrandingServer(), brandingConfig},
		"nothing set":    {&brandingServer{}, unset},
	} {
		t.Run(name, func(t *testing.T) {
			tf := brandingType.terraform(t, tc.api)
			expectNoDiagnostics(t, tf.validate(tc.config))
			imported, diags := tf.importByID(brandingID)
			expectNoDiagnostics(t, diags)
			expectValue(t, imported, tf.value(brandingState(tc.config)))
			tf.expectSettled(brandingState(tc.config), tc.config)
			tc.api.expectRequests(t, getBranding(), getBranding())
			tf.expectReadsTwice(t, tf.importState(&tfprotov6.ImportResourceStateRequest{TypeName: tf.typeName, ID: brandingID}),
				attrs{"id": brandingID})
		})
	}
}

// Iru can hold a text that is longer than it accepts now.
func TestBranding_LongTextRead(t *testing.T) {
	long := strings.Repeat("a", 31)
	tf := brandingType.terraform(t, &brandingServer{branding: client.SelfServiceBranding{Text: &long}})
	imported, diags := tf.importByID(brandingID)
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(brandingState(attrs{"text": long})))
}

func TestBranding_Update(t *testing.T) {
	for name, tc := range map[string]struct {
		changes attrs
		body    string
	}{
		"one text":       {attrs{"text": "Acme IT"}, `{"text":"Acme IT"}`},
		"texts cleared":  {attrs{"text": nil, "subtext": nil}, `{"text":null,"subtext":null}`},
		"logos cleared":  {attrs{"logo_id": nil, "dark_logo_id": nil}, `{"logo_id":null,"dark_logo_id":null}`},
		"no dark logo":   {attrs{"dark_logo_id": nil}, `{"dark_logo_id":null}`},
		"both logos new": {attrs{"logo_id": "u3", "dark_logo_id": "u4"}, `{"logo_id":"u3","dark_logo_id":"u4"}`},
	} {
		t.Run(name, func(t *testing.T) {
			api := newBrandingServer()
			tf := brandingType.terraform(t, api)
			config := brandingConfig.with(tc.changes)
			updated, diags := tf.apply(brandingState(brandingConfig), config)
			expectNoDiagnostics(t, diags)
			expectValue(t, updated, tf.value(brandingState(config)))
			api.expectRequests(t, patchBranding(tc.body))
			tf.expectSettled(brandingState(config), config)
		})
	}
}

// A new file replaces its iru_upload, whose ID is unknown until the apply.
func TestBranding_NewLogo(t *testing.T) {
	api := newBrandingServer()
	tf := brandingType.terraform(t, api)
	state, pending := brandingState(brandingConfig), brandingConfig.with(attrs{"logo_id": unknown})
	expectNoDiagnostics(t, tf.validate(pending))
	expectValue(t, tf.plan(state, pending), tf.value(brandingState(pending)))
	if tf.replaces(state, pending) {
		t.Error("a new logo replaces the branding")
	}
	uploaded := brandingConfig.with(attrs{"logo_id": "u3"})
	updated, diags := tf.apply(state, uploaded)
	expectNoDiagnostics(t, diags)
	expectValue(t, updated, tf.value(brandingState(uploaded)))
	api.expectRequests(t, patchBranding(`{"logo_id":"u3"}`))
}

func TestBranding_UpdateRefused(t *testing.T) {
	tf := brandingType.terraform(t, http.NotFoundHandler())
	kept, diags := tf.apply(brandingState(brandingConfig), attrs{"text": "Acme"})
	expectDiagnostic(t, diags, isError, "Error updating Self Service branding")
	expectValue(t, kept, tf.value(brandingState(brandingConfig)))
}

func TestBranding_Validation(t *testing.T) {
	tf := brandingType.terraform(t, newBrandingServer())
	for name, tc := range map[string]struct {
		config attrs
		want   string // "" accepts
	}{
		"nothing":                {attrs{}, ""},
		"longest":                {attrs{"text": strings.Repeat("é", 30), "subtext": strings.Repeat("é", 64)}, ""},
		"logo without dark logo": {attrs{"logo_id": "u1"}, ""},
		"unknown":                {attrs{"text": unknown, "subtext": unknown, "logo_id": unknown, "dark_logo_id": unknown}, ""},
		"unknown logo":           {attrs{"logo_id": unknown, "dark_logo_id": "u2"}, ""},
		"unknown dark logo":      {attrs{"dark_logo_id": unknown}, ""},
		"empty text":             {attrs{"text": ""}, "between 1 and 30"},
		"long text":              {attrs{"text": strings.Repeat("é", 31)}, "between 1 and 30"},
		"empty subtext":          {attrs{"subtext": ""}, "between 1 and 64"},
		"long subtext":           {attrs{"subtext": strings.Repeat("é", 65)}, "between 1 and 64"},
		"empty logo":             {attrs{"logo_id": ""}, "at least 1"},
		"empty dark logo":        {attrs{"logo_id": "u1", "dark_logo_id": ""}, "at least 1"},
		"dark logo without logo": {attrs{"dark_logo_id": "u2"}, "needs logo_id"},
	} {
		t.Run(name, func(t *testing.T) {
			diags := tf.validate(tc.config)
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isError, tc.want)
		})
	}
}

func TestBranding_CreateRefused(t *testing.T) {
	api := newBrandingServer()
	tf := brandingType.terraform(t, api)
	state, diags := tf.apply(nil, attrs{"text": "Acme"})
	expectDiagnostic(t, diags, isError, "terraform import iru_self_service_branding.<name> "+brandingID)
	expectValue(t, state, tf.value(nil))
	api.expectRequests(t)
}

func TestBranding_Destroy(t *testing.T) {
	api := newBrandingServer()
	tf := brandingType.terraform(t, api)
	state, diags := tf.destroy(brandingState(brandingConfig))
	expectDiagnostic(t, diags, isWarning, "unchanged in Iru")
	expectValue(t, state, tf.value(nil))
	api.expectRequests(t)
}

func TestBranding_List(t *testing.T) {
	results := runListWith(t, newLocalClient(t, newBrandingServer()), NewSelfServiceBrandingListResource, nil)
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	tf := brandingType.terraform(t, newBrandingServer())
	expectValue(t, results[0].Resource.Raw, tf.value(brandingState(brandingConfig)))
}
