package provider

import (
	"context"
	"fmt"
	"iter"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// List resources back `terraform query`: each lists the existing objects of one
// managed resource type so they can be imported in bulk, with generated config.

var (
	_ list.ListResource              = &iruListResource{}
	_ list.ListResourceWithConfigure = &iruListResource{}
)

// listEntry is one listed object: its display name, its identity model, and a
// loader for its full resource model, called only when Terraform asks for it.
type listEntry struct {
	displayName string
	identity    any
	load        func(ctx context.Context) (any, error)
}

type iruListResource struct {
	client *client.Client
	// typeName is the managed resource name without the provider prefix.
	typeName string
	// filterAttr is the optional config attribute that narrows the listing.
	filterAttr string
	filterDesc string
	// note is optional and ends the description.
	note    string
	entries func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error)
}

func (r *iruListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.typeName
}

func (r *iruListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	description := fmt.Sprintf("Lists existing `iru_%s` objects for `terraform query`.", r.typeName)
	if r.note != "" {
		description += " " + r.note
	}
	resp.Schema = listschema.Schema{
		MarkdownDescription: description,
		Attributes: map[string]listschema.Attribute{
			r.filterAttr: listschema.StringAttribute{
				Optional:            true,
				MarkdownDescription: r.filterDesc,
			},
		},
	}
}

func (r *iruListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T.", req.ProviderData))
		return
	}
	r.client = c
}

func (r *iruListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var filter types.String
	if diags := req.Config.GetAttribute(ctx, path.Root(r.filterAttr), &filter); diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}
	entries, err := r.entries(ctx, r.client, filter.ValueString())
	if err != nil {
		var diags diag.Diagnostics
		diags.AddError(fmt.Sprintf("Error listing iru_%s", r.typeName), err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}
	stream.Results = r.results(ctx, req, entries)
}

func nameFilterDesc(kind string) string {
	return fmt.Sprintf("Only list %s with exactly this name.", kind)
}

// byID builds entries for a resource identified by a single id, keeping the
// items whose name matches filter when one is set.
func byID[T any](items []T, filter string, name, id func(T) string, load func(ctx context.Context, id string) (any, error)) []listEntry {
	var out []listEntry
	for _, it := range items {
		if filter != "" && name(it) != filter {
			continue
		}
		itemID := id(it)
		out = append(out, listEntry{
			displayName: name(it),
			identity:    idIdentityModel{ID: types.StringValue(itemID)},
			load:        func(ctx context.Context) (any, error) { return load(ctx, itemID) },
		})
	}
	return out
}

// results turns entries into results until an error, or until the limit. Terraform
// reads nothing after the last result it wants, so that one carries the warning.
func (r *iruListResource) results(ctx context.Context, req list.ListRequest, entries []listEntry) iter.Seq[list.ListResult] {
	return func(push func(list.ListResult) bool) {
		var listed int64
		for i, entry := range entries {
			result := r.result(ctx, req, entry)
			if result.Identity != nil {
				listed++
			}
			full := req.Limit > 0 && listed >= req.Limit
			if left := len(entries) - i - 1; full && left > 0 {
				result.Diagnostics.AddWarning(fmt.Sprintf("Not every iru_%s was listed", r.typeName),
					fmt.Sprintf("The list stopped at its limit of %d results, and objects not listed: %d. "+
						"Set a higher limit in the list block to get them all.", req.Limit, left))
			}
			if !push(result) || full || result.Diagnostics.HasError() {
				return
			}
		}
	}
}

// result returns entry as a result. An object that cannot be read, such as one deleted
// since the listing, gives only a warning, so that the others are still listed.
func (r *iruListResource) result(ctx context.Context, req list.ListRequest, entry listEntry) list.ListResult {
	result := req.NewListResult(ctx)
	result.DisplayName = entry.displayName
	result.Diagnostics.Append(result.Identity.Set(ctx, entry.identity)...)
	if !req.IncludeResource {
		return result
	}
	model, err := entry.load(ctx)
	if err == nil {
		result.Diagnostics.Append(result.Resource.Set(ctx, model)...)
		return result
	}
	object := fmt.Sprintf("iru_%s %q", r.typeName, entry.displayName)
	if client.AffectsEveryRequest(err) {
		result.Diagnostics.AddError("Error reading "+object, err.Error())
		return result
	}
	return list.ListResult{Diagnostics: diag.Diagnostics{
		diag.NewWarningDiagnostic("Left out "+object, "It could not be read: "+err.Error()),
	}}
}
