package provider

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func long(n int) string { return strings.Repeat("é", n) }

func withSelfService(changes attrs) attrs {
	return attrs{"self_service": fullSelfService.with(changes)}
}

func withLiftoff(mode, name any) attrs {
	return attrs{"liftoff": attrs{"mode": mode, "friendly_name": name}}
}

// configCheck is a change to a valid configuration.
type configCheck struct {
	changes attrs
	want    string // text of the error, or "" for none
}

func (c configCheck) expect(t *testing.T, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	if c.want == "" {
		expectNoDiagnostics(t, diags)
		return
	}
	expectDiagnostic(t, diags, isError, c.want)
}

// scriptChecks are changes to fullScript.
var scriptChecks = map[string]configCheck{
	"self_service_only":            {attrs{"execution_frequency": "self_service_only", "self_service": nil}, "self_service_only"},
	"self_service_only, offered":   {attrs{"execution_frequency": "self_service_only"}, ""},
	"self_service_only, unknown":   {attrs{"execution_frequency": "self_service_only", "self_service": unknown}, ""},
	"unknown frequency":            {attrs{"execution_frequency": unknown, "self_service": nil}, ""},
	"other frequency":              {attrs{"execution_frequency": "every_day"}, "execution_frequency"},
	"name, longest":                {attrs{"name": long(256)}, ""},
	"name":                         {attrs{"name": long(257)}, "name"},
	"empty audit_script":           {attrs{"audit_script": ""}, "audit_script"},
	"empty remediation_script":     {attrs{"remediation_script": ""}, "remediation_script"},
	"texts, longest":               {withSelfService(attrs{"display_name": long(30), "short_description": long(170), "action_button_label": long(12)}), ""},
	"display_name":                 {withSelfService(attrs{"display_name": long(31)}), "display_name"},
	"short_description":            {withSelfService(attrs{"short_description": long(171)}), "short_description"},
	"action_button_label":          {withSelfService(attrs{"action_button_label": long(13)}), "action_button_label"},
	"long_description, longest":    {withSelfService(attrs{"long_description": attrs{"text": long(4000)}}), ""},
	"long_description":             {withSelfService(attrs{"long_description": attrs{"text": long(4001)}}), "text"},
	"empty display_name":           {withSelfService(attrs{"display_name": ""}), "display_name"},
	"empty short_description":      {withSelfService(attrs{"short_description": ""}), "short_description"},
	"empty action_button_label":    {withSelfService(attrs{"action_button_label": ""}), "action_button_label"},
	"empty friendly_name":          {withLiftoff("during_liftoff", ""), "friendly_name"},
	"link, longest":                {withSelfService(attrs{"information_link": attrs{"label": long(32), "url": "u"}}), ""},
	"link label":                   {withSelfService(attrs{"information_link": attrs{"label": long(33), "url": "u"}}), "label"},
	"link without url":             {withSelfService(attrs{"information_link": attrs{"label": "l"}}), "url"},
	"no category":                  {withSelfService(attrs{"category_id": nil}), "category_id"},
	"unknown texts":                {withSelfService(attrs{"category_id": unknown, "display_name": unknown, "long_description": unknown}), ""},
	"friendly_name, longest":       {withLiftoff("during_liftoff", long(255)), ""},
	"friendly_name":                {withLiftoff("during_liftoff", long(256)), "friendly_name"},
	"friendly_name, hidden":        {withLiftoff("during_liftoff_hidden", "Tools"), "friendly_name"},
	"friendly_name, after":         {withLiftoff("after_liftoff", "Tools"), "friendly_name"},
	"friendly_name, unknown mode":  {withLiftoff(unknown, "Tools"), ""},
	"unknown friendly_name, after": {withLiftoff("after_liftoff", unknown), ""},
	"unknown liftoff":              {attrs{"liftoff": unknown}, ""},
	"other mode":                   {withLiftoff("before_liftoff", nil), "mode"},
}

func TestCustomScript_Validation(t *testing.T) {
	for name, tc := range scriptChecks {
		t.Run(name, func(t *testing.T) {
			tc.expect(t, customScriptType.terraform(t, &itemServer{}).validate(fullScript.with(tc.changes)))
		})
	}
}
