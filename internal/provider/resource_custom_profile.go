package provider

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &customProfileResource{}
	_ resource.ResourceWithConfigure   = &customProfileResource{}
	_ resource.ResourceWithImportState = &customProfileResource{}
	_ resource.ResourceWithIdentity    = &customProfileResource{}
)

const customProfileItem = "custom_profile"

func NewCustomProfileResource() resource.Resource { return &customProfileResource{} }

type customProfileResource struct {
	typedItemResource[customProfileModel, *customProfileModel]
}

type customProfileModel struct {
	typedItem
	profileContent
	InstallOnDeviceFamilies types.Set `tfsdk:"install_on_device_families"`
}

// customProfileConfiguration is the configuration of the item in the API, which holds the
// file in base64.
type customProfileConfiguration struct {
	Mobileconfig []byte `json:"mobileconfig"`
}

func (r *customProfileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// Version 0 was the resource on API v1. There is no upgrade from it.
		Version: 1,
		MarkdownDescription: "Manages an Iru Custom Profile, a configuration profile (`.mobileconfig`).\n\n" +
			"This resource uses Iru API v2, which Iru labels Preview, so it may change.\n\n" +
			"~> **The content of the profile is stored in the Terraform state as plain text.** A profile can contain " +
			"passwords, such as the one of a Wi-Fi network, so protect the state and the plan files.\n\n" +
			"The whole item is declared here. An attribute left out has its default, and a value changed in the Iru " +
			"console, including the content of the profile, shows as a difference.\n\n" +
			"A state written for API v1, with attributes such as `profile_file`, cannot be read. Remove the resource " +
			"from the state with `terraform state rm` and import it again.",
		Attributes: typedItemAttributes(map[string]schema.Attribute{
			"install_on_device_families": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				MarkdownDescription: "Device families that get the profile, at least one of `mac`, `iphone`, `ipad`, " +
					"`tv` and `vision`.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.OneOf("mac", "iphone", "ipad", "tv", "vision")),
				},
			},
			"mobileconfig": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "The profile as text, usually `file(\"wifi.mobileconfig\")`. Set exactly one of " +
					"`mobileconfig` and `mobileconfig_base64`. An import sets this one, unless Terraform cannot hold the " +
					"file unchanged as text. Terraform normalizes text to the Unicode form NFC, which changes the bytes of " +
					"a file in another form. Use `mobileconfig_base64` when the exact bytes matter.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ExactlyOneOf(path.MatchRoot("mobileconfig_base64")),
				},
			},
			"mobileconfig_base64": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "The profile in base64, usually `filebase64(\"signed.mobileconfig\")`. Use it for a " +
					"signed or binary profile, which is not text.",
				Validators: []validator.String{base64File{}},
			},
		}),
	}
}

func (m *customProfileModel) itemType() string { return customProfileItem }

func (m *customProfileModel) bodies() map[string][]types.String {
	return map[string][]types.String{"mobileconfig": m.spellings()}
}

func (m *customProfileModel) input(ctx context.Context) (client.LibraryItemInput, diag.Diagnostics) {
	var in client.LibraryItemInput
	diags := m.InstallOnDeviceFamilies.ElementsAs(ctx, &in.InstallOnDeviceFamilies, false)
	slices.Sort(in.InstallOnDeviceFamilies)
	content, err := m.bytes()
	if err != nil {
		diags.AddAttributeError(path.Root("mobileconfig_base64"), "Invalid base64", err.Error())
	}
	configuration, err := json.Marshal(customProfileConfiguration{content})
	if err != nil {
		diags.AddError("Error encoding custom profile", err.Error())
	}
	in.Configuration = configuration
	return in, diags
}

func (m *customProfileModel) load(_ context.Context, item *client.LibraryItem) diag.Diagnostics {
	var diags diag.Diagnostics
	var configuration customProfileConfiguration
	if err := json.Unmarshal(item.Configuration, &configuration); err != nil {
		diags.AddError(unexpectedResponse, err.Error())
	} else if len(configuration.Mobileconfig) == 0 {
		diags.AddError(unexpectedResponse, "The custom profile came without its mobileconfig.")
	}
	m.InstallOnDeviceFamilies = stringSet(item.InstallOnDeviceFamilies)
	m.profileContent = newProfileContent(configuration.Mobileconfig)
	return diags
}

func (m *customProfileModel) keepEquivalent(prior *customProfileModel) {
	m.keepForm(prior.profileContent)
}
