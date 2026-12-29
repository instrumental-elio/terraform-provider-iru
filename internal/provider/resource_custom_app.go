package provider

import (
	"context"
	"encoding/json"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &customAppResource{}
	_ resource.ResourceWithConfigure      = &customAppResource{}
	_ resource.ResourceWithImportState    = &customAppResource{}
	_ resource.ResourceWithIdentity       = &customAppResource{}
	_ resource.ResourceWithValidateConfig = &customAppResource{}
)

const customAppItem = "custom_app"

func NewCustomAppResource() resource.Resource { return &customAppResource{} }

type customAppResource struct {
	typedItemResource[customAppModel, *customAppModel]
}

type customAppModel struct {
	typedItem
	itemPresentation
	Installer           types.Object `tfsdk:"installer"`
	InstallEnforcement  types.Object `tfsdk:"install_enforcement"`
	PreinstallScript    types.String `tfsdk:"preinstall_script"`
	PostinstallScript   types.String `tfsdk:"postinstall_script"`
	RestartAfterInstall types.Bool   `tfsdk:"restart_after_install"`
}

// customAppConfiguration is the configuration of the item in the API.
type customAppConfiguration struct {
	Installer           json.RawMessage `json:"installer"`
	InstallEnforcement  json.RawMessage `json:"install_enforcement"`
	PreinstallScript    *string         `json:"preinstall_script"`
	PostinstallScript   *string         `json:"postinstall_script"`
	RestartAfterInstall bool            `json:"restart_after_install"`
}

func (r *customAppResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// Version 0 was the resource on API v1. There is no upgrade from it.
		Version: 1,
		MarkdownDescription: "Manages an Iru Custom App, which installs a package, a disk image or an archive on Macs. " +
			"`iru_upload` uploads the file.\n\n" +
			"This resource uses Iru API v2, which Iru labels Preview, so it may change.\n\n" +
			"The whole item is declared here. An attribute left out has its default, so removing one clears it in " +
			"Iru, and a value set in the Iru console shows as a difference.\n\n" +
			"A state written for API v1, with attributes such as `file_key`, cannot be read. Remove the resource from " +
			"the state with `terraform state rm` and import it again.",
		Attributes: typedItemAttributes(map[string]schema.Attribute{
			"installer":           installerAttribute(),
			"install_enforcement": installEnforcementAttribute(),
			"preinstall_script":   scriptAttribute(false, "Script that runs as root before the installation."),
			"postinstall_script":  scriptAttribute(false, "Script that runs as root after the installation."),
			"restart_after_install": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "Whether the Mac restarts after the app is installed. Users see a countdown of 30 " +
					"minutes. Defaults to `false`.",
			},
			"self_service": selfServiceAttribute(),
			"liftoff":      liftoffAttribute(),
			"icon_id":      iconIDAttribute(),
		}),
	}
}

func (r *customAppResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config customAppModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(config.checkSelfServiceOnly(
		path.Root("install_enforcement").AtName("mode"), stringField(config.InstallEnforcement, "mode"))...)
}

func (m *customAppModel) itemType() string { return customAppItem }

func (m *customAppModel) bodies() map[string][]types.String {
	return map[string][]types.String{
		"audit_script":       {stringField(m.InstallEnforcement, "audit_script")},
		"preinstall_script":  {m.PreinstallScript},
		"postinstall_script": {m.PostinstallScript},
	}
}

func (m *customAppModel) input(ctx context.Context) (client.LibraryItemInput, diag.Diagnostics) {
	var in client.LibraryItemInput
	diags := m.addTo(ctx, &in)
	installer, more := nestedToAPI[appInstaller](ctx, m.Installer)
	diags.Append(more...)
	enforcement, more := nestedToAPI[installEnforcement](ctx, m.InstallEnforcement)
	if diags.Append(more...); diags.HasError() {
		return in, diags
	}
	configuration, err := json.Marshal(customAppConfiguration{
		Installer:           installer,
		InstallEnforcement:  enforcement,
		PreinstallScript:    m.PreinstallScript.ValueStringPointer(),
		PostinstallScript:   m.PostinstallScript.ValueStringPointer(),
		RestartAfterInstall: m.RestartAfterInstall.ValueBool(),
	})
	if err != nil {
		diags.AddError("Error encoding custom app", err.Error())
	}
	in.Configuration = configuration
	return in, diags
}

func (m *customAppModel) load(ctx context.Context, item *client.LibraryItem) diag.Diagnostics {
	presentation, diags := loadPresentation(ctx, item)
	var configuration customAppConfiguration
	if err := json.Unmarshal(item.Configuration, &configuration); err != nil {
		diags.AddError(unexpectedResponse, err.Error())
	}
	var more diag.Diagnostics
	m.itemPresentation = presentation
	m.Installer, more = nestedFromAPI[appInstaller](ctx, configuration.Installer, nestedTypes(installerAttribute()))
	diags.Append(more...)
	m.InstallEnforcement, more = nestedFromAPI[installEnforcement](
		ctx, configuration.InstallEnforcement, nestedTypes(installEnforcementAttribute()))
	diags.Append(more...)
	m.PreinstallScript = types.StringPointerValue(configuration.PreinstallScript)
	m.PostinstallScript = types.StringPointerValue(configuration.PostinstallScript)
	m.RestartAfterInstall = types.BoolValue(configuration.RestartAfterInstall)
	return diags
}

func (m *customAppModel) keepEquivalent(prior *customAppModel) {
	m.keepDefaultLiftoff(prior.itemPresentation)
	m.InstallEnforcement = keepAuditScript(prior.InstallEnforcement, m.InstallEnforcement)
	m.PreinstallScript = keepScript(prior.PreinstallScript, m.PreinstallScript)
	m.PostinstallScript = keepScript(prior.PostinstallScript, m.PostinstallScript)
}
