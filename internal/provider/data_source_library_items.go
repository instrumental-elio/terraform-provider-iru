package provider

import (
	"context"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &libraryItemsDataSource{}
	_ datasource.DataSourceWithConfigure = &libraryItemsDataSource{}
)

func NewLibraryItemsDataSource() datasource.DataSource { return &libraryItemsDataSource{} }

type libraryItemsDataSource struct{ client *client.Client }

type libraryItemsModel struct {
	Type    types.String              `tfsdk:"type"`
	Name    types.String              `tfsdk:"name"`
	Results []libraryItemSummaryModel `tfsdk:"results"`
}

type libraryItemSummaryModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Type       types.String `tfsdk:"type"`
	IsActive   types.Bool   `tfsdk:"is_active"`
	Manageable types.Bool   `tfsdk:"manageable"`
}

func (d *libraryItemsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_library_items"
}

func (d *libraryItemsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up library items of every type, optionally filtered by type and name. Use the " +
			"returned `id` in blueprint assignments and assignment maps. It includes the types that " +
			"`iru_library_item` cannot manage.\n\n" +
			"This data source uses Iru API v2, which Iru labels Preview, so it may change.",
		Attributes: map[string]schema.Attribute{
			"type": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "If set, only items of this type are returned, as named by the Iru API, such " +
					"as `auto_app`.",
			},
			"name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "If set, only items whose name exactly matches are returned.",
			},
			"results": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matching library items.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{Computed: true, MarkdownDescription: "Library item ID."},
						"name": schema.StringAttribute{Computed: true,
							MarkdownDescription: "Item name. For a catalog item, the name that the catalog sets."},
						"type":      schema.StringAttribute{Computed: true, MarkdownDescription: "Item type."},
						"is_active": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the item is active."},
						"manageable": schema.BoolAttribute{Computed: true,
							MarkdownDescription: "Whether the Iru API returns the configuration of the item. If false, " +
								"`iru_library_item` cannot manage it, for example because its type has its own resource " +
								"or only the Iru console manages it. True does not promise that it can: custom apps, " +
								"profiles and scripts have their own resources, and no resource takes " +
								"`windows_custom_script`."},
					},
				},
			},
		},
	}
}

func (d *libraryItemsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureClient(req.ProviderData, &resp.Diagnostics); c != nil {
		d.client = c
	}
}

func (d *libraryItemsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config libraryItemsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	items, err := d.client.ListLibraryItems(ctx, config.Type.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading library items", err.Error())
		return
	}
	config.Results = make([]libraryItemSummaryModel, 0, len(items))
	name := config.Name.ValueString()
	for _, item := range items {
		if name != "" && item.Name != name {
			continue
		}
		config.Results = append(config.Results, libraryItemSummaryModel{
			ID:         types.StringValue(item.ID),
			Name:       types.StringValue(item.Name),
			Type:       types.StringValue(item.Type),
			IsActive:   types.BoolValue(item.IsActive),
			Manageable: types.BoolValue(item.Manageable()),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
