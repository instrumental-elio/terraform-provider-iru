package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakeTokenFile stands for the .p7m file of Apple. It is no token.
const fakeTokenFile = "Content-Type: fake/token\r\n\r\nTk9UQVJFQUxUT0tFTk5PVEFSRUFMVE9LRU4=\r\nsecond/fake+line\"of\"the<token>\r\n"

var (
	serverToken = base64.StdEncoding.EncodeToString([]byte(fakeTokenFile))
	otherToken  = base64.StdEncoding.EncodeToString([]byte("another token that is not real"))
	// tokenParts are in the token, in base64 or decoded. None may show anywhere.
	tokenParts = []string{serverToken[:20], serverToken[40:60], serverToken[len(serverToken)-20:],
		"TUFSRUFMVE", "Tk9UQVJF", "UkVBTFRP", "fake/token", "second/fake"}
)

// shown collects everything that the provider returns, as it goes to Terraform.
type shown struct {
	t    *testing.T
	text strings.Builder
}

func (s *shown) state(values ...*tfprotov6.DynamicValue) {
	for _, value := range values {
		if value != nil {
			s.text.Write(value.MsgPack)
			s.text.Write(value.JSON)
		}
	}
}

func (s *shown) diagnostics(diags []*tfprotov6.Diagnostic) {
	for _, d := range diags {
		s.text.WriteString(d.Summary + "\n" + d.Detail + "\n")
	}
}

func (s *shown) expectNoToken() {
	s.t.Helper()
	for _, part := range tokenParts {
		if strings.Contains(s.text.String(), part) {
			s.t.Errorf("the provider returned %q of the token:\n%q", part, s.text.String())
		}
	}
}

// run validates, plans and applies config, reads the result and collects every answer.
func (s *shown) run(tf typedTerraform, prior, config attrs) {
	s.t.Helper()
	ctx := context.Background()
	s.diagnostics(tf.validate(config))
	plan := tf.planChange(tf.value(prior), tf.propose(prior, config), tf.value(config))
	s.state(plan.PlannedState)
	s.text.Write(plan.PlannedPrivate)
	s.diagnostics(plan.Diagnostics)
	applied, err := tf.server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: tf.typeName, PriorState: dynamic(s.t, tf.value(prior)), PlannedState: plan.PlannedState,
		Config: dynamic(s.t, tf.value(config)), PlannedPrivate: plan.PlannedPrivate, PlannedIdentity: plan.PlannedIdentity,
	})
	if err != nil {
		s.t.Fatal(err)
	}
	s.state(applied.NewState)
	s.text.Write(applied.Private)
	s.diagnostics(applied.Diagnostics)
	if !tf.static(applied.NewState).IsNull() {
		s.read(tf, applied)
	}
}

func (s *shown) read(tf typedTerraform, applied *tfprotov6.ApplyResourceChangeResponse) {
	s.t.Helper()
	read, err := tf.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{
		TypeName: tf.typeName, CurrentState: applied.NewState, Private: applied.Private, CurrentIdentity: applied.NewIdentity,
	})
	if err != nil {
		s.t.Fatal(err)
	}
	s.state(read.NewState)
	s.text.Write(read.Private)
	s.diagnostics(read.Diagnostics)
}

// tokenErrors are answers of the API that quote the token, each with a reason of Apple.
func tokenErrors() map[string]string {
	quoted, _ := json.Marshal(fakeTokenFile)
	decoded := strings.Trim(string(quoted), `"`)
	problem := func(detail string) string {
		return `{"errors":[{"detail":"Apple says T_C_NOT_SIGNED ` + detail + `","pointer":"/server_token"}]}`
	}
	return map[string]string{
		"nothing":         problem("today"),
		"base64":          problem("for " + serverToken),
		"escaped base64":  problem("for " + strings.ReplaceAll(serverToken, "T", `\u0054`)),
		"cut off base64":  problem("for " + serverToken[:30] + "..."),
		"middle":          problem("at '" + serverToken[17:64] + "'"),
		"decoded":         problem("for " + decoded),
		"decoded line":    problem("for Tk9UQVJFQUxUT0tFTk5PVEFSRUFMVE9LRU4="),
		"raw body":        `{"message":"T_C_NOT_SIGNED","server_token":"` + serverToken + `"}`,
		"raw body, twice": `{"message":"T_C_NOT_SIGNED for ` + strings.ReplaceAll(decoded, `\`, `\\`) + `"}`,
		"raw body, part":  `{"message":"T_C_NOT_SIGNED near ` + decoded[20:70] + `"}`,
		"not JSON":        "T_C_NOT_SIGNED " + fakeTokenFile,
	}
}

var renewalAndPhone = adeConfig.with(attrs{"support_phone": "1", "server_token_wo_version": 2})

func TestADEIntegration_ErrorHidesToken(t *testing.T) {
	for name, body := range tokenErrors() {
		for operation, prior := range map[string]attrs{"POST": nil, "PATCH": adeState, "renew": adeState} {
			t.Run(name+" "+operation, func(t *testing.T) {
				tf := adeIntegrationType.terraform(t, &adeServer{
					integrations: exampleIntegrations(),
					refuse:       map[string]answerWith{operation: {http.StatusUnprocessableEntity, body}},
				})
				output := &shown{t: t}
				output.run(tf, prior, renewalAndPhone)
				output.expectNoToken()
				if !strings.Contains(output.text.String(), "T_C_NOT_SIGNED") {
					t.Errorf("the reason of Apple is missing: %q", output.text.String())
				}
			})
		}
	}
}

func TestADEIntegration_TokenNeverShown(t *testing.T) {
	api := &adeServer{}
	tf := adeIntegrationType.terraform(t, api)
	output := &shown{t: t}
	output.run(tf, nil, adeConfig)
	output.run(tf, adeState, renewalAndPhone)
	output.diagnostics(tf.validate(renewalAndPhone.with(attrs{"server_token_wo_version": nil})))
	output.expectNoToken()
	if len(api.requests) != 5 || !strings.Contains(api.requests[0].body+api.requests[3].body, serverToken) {
		t.Errorf("the token was not sent: %q", api.requests)
	}
	expectSensitive(t, adeIntegrationType, "server_token_wo")
}

// expectSensitive wants an attribute that Terraform neither stores nor prints.
func expectSensitive(t *testing.T, resource typedResource, name string) {
	t.Helper()
	tf := resource.terraform(t, http.NotFoundHandler())
	schemas, err := tf.server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, attribute := range schemas.ResourceSchemas[string(resource)].Block.Attributes {
		if attribute.Name == name && attribute.WriteOnly && attribute.Sensitive && attribute.Type.Is(tftypes.String) {
			return
		}
	}
	t.Errorf("%s is not write-only and sensitive", name)
}
