package provider

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// typedResource is the name of a resource for a single type of library item.
type typedResource string

// typedTerraform is Terraform with one resource for a single type of library item.
type typedTerraform struct {
	terraform
	computed []string // the top-level computed attributes
}

// terraform returns Terraform with the provider configured for api.
func (r typedResource) terraform(t *testing.T, api http.Handler) typedTerraform {
	t.Helper()
	tf := typedTerraform{terraform: newTerraform(t, api)}
	schemas, err := tf.server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	schema := schemas.ResourceSchemas[string(r)]
	tf.typeName, tf.object = string(r), schema.ValueType().(tftypes.Object)
	for _, attribute := range schema.Block.Attributes {
		if attribute.Computed {
			tf.computed = append(tf.computed, attribute.Name)
		}
	}
	return tf
}

// value returns a as a value of the resource. A nil a is no resource.
func (tf typedTerraform) value(a attrs) tftypes.Value {
	if a == nil {
		return tftypes.NewValue(tf.object, nil)
	}
	return a.valueOf(tf.object)
}

func (tf typedTerraform) validate(config attrs) []*tfprotov6.Diagnostic {
	tf.t.Helper()
	return tf.terraform.validate(tf.value(config))
}

// plan proposes, as Terraform does, the prior value of each computed attribute that is
// not configured. A nil prior creates.
func (tf typedTerraform) plan(prior, config attrs) tftypes.Value {
	tf.t.Helper()
	proposed := config.with(nil)
	for _, name := range tf.computed {
		if proposed[name] == nil {
			proposed[name] = prior[name]
		}
	}
	planned, diags := tf.planProposed(tf.value(prior), tf.value(proposed), tf.value(config))
	expectNoDiagnostics(tf.t, diags)
	return planned
}

// apply plans config and applies the plan.
func (tf typedTerraform) apply(prior, config attrs) (tftypes.Value, []*tfprotov6.Diagnostic) {
	tf.t.Helper()
	return tf.applyConfig(tf.value(prior), tf.plan(prior, config), tf.value(config))
}

func (tf typedTerraform) read(state attrs) tftypes.Value {
	tf.t.Helper()
	got, diags := tf.terraform.read(tf.value(state))
	expectNoDiagnostics(tf.t, diags)
	return got
}

// expectSettled wants a refresh of state to change nothing, and a plan of config after it
// to be empty.
func (tf typedTerraform) expectSettled(state, config attrs) {
	tf.t.Helper()
	expectValue(tf.t, tf.read(state), tf.value(state))
	expectValue(tf.t, tf.plan(state, config), tf.value(state))
}
