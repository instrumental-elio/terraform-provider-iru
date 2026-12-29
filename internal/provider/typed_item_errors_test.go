package provider

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// refuseAll answers every request with status 400 and body.
func refuseAll(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(body))
	})
}

// operations runs each operation on an item with state and returns its diagnostics. All
// but the creation, which has no state, have state to hide too.
func (tf typedTerraform) operations(state, config attrs) map[string][]*tfprotov6.Diagnostic {
	tf.t.Helper()
	out := map[string][]*tfprotov6.Diagnostic{}
	_, out["create"] = tf.apply(nil, config)
	_, out["update"] = tf.apply(state, config)
	_, out["read"] = tf.terraform.read(tf.value(state))
	_, out["delete"] = tf.applyConfig(tf.value(state), tf.value(nil), tf.value(nil))
	return out
}

func TestCustomScript_ErrorHidesScripts(t *testing.T) {
	config := smallScript.with(attrs{"audit_script": "echo \"<a>\"\nexit 1\n", "remediation_script": "\nrm x\n"})
	state := smallState.with(attrs{"audit_script": "echo old\n", "remediation_script": "rm old"})
	tf := customScriptType.terraform(t, refuseAll(`{"errors":[{"detail":`+
		`"bad 'echo \"\u003ca\u003e\"\nexit 1' and 'rm x' for 'echo old' and 'rm old'","pointer":"/configuration"}]}`))
	const hidden = "'(sensitive)'"
	got := tf.operations(state, config)
	for operation, want := range map[string]string{
		"create": "bad " + hidden + " and " + hidden + " for 'echo old' and 'rm old' (/configuration)",
		"update": "bad " + hidden + " and " + hidden + " for " + hidden + " and " + hidden + " (/configuration)",
		"read":   "for " + hidden + " and " + hidden + " (/configuration)",
		"delete": "for " + hidden + " and " + hidden + " (/configuration)",
	} {
		t.Run(operation, func(t *testing.T) { expectDiagnostic(t, got[operation], isError, want) })
	}
}

// Such a detail may quote a part of the script, which cannot be found and removed.
func TestCustomScript_ErrorAtScriptHidesDetail(t *testing.T) {
	for _, field := range []string{"audit_script", "remediation_script"} {
		pointer := "/configuration/" + field
		tf := customScriptType.terraform(t, refuseAll(`{"errors":[{"title":"part","detail":"part of it","pointer":"`+
			pointer+`"},{"detail":"too long","pointer":"/name"}]}`))
		for operation, diags := range tf.operations(smallState, smallScript.with(attrs{"name": "New"})) {
			t.Run(field+" "+operation, func(t *testing.T) {
				expectDiagnostic(t, diags, isError, "status=400: details hidden ("+
					pointer+"); too long (/name)")
				expectNoSecret(t, tf.value(nil), diags, "part")
			})
		}
	}
}

func TestCustomScript_ErrorKeepsState(t *testing.T) {
	tf := customScriptType.terraform(t, refuseAll(`{}`))
	created, _ := tf.apply(nil, smallScript)
	expectValue(t, created, tf.value(nil))
	updated, _ := tf.apply(smallState, smallScript.with(attrs{"name": "New"}))
	expectValue(t, updated, tf.value(smallState))
}
