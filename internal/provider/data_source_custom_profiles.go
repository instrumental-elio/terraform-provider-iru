package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &customProfilesDataSource{}
	_ datasource.DataSourceWithConfigure = &customProfilesDataSource{}
)

func NewCustomProfilesDataSource() datasource.DataSource {
	return &customProfilesDataSource{}
}

type customProfilesDataSource struct {
	client *client.Client
}

type customProfilesModel struct {
	Name    types.String                `tfsdk:"name"`
	Results []customProfileSummaryModel `tfsdk:"results"`
}

type customProfileSummaryModel struct {
	ID                      types.String `tfsdk:"id"`
	Name                    types.String `tfsdk:"name"`
	PayloadIdentifier       types.String `tfsdk:"payload_identifier"`
	InstallOnDeviceFamilies types.Set    `tfsdk:"install_on_device_families"`
	IsActive                types.Bool   `tfsdk:"is_active"`
}

func (d *customProfilesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_profiles"
}

func (d *customProfilesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up Iru custom profiles, optionally filtered by name. Use the returned `id` for `library_item_id` on assignments.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "If set, only custom profiles whose name exactly matches are returned.",
			},
			"results": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matching custom profiles.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                         schema.StringAttribute{Computed: true, MarkdownDescription: "Library item ID."},
						"name":                       schema.StringAttribute{Computed: true, MarkdownDescription: "Profile name."},
						"payload_identifier":         schema.StringAttribute{Computed: true, MarkdownDescription: "Payload identifier of the profile on devices. Null when Iru has not derived it."},
						"install_on_device_families": schema.SetAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Device families that get the profile."},
						"is_active":                  schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the profile is active."},
					},
				},
			},
		},
	}
}

func (d *customProfilesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data",
			fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	d.client = c
}

func (d *customProfilesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config customProfilesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	items, err := d.client.ListLibraryItems(ctx, customProfileItem)
	if err != nil {
		resp.Diagnostics.AddError("Error reading custom profiles", hideBodies[customProfileModel](err))
		return
	}

	filter := config.Name.ValueString()
	config.Results = make([]customProfileSummaryModel, 0, len(items))
	for _, item := range items {
		if filter != "" && item.Name != filter {
			continue
		}
		summary, diags := summarizeCustomProfile(&item)
		resp.Diagnostics.Append(diags...)
		config.Results = append(config.Results, summary)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func summarizeCustomProfile(item *client.LibraryItem) (customProfileSummaryModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	var configuration struct {
		PayloadIdentifier *string `json:"payload_identifier"`
	}
	if item.Manageable() {
		if err := json.Unmarshal(item.Configuration, &configuration); err != nil {
			diags.AddError(unexpectedResponse, err.Error())
		}
	}
	return customProfileSummaryModel{
		ID:                      types.StringValue(item.ID),
		Name:                    types.StringValue(item.Name),
		PayloadIdentifier:       types.StringPointerValue(configuration.PayloadIdentifier),
		InstallOnDeviceFamilies: stringSet(item.InstallOnDeviceFamilies),
		IsActive:                types.BoolValue(item.IsActive),
	}, diags
}
