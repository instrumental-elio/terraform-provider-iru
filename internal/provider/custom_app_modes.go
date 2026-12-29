package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The two objects of a custom app whose fields depend on their mode. The API refuses a
// field of another mode, even null. The API documents that a PATCH which names the mode
// switches to that choice, so the provider always sends the mode with all its fields. That
// Iru then drops the fields of the previous mode has not been confirmed on a tenant.

const (
	installerZip    = "zip"
	auditAndEnforce = "audit_and_enforce"
)

// appInstaller is installer in Terraform and in the API. Old items can have a null
// unzip_location.
type appInstaller struct {
	Mode          string  `tfsdk:"mode" json:"mode"`
	FileID        string  `tfsdk:"file_id" json:"file_id"`
	UnzipLocation *string `tfsdk:"unzip_location" json:"unzip_location,omitempty"`
}

// installEnforcement is install_enforcement in Terraform and in the API. Old items can
// have a null audit_script.
type installEnforcement struct {
	Mode        string  `tfsdk:"mode" json:"mode"`
	AuditScript *string `tfsdk:"audit_script" json:"audit_script,omitempty"`
}

func installerAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Required:            true,
		MarkdownDescription: "The file that installs the app.",
		Validators:          []validator.Object{fieldOfMode{field: "unzip_location", mode: installerZip}},
		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "What the file is: `package` for a `.pkg` or `.mpkg`, `disk_image` for a `.dmg` " +
					"whose apps are copied to `/Applications`, or `zip` for an archive that is expanded to " +
					"`unzip_location`. A package or disk image can also be inside a `.zip`.",
				Validators: []validator.String{stringvalidator.OneOf("package", "disk_image", installerZip)},
			},
			"file_id": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "ID of an `iru_upload` with `file_type` `custom_app_installer`. A new ID updates " +
					"the app in place.",
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"unzip_location": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Absolute path on the Mac where the archive is expanded, 1024 characters at most. " +
					"Existing files there may be overwritten. Required with the mode `zip`, and refused with the others.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 1024)},
			},
		},
	}
}

func installEnforcementAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Required:            true,
		MarkdownDescription: "When the app is installed.",
		Validators:          []validator.Object{fieldOfMode{field: "audit_script", mode: auditAndEnforce}},
		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "`install_once` installs the app once on each Mac, `audit_and_enforce` runs " +
					"`audit_script` on a schedule and installs the app again when it fails, and `self_service_only` " +
					"installs the app only from Self Service and needs `self_service`.",
				Validators: []validator.String{stringvalidator.OneOf("install_once", auditAndEnforce, selfServiceOnly)},
			},
			"audit_script": scriptAttribute(false, "Script that checks the app, which runs as root. An exit code "+
				"other than 0 installs the app again. Required with the mode `audit_and_enforce`, and refused with the "+
				"others."),
		},
	}
}

// stringField returns a string of object, or null if object is null or unknown.
func stringField(object types.Object, name string) types.String {
	value, _ := object.Attributes()[name].(types.String)
	return value
}

// keepAuditScript returns current, an install_enforcement, with the audit_script of prior
// if that is the same script.
func keepAuditScript(prior, current types.Object) types.Object {
	if current.IsNull() {
		return current
	}
	const field = "audit_script"
	attributes := current.Attributes()
	attributes[field] = keepScript(stringField(prior, field), stringField(current, field))
	return types.ObjectValueMust(nestedTypes(installEnforcementAttribute()), attributes)
}

// fieldOfMode requires field with mode, and refuses it with every other mode.
type fieldOfMode struct{ field, mode string }

func (v fieldOfMode) Description(context.Context) string {
	return fmt.Sprintf("%s is required with the mode %s and refused with the others.", v.field, v.mode)
}

func (v fieldOfMode) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v fieldOfMode) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	mode, field := stringField(req.ConfigValue, "mode"), stringField(req.ConfigValue, v.field)
	if !isKnown(mode) || field.IsUnknown() {
		return
	}
	switch needed := mode.ValueString() == v.mode; {
	case needed && field.IsNull():
		resp.Diagnostics.AddAttributeError(req.Path.AtName(v.field), v.field+" required",
			fmt.Sprintf("The mode %q needs %s.", v.mode, v.field))
	case !needed && !field.IsNull():
		resp.Diagnostics.AddAttributeError(req.Path.AtName(v.field), v.field+" without "+v.mode,
			fmt.Sprintf("The mode %q takes no %s.", mode.ValueString(), v.field))
	}
}
