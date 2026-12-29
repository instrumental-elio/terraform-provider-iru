package provider

import (
	"net/http"
	"testing"
)

var (
	secondToken  = attrs{"server_token_wo": otherToken, "server_token_wo_version": 2}
	renewed      = attrs{"server_token_wo_version": 2, "server_token_expires_at": renewedExpiry}
	renewedLater = attrs{"server_token_wo_version": 2, "server_token_expires_at": unknown}
	newEmail     = attrs{"support_email": "help@example.com"}
	sendsEmail   = patchIntegration("a1", `{"support_email":"help@example.com"}`)
	sendsRenewal = renewIntegration("a1", otherToken)
)

var renewals = map[string]struct {
	prior, config, planned, want attrs
	requests                     []itemRequest
}{
	"new version": {adeState, adeConfig.with(secondToken), adeState.with(renewedLater), adeState.with(renewed),
		[]itemRequest{sendsRenewal}},
	"first version, on import": {adeImported, adeConfig.with(secondToken), adeState.with(renewedLater), adeState.with(renewed),
		[]itemRequest{sendsRenewal}},
	"settings too": {adeState, adeConfig.with(secondToken).with(newEmail), adeState.with(renewedLater).with(newEmail),
		adeState.with(renewed).with(newEmail), []itemRequest{sendsEmail, sendsRenewal}},
	"same version": {adeState, adeConfig.with(newEmail).with(attrs{"server_token_wo": otherToken}),
		adeState.with(newEmail), adeState.with(newEmail), []itemRequest{sendsEmail}},
	"token removed": {adeState, adeSettings, adeImported, adeImported, nil},
}

func TestADEIntegration_Renew(t *testing.T) {
	for name, tc := range renewals {
		t.Run(name, func(t *testing.T) {
			api := &adeServer{integrations: exampleIntegrations()}
			tf := adeIntegrationType.terraform(t, api)
			expectValue(t, tf.plan(tc.prior, tc.config), tf.value(tc.planned))
			if tf.replaces(tc.prior, tc.config) {
				t.Error("the change replaces the integration")
			}
			state, diags := tf.apply(tc.prior, tc.config)
			expectNoDiagnostics(t, diags)
			expectValue(t, state, tf.value(tc.want))
			api.expectRequests(t, tc.requests...)
			tf.expectSettled(tc.want, tc.config)
		})
	}
}

// A version that turns out to be the old one must not renew.
func TestADEIntegration_RenewDecidedAtApply(t *testing.T) {
	api := &adeServer{integrations: exampleIntegrations()}
	tf := adeIntegrationType.terraform(t, api)
	planned := tf.plan(adeState, adeConfig.with(attrs{"server_token_wo_version": unknown}))
	want := adeState.with(attrs{"server_token_wo_version": unknown, "server_token_expires_at": unknown})
	expectValue(t, planned, tf.value(want))
	// Terraform fills in the version before it applies.
	planned = tf.value(adeState.with(attrs{"server_token_expires_at": unknown}))
	state, diags := tf.applyConfig(tf.value(adeState), planned, tf.value(adeConfig))
	expectNoDiagnostics(t, diags)
	expectValue(t, state, tf.value(adeState))
	api.expectRequests(t)
}

func TestADEIntegration_RenewFailureKeepsSettings(t *testing.T) {
	config, saved := adeConfig.with(secondToken).with(newEmail), adeState.with(newEmail)
	for name, status := range map[string]int{"refused": http.StatusUnprocessableEntity, "unknown outcome": http.StatusBadGateway} {
		t.Run(name, func(t *testing.T) {
			api := &adeServer{
				integrations: exampleIntegrations(),
				refuse:       map[string]answerWith{"renew": {status, `{"errors":[{"detail":"Wrong server"}]}`}},
			}
			tf := adeIntegrationType.terraform(t, api)
			state, diags := tf.apply(adeState, config)
			expectDiagnostic(t, diags, isError, "Wrong server")
			expectDiagnostic(t, diags, isError, "server_token_wo_version")
			expectValue(t, state, tf.value(saved))
			api.expectRequests(t, sendsEmail, sendsRenewal)

			// The next run shows only the renewal, and does it.
			expectValue(t, tf.read(saved), tf.value(saved))
			expectValue(t, tf.plan(saved, config), tf.value(saved.with(renewedLater)))
			api.refuse = nil
			state, diags = tf.apply(saved, config)
			expectNoDiagnostics(t, diags)
			expectValue(t, state, tf.value(saved.with(renewed)))
			api.expectRequests(t, getIntegration("a1"), sendsRenewal)
		})
	}
}

// A refused change must not be followed by a renewal.
func TestADEIntegration_ChangeFailureStops(t *testing.T) {
	api := &adeServer{
		integrations: exampleIntegrations(),
		refuse:       map[string]answerWith{"PATCH": {http.StatusUnprocessableEntity, `{"errors":[{"detail":"No blueprint"}]}`}},
	}
	tf := adeIntegrationType.terraform(t, api)
	state, diags := tf.apply(adeState, adeConfig.with(attrs{"device_assignment": toRouting, "server_token_wo_version": 2}))
	expectDiagnostic(t, diags, isError, "No blueprint")
	expectValue(t, state, tf.value(adeState))
	api.expectRequests(t, patchIntegration("a1", `{"device_assignment":{"mode":"blueprint_routing"}}`))
}
