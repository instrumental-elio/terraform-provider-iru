package provider

import (
	"context"
	"encoding/json"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &customScriptResource{}
	_ resource.ResourceWithConfigure      = &customScriptResource{}
	_ resource.ResourceWithImportState    = &customScriptResource{}
	_ resource.ResourceWithIdentity       = &customScriptResource{}
	_ resource.ResourceWithValidateConfig = &customScriptResource{}
)

const customScriptItem = "custom_script"

func NewCustomScriptResource() resource.Resource { return &customScriptResource{} }

type customScriptResource struct {
	typedItemResource[customScriptModel, *customScriptModel]
}

type customScriptModel struct {
	typedItem
	itemPresentation
	ExecutionFrequency    types.String `tfsdk:"execution_frequency"`
	AuditScript           types.String `tfsdk:"audit_script"`
	RemediationScript     types.String `tfsdk:"remediation_script"`
	RestartAfterExecution types.Bool   `tfsdk:"restart_after_execution"`
}

// customScriptConfiguration is the configuration of the item in the API. Old items can
// have a null execution_frequency.
type customScriptConfiguration struct {
	ExecutionFrequency    *string `json:"execution_frequency"`
	AuditScript           *string `json:"audit_script"`
	RemediationScript     *string `json:"remediation_script"`
	RestartAfterExecution bool    `json:"restart_after_execution"`
}

func (r *customScriptResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// Version 0 was the resource on API v1. There is no upgrade from it.
		Version: 1,
		MarkdownDescription: "Manages an Iru Custom Script, which runs on Macs.\n\n" +
			"This resource uses Iru API v2, which Iru labels Preview, so it may change.\n\n" +
			"The whole item is declared here. An attribute left out has its default, so removing one clears it in " +
			"Iru, and a value set in the Iru console shows as a difference.\n\n" +
			"A state written for API v1, with attributes such as `script`, cannot be read. Remove the resource from " +
			"the state with `terraform state rm` and import it again.",
		Attributes: typedItemAttributes(map[string]schema.Attribute{
			"execution_frequency": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "How often the script runs: `once`, `every_15_minutes`, `daily` or " +
					"`self_service_only`. The last one runs it only from Self Service and needs `self_service`.",
				Validators: []validator.String{
					stringvalidator.OneOf("once", "every_15_minutes", "daily", selfServiceOnly),
				},
			},
			"audit_script": scriptAttribute(true, "The script, which runs as root. An exit code other than 0 runs "+
				"`remediation_script`, or raises an alert if there is none."),
			"remediation_script": scriptAttribute(false, "Script that runs when `audit_script` fails."),
			"restart_after_execution": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether the Mac restarts after the script succeeds. Defaults to `false`.",
			},
			"self_service": selfServiceAttribute(),
			"liftoff":      liftoffAttribute(),
			"icon_id":      iconIDAttribute(),
		}),
	}
}

func (r *customScriptResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config customScriptModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.checkSelfServiceOnly(path.Root("execution_frequency"), config.ExecutionFrequency)...)
}

func (m *customScriptModel) itemType() string { return customScriptItem }

func (m *customScriptModel) bodies() map[string][]types.String {
	return map[string][]types.String{
		"audit_script":       {m.AuditScript},
		"remediation_script": {m.RemediationScript},
	}
}

func (m *customScriptModel) input(ctx context.Context) (client.LibraryItemInput, diag.Diagnostics) {
	var in client.LibraryItemInput
	diags := m.addTo(ctx, &in)
	configuration, err := json.Marshal(customScriptConfiguration{
		ExecutionFrequency:    m.ExecutionFrequency.ValueStringPointer(),
		AuditScript:           m.AuditScript.ValueStringPointer(),
		RemediationScript:     m.RemediationScript.ValueStringPointer(),
		RestartAfterExecution: m.RestartAfterExecution.ValueBool(),
	})
	if err != nil {
		diags.AddError("Error encoding custom script", err.Error())
	}
	in.Configuration = configuration
	return in, diags
}

func (m *customScriptModel) load(ctx context.Context, item *client.LibraryItem) diag.Diagnostics {
	presentation, diags := loadPresentation(ctx, item)
	var configuration customScriptConfiguration
	if err := json.Unmarshal(item.Configuration, &configuration); err != nil {
		diags.AddError(unexpectedResponse, err.Error())
	}
	m.itemPresentation = presentation
	m.ExecutionFrequency = types.StringPointerValue(configuration.ExecutionFrequency)
	m.AuditScript = types.StringPointerValue(configuration.AuditScript)
	m.RemediationScript = types.StringPointerValue(configuration.RemediationScript)
	m.RestartAfterExecution = types.BoolValue(configuration.RestartAfterExecution)
	return diags
}

func (m *customScriptModel) keepEquivalent(prior *customScriptModel) {
	m.keepDefaultLiftoff(prior.itemPresentation)
	m.AuditScript = keepScript(prior.AuditScript, m.AuditScript)
	m.RemediationScript = keepScript(prior.RemediationScript, m.RemediationScript)
}
