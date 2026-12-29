package provider

import (
	"context"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &adeDevicesDataSource{}
	_ datasource.DataSourceWithConfigure = &adeDevicesDataSource{}
)

func NewADEDevicesDataSource() datasource.DataSource { return &adeDevicesDataSource{} }

type adeDevicesDataSource struct{ client *client.Client }

type adeDevicesModel struct {
	ADEIntegrationID types.String           `tfsdk:"ade_integration_id"`
	SerialNumber     types.String           `tfsdk:"serial_number"`
	IsEnrolled       types.Bool             `tfsdk:"is_enrolled"`
	Results          []adeDeviceResultModel `tfsdk:"results"`
}

type adeDeviceResultModel struct {
	adeDeviceModel
	Model                   types.String `tfsdk:"model"`
	DeviceFamily            types.String `tfsdk:"device_family"`
	EnrollmentProfileStatus types.String `tfsdk:"enrollment_profile_status"`
	LastAssignmentResult    types.String `tfsdk:"last_assignment_result"`
}

func (d *adeDevicesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ade_devices"
}

func (d *adeDevicesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	filter := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: description,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up the devices that Apple Business Manager assigned to the integrations for " +
			"Automated Device Enrollment (ADE), enrolled or not (Iru API v2, Preview). Every filter is optional, and a " +
			"device must match all that are set. Use the `id` of a result to import an `iru_ade_device`.",
		Attributes: map[string]schema.Attribute{
			"ade_integration_id": filter("Only the devices of the `iru_ade_integration` with this ID."),
			"serial_number":      filter("Only the device with exactly this serial number."),
			"is_enrolled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Only devices that have enrolled (`true`), or that have not (`false`).",
			},
			"results": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matching devices.",
				NestedObject:        schema.NestedAttributeObject{Attributes: adeDeviceResultAttributes()},
			},
		},
	}
}

func adeDeviceResultAttributes() map[string]schema.Attribute {
	text := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: description}
	}
	return map[string]schema.Attribute{
		"id": text("ADE device ID, to import an `iru_ade_device`."),
		"device_assignment": schema.SingleNestedAttribute{
			Computed:            true,
			MarkdownDescription: "How the device gets its blueprint. Null if its blueprint was deleted.",
			Attributes: map[string]schema.Attribute{
				"mode":         text("`blueprint` or `blueprint_routing`."),
				"blueprint_id": text("ID of the blueprint. Null with Blueprint Routing."),
			},
		},
		"user_id":   text("ID of the user, or null."),
		"asset_tag": text("Asset tag, or null."),
		"tag_ids": schema.SetAttribute{Computed: true, ElementType: types.StringType,
			MarkdownDescription: "IDs of the tags. Null if the device has none."},
		"ade_library_item_id": text("ID of the library item used instead of the one on the blueprint, or null."),
		"serial_number":       text("Serial number."),
		"ade_integration_id":  text("ID of the integration that the device came from."),
		"device_id":           text("ID of the enrolled device, for `iru_device`. Null if the device has not enrolled."),
		"model":               text("Model name."),
		"device_family":       text("`mac`, `iphone`, `ipad`, `ipod`, `tv` or `vision`. Null for one that Iru does not know."),
		"enrollment_profile_status": text("Status of the enrollment profile at Apple: `empty` (none), `assigned`, " +
			"`pushed` (the device fetched it) or `removed`."),
		"last_assignment_result": text("What Apple answered when Iru last sent an enrollment profile: `success`, " +
			"`failed` or `not_accessible` (Apple does not have the device in this integration). Null while an " +
			"assignment is pending, or before the first one."),
	}
}

func (d *adeDevicesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureClient(req.ProviderData, &resp.Diagnostics); c != nil {
		d.client = c
	}
}

func (d *adeDevicesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config adeDevicesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	devices, err := d.client.ListADEDevices(ctx, client.ADEDeviceFilter{
		IntegrationID: config.ADEIntegrationID.ValueString(),
		SerialNumber:  config.SerialNumber.ValueString(),
		IsEnrolled:    config.IsEnrolled.ValueBoolPointer(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading ADE devices", err.Error())
		return
	}
	config.Results = make([]adeDeviceResultModel, 0, len(devices))
	for _, device := range devices {
		common, diags := adeDeviceFrom(ctx, device)
		resp.Diagnostics.Append(diags...)
		config.Results = append(config.Results, adeDeviceResultModel{
			adeDeviceModel:          common,
			Model:                   types.StringValue(device.Apple.Model),
			DeviceFamily:            types.StringPointerValue(device.Apple.DeviceFamily),
			EnrollmentProfileStatus: types.StringValue(device.EnrollmentProfile.Status),
			LastAssignmentResult:    types.StringPointerValue(device.EnrollmentProfile.LastAssignmentResult),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
