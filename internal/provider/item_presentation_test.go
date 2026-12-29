package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fullSelfService has every field, and fullSelfServiceJSON is the same in the API.
var fullSelfService = attrs{
	"category_id": "g1", "is_recommended": true, "display_name": "Setup", "short_description": "Short",
	"long_description": attrs{"text": "Long", "require_read": true}, "icon_id": "c2",
	"action_button_label": "Run", "information_link": attrs{"label": "Help", "url": "https://example.com"},
}

const fullSelfServiceJSON = `{"category_id":"g1","is_recommended":true,"display_name":"Setup",` +
	`"short_description":"Short","long_description":{"text":"Long","require_read":true},"icon_id":"c2",` +
	`"action_button_label":"Run","information_link":{"label":"Help","url":"https://example.com"}}`

// presentation is one of the two pairs of conversions.
type presentation struct {
	objectType attr.Type
	toAPI      func(context.Context, types.Object) (json.RawMessage, diag.Diagnostics)
	fromAPI    func(context.Context, json.RawMessage) (types.Object, diag.Diagnostics)
}

// expectRoundTrip converts want from raw and back to sent. A nil want is no object.
func (p presentation) expectRoundTrip(t *testing.T, raw string, want attrs, sent string) {
	t.Helper()
	ctx := context.Background()
	object, diags := p.fromAPI(ctx, json.RawMessage(raw))
	if diags.HasError() {
		t.Fatal(diags)
	}
	got, err := object.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	terraformType := p.objectType.TerraformType(ctx).(tftypes.Object)
	wanted := tftypes.NewValue(terraformType, nil)
	if want != nil {
		wanted = want.valueOf(terraformType)
	}
	expectValue(t, got, wanted)
	back, diags := p.toAPI(ctx, object)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if canonicalBody(string(back)) != canonicalBody(sent) {
		t.Errorf("sent %s, want %s", back, sent)
	}
}

func TestSelfService_RoundTrip(t *testing.T) {
	p := presentation{selfServiceAttribute().GetType(), selfServiceToAPI, selfServiceFromAPI}
	const required = `{"category_id":"g1","is_recommended":false,"display_name":null,"short_description":null,` +
		`"long_description":null,"icon_id":null,"action_button_label":null,"information_link":null}`
	for name, tc := range map[string]struct {
		raw  string
		want attrs
		sent string
	}{
		"every field":    {fullSelfServiceJSON, fullSelfService, fullSelfServiceJSON},
		"only required":  {required, attrs{"category_id": "g1", "is_recommended": false}, required},
		"fields missing": {`{"category_id":"g1"}`, attrs{"category_id": "g1", "is_recommended": false}, required},
		"empty texts": {`{"category_id":"g1","display_name":"","short_description":"","action_button_label":""}`,
			attrs{"category_id": "g1", "is_recommended": false}, required},
		"null":    {`null`, nil, `null`},
		"missing": {``, nil, `null`},
	} {
		t.Run(name, func(t *testing.T) { p.expectRoundTrip(t, tc.raw, tc.want, tc.sent) })
	}
}

func TestLiftoff_RoundTrip(t *testing.T) {
	p := presentation{liftoffAttribute().GetType(), liftoffToAPI, liftoffFromAPI}
	for name, tc := range map[string]struct {
		raw  string
		want attrs
		sent string
	}{
		"every field": {`{"mode":"during_liftoff","friendly_name":"Tools"}`,
			attrs{"mode": "during_liftoff", "friendly_name": "Tools"}, `{"mode":"during_liftoff","friendly_name":"Tools"}`},
		// Iru refuses friendly_name, even null, with these modes.
		"hidden":              {`{"mode":"during_liftoff_hidden"}`, attrs{"mode": "during_liftoff_hidden"}, `{"mode":"during_liftoff_hidden"}`},
		"after":               {`{"mode":"after_liftoff"}`, attrs{"mode": "after_liftoff"}, `{"mode":"after_liftoff"}`},
		"default":             {`{"mode":"during_liftoff","friendly_name":null}`, nil, `null`},
		"default, empty name": {`{"mode":"during_liftoff","friendly_name":""}`, nil, `null`},
		"hidden, empty name": {`{"mode":"during_liftoff_hidden","friendly_name":""}`,
			attrs{"mode": "during_liftoff_hidden"}, `{"mode":"during_liftoff_hidden"}`},
		"default, only mode": {`{"mode":"during_liftoff"}`, nil, `null`},
		"null":               {`null`, nil, `null`},
		"missing":            {``, nil, `null`},
	} {
		t.Run(name, func(t *testing.T) { p.expectRoundTrip(t, tc.raw, tc.want, tc.sent) })
	}

	explicit := types.ObjectValueMust(liftoffAttribute().GetType().(types.ObjectType).AttrTypes, map[string]attr.Value{
		"mode": types.StringValue("during_liftoff"), "friendly_name": types.StringNull(),
	})
	if raw, diags := liftoffToAPI(context.Background(), explicit); diags.HasError() || string(raw) != jsonNull {
		t.Errorf("the default is sent as %s (%v), want null", raw, diags)
	}
}

func TestPresentation_UnexpectedResponse(t *testing.T) {
	for name, fromAPI := range map[string]func(context.Context, json.RawMessage) (types.Object, diag.Diagnostics){
		"self_service": selfServiceFromAPI, "liftoff": liftoffFromAPI,
	} {
		if _, diags := fromAPI(context.Background(), json.RawMessage(`["x"]`)); !diags.HasError() {
			t.Errorf("%s: an array was accepted", name)
		}
	}
}
