package provider

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// There is no import, because Iru does not return the local path, and no list
// resource, because the API cannot list uploads.
var (
	_ resource.Resource               = &uploadResource{}
	_ resource.ResourceWithConfigure  = &uploadResource{}
	_ resource.ResourceWithIdentity   = &uploadResource{}
	_ resource.ResourceWithModifyPlan = &uploadResource{}
)

func NewUploadResource() resource.Resource { return &uploadResource{} }

type uploadResource struct {
	client *client.Client
}

type uploadModel struct {
	ID           types.String `tfsdk:"id"`
	FileType     types.String `tfsdk:"file_type"`
	Source       types.String `tfsdk:"source"`
	SourceSHA256 types.String `tfsdk:"source_sha256"`
	Filename     types.String `tfsdk:"filename"`
}

func (r *uploadResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_upload"
}

func (r *uploadResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Uploads a file, such as an installer, an icon or an image, so that " +
			"another resource can name it by `id` (Iru API v2, Preview). Files up to 5 GB; Linux " +
			"packages are not supported. The file at `source` must be readable at every plan.\n\n" +
			"Use one `iru_upload` for each item and each attribute that takes an `id`, even for the " +
			"same file. Iru reports a single library item for each upload, and whether items can share " +
			"one is not confirmed.\n\n" +
			"~> **Destroy only forgets the upload.** The API cannot delete one, and Iru may keep a file " +
			"that no item uses any more, so destroy does not remove a sensitive file from Iru.\n\n" +
			"An upload that Iru no longer has is uploaded again by the next apply. So is a detached " +
			"`library_item_icon`, because Iru deletes that file when the icon is replaced or its item is " +
			"deleted. For another detached upload whose file is gone, use `terraform apply -replace`.\n\n" +
			"There is no import: an imported item keeps the literal ID of its file.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ID of the upload.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"file_type": schema.StringAttribute{
				Required:      true,
				PlanModifiers: replace,
				MarkdownDescription: "What the file is. The attribute that takes the `id` says which " +
					"value it accepts. Known values: `bookmark_icon`, `custom_app_installer`, " +
					"`custom_printer_package`, `custom_printer_ppd`, `library_item_icon`, " +
					"`liftoff_image`, `passport_background`, `passport_google_idp_cert`, " +
					"`passport_logo`, `passport_policy_banner`, `self_service_branding_dark_logo`, " +
					"`self_service_branding_logo`, `self_service_icon`, `wallpaper_image`, " +
					"`webclip_icon`, `windows_custom_script`.",
			},
			"source": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Local path to the file. Another path to the same content " +
					"uploads nothing.",
			},
			"source_sha256": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "SHA256 of the file at `source`, computed at plan time. A change " +
					"replaces the upload.",
			},
			"filename": schema.StringAttribute{
				Optional:      true,
				PlanModifiers: replace,
				MarkdownDescription: "Name the file has in Iru. Defaults to the base name of `source`. " +
					"The name is fixed at upload, so renaming the file later does not change it there.",
			},
		},
	}
}

func (r *uploadResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data",
			fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

// ModifyPlan hashes the file at source, so that changed content shows in the plan as
// a replacement. An unknown source may bring other content, so it replaces too.
func (r *uploadResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy
	}
	var source types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("source"), &source)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sum := types.StringUnknown()
	if !source.IsUnknown() {
		hash, err := fileSHA256(source.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("source"), "Cannot read source file", err.Error())
			return
		}
		sum = types.StringValue(hash)
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("source_sha256"), sum)...)
	if req.State.Raw.IsNull() {
		return // create
	}
	var prior types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("source_sha256"), &prior)...)
	if !sum.Equal(prior) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("source_sha256"))
	}
}

func (r *uploadResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan uploadModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !checkSourceUnchanged(plan.Source, plan.SourceSHA256, &resp.Diagnostics) {
		return
	}
	filename := plan.Filename.ValueString()
	if plan.Filename.IsNull() {
		filename = filepath.Base(plan.Source.ValueString())
	}
	out, err := r.client.CreateUpload(ctx, plan.FileType.ValueString(), filename, plan.Source.ValueString())
	// An upload with an ID is saved even on failure, and Terraform taints it.
	if out != nil {
		plan.ID = types.StringValue(out.ID)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error uploading file", err.Error())
		return
	}
	checkUploadedHash(out, plan.SourceSHA256.ValueString(), &resp.Diagnostics)
}

// checkUploadedHash fails when Iru has other bytes than the plan showed. Iru does
// not give a SHA256 for every file.
func checkUploadedHash(upload *client.Upload, planned string, diags *diag.Diagnostics) {
	if upload.SHA256 == nil || strings.EqualFold(*upload.SHA256, planned) {
		return
	}
	diags.AddAttributeError(path.Root("source"), "Source file changed while it was uploaded",
		fmt.Sprintf("Upload %s has SHA256 %s, the plan expected %s. Apply again to replace it.",
			upload.ID, *upload.SHA256, planned))
}

// Read only checks that Iru still has the file: nothing in an upload can change.
func (r *uploadResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state uploadModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Set first: the framework wants an identity even when the resource is gone.
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, state.ID)...)
	upload, err := r.client.GetUpload(ctx, state.ID.ValueString())
	switch {
	case client.IsNotFound(err):
		resp.State.RemoveResource(ctx)
	case err != nil:
		resp.Diagnostics.AddError("Error reading upload", err.Error())
	// Iru deletes the file of an icon once the icon is replaced or its item deleted.
	case upload.State == "detached" && state.FileType.ValueString() == "library_item_icon":
		resp.State.RemoveResource(ctx)
	}
}

// Update runs only when source names the same content at another path.
func (r *uploadResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan uploadModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(setIDIdentity(ctx, resp.Identity, plan.ID)...)
}

// Delete sends nothing: the API cannot delete an upload.
func (r *uploadResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {}

func (r *uploadResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}
