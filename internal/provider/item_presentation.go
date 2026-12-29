package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// How scripts and apps appear in Self Service, in Liftoff and in the library.

const (
	duringLiftoff       = "during_liftoff"
	duringLiftoffHidden = "during_liftoff_hidden"
	afterLiftoff        = "after_liftoff"
	selfServiceOnly     = "self_service_only"
)

// itemPresentation is embedded in the models of the types that have these attributes.
type itemPresentation struct {
	SelfService types.Object `tfsdk:"self_service"`
	Liftoff     types.Object `tfsdk:"liftoff"`
	IconID      types.String `tfsdk:"icon_id"`
}

// selfService is self_service in Terraform and in the API.
type selfService struct {
	CategoryID        *string          `tfsdk:"category_id" json:"category_id"`
	IsRecommended     bool             `tfsdk:"is_recommended" json:"is_recommended"`
	DisplayName       *string          `tfsdk:"display_name" json:"display_name"`
	ShortDescription  *string          `tfsdk:"short_description" json:"short_description"`
	LongDescription   *longDescription `tfsdk:"long_description" json:"long_description"`
	IconID            *string          `tfsdk:"icon_id" json:"icon_id"`
	ActionButtonLabel *string          `tfsdk:"action_button_label" json:"action_button_label"`
	InformationLink   *informationLink `tfsdk:"information_link" json:"information_link"`
}

// UnmarshalJSON reads an empty text as none, because the configuration takes no empty text.
func (s *selfService) UnmarshalJSON(raw []byte) error {
	type plain selfService
	if err := json.Unmarshal(raw, (*plain)(s)); err != nil {
		return err
	}
	for _, text := range []**string{&s.DisplayName, &s.ShortDescription, &s.ActionButtonLabel} {
		emptyAsNull(text)
	}
	return nil
}

func emptyAsNull(text **string) {
	if *text != nil && **text == "" {
		*text = nil
	}
}

type longDescription struct {
	Text        string `tfsdk:"text" json:"text"`
	RequireRead bool   `tfsdk:"require_read" json:"require_read"`
}

type informationLink struct {
	Label string `tfsdk:"label" json:"label"`
	URL   string `tfsdk:"url" json:"url"`
}

// liftoff is liftoff in Terraform and in the API, which refuses even a null
// friendly_name with the modes other than during_liftoff.
type liftoff struct {
	Mode         string  `tfsdk:"mode" json:"mode"`
	FriendlyName *string `tfsdk:"friendly_name" json:"friendly_name,omitempty"`
}

// UnmarshalJSON reads an empty name as none, like that of selfService.
func (l *liftoff) UnmarshalJSON(raw []byte) error {
	type plain liftoff
	if err := json.Unmarshal(raw, (*plain)(l)); err != nil {
		return err
	}
	emptyAsNull(&l.FriendlyName)
	return nil
}

// isDefault reports whether l is what Iru answers for an item without settings.
func (l liftoff) isDefault() bool { return l.Mode == duringLiftoff && l.FriendlyName == nil }

func selfServiceAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:            true,
		MarkdownDescription: "How Self Service offers the item. Without it, the item is not in Self Service.",
		Attributes: map[string]schema.Attribute{
			"category_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the category, from the `iru_self_service_categories` data source.",
			},
			"is_recommended": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether the item is highlighted as recommended. Defaults to `false`.",
			},
			"display_name":      shortText(30, "Name shown instead of the name of the item"),
			"short_description": shortText(170, "Text shown under the name"),
			"long_description":  longDescriptionAttribute(),
			"icon_id": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "ID of an `iru_upload` with `file_type` `self_service_icon`, a PNG or JPEG. " +
					"Use one upload for each item. Without it, Self Service shows the icon of the item.",
			},
			"action_button_label": shortText(12, "Label of the button, such as `Install` or `Run`"),
			"information_link":    informationLinkAttribute(),
		},
	}
}

// shortText is an optional text of at most limit characters.
func shortText(limit int, description string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:            true,
		MarkdownDescription: fmt.Sprintf("%s, %d characters at most.", description, limit),
		Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, limit)},
	}
}

func longDescriptionAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:            true,
		MarkdownDescription: "Text on the page of the item.",
		Attributes: map[string]schema.Attribute{
			"text": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The text, 4000 characters at most.",
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 4000)},
			},
			"require_read": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether users must read the text first. Defaults to `false`.",
			},
		},
	}
}

func informationLinkAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:            true,
		MarkdownDescription: "Link to help or documentation on the page of the item.",
		Attributes: map[string]schema.Attribute{
			"label": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Text of the link, 32 characters at most.",
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 32)},
			},
			"url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Destination of the link. Iru refuses the scheme `javascript`.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
		},
	}
}

func liftoffAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional: true,
		MarkdownDescription: "What Liftoff does with the item while it sets up a device. Without it, the item is " +
			"installed or run during Liftoff and shown under its own name.",
		Validators: []validator.Object{friendlyNameOnlyWhenShown{}},
		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "`during_liftoff` installs or runs the item during Liftoff and shows it, " +
					"`during_liftoff_hidden` does so without showing it, and `after_liftoff` waits until Liftoff ends.",
				Validators: []validator.String{stringvalidator.OneOf(duringLiftoff, duringLiftoffHidden, afterLiftoff)},
			},
			"friendly_name": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Name shown in Liftoff instead of the name of the item, 255 characters at most. " +
					"Only with the mode `during_liftoff`.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 255)},
			},
		},
	}
}

func iconIDAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Optional: true,
		MarkdownDescription: "Icon of the item in the library: the ID of an `iru_upload` with `file_type` " +
			"`library_item_icon`, a PNG or JPEG. Use one upload for each item: Iru deletes the file when an item that " +
			"uses it is deleted or gets another icon. When the item is replaced, the next plan may therefore upload " +
			"it again.",
	}
}

func nestedTypes(attribute schema.SingleNestedAttribute) map[string]attr.Type {
	return attribute.GetType().(types.ObjectType).AttrTypes
}

func selfServiceToAPI(ctx context.Context, object types.Object) (json.RawMessage, diag.Diagnostics) {
	return nestedToAPI[selfService](ctx, object)
}

func selfServiceFromAPI(ctx context.Context, raw json.RawMessage) (types.Object, diag.Diagnostics) {
	return nestedFromAPI[selfService](ctx, raw, nestedTypes(selfServiceAttribute()))
}

// liftoffToAPI sends the default as null, which means the same to Iru.
func liftoffToAPI(ctx context.Context, object types.Object) (json.RawMessage, diag.Diagnostics) {
	raw, diags := nestedToAPI[liftoff](ctx, object)
	if diags.HasError() || !isDefaultLiftoff(raw) {
		return raw, diags
	}
	return json.RawMessage(jsonNull), diags
}

// liftoffFromAPI returns a null object for the default.
func liftoffFromAPI(ctx context.Context, raw json.RawMessage) (types.Object, diag.Diagnostics) {
	if isDefaultLiftoff(raw) {
		raw = nil
	}
	return nestedFromAPI[liftoff](ctx, raw, nestedTypes(liftoffAttribute()))
}

func isDefaultLiftoff(raw json.RawMessage) bool {
	var value liftoff
	return json.Unmarshal(raw, &value) == nil && value.isDefault()
}

// addTo sets the fields of p in in.
func (p *itemPresentation) addTo(ctx context.Context, in *client.LibraryItemInput) diag.Diagnostics {
	var diags, more diag.Diagnostics
	in.IconID = rawString(p.IconID)
	in.SelfService, diags = selfServiceToAPI(ctx, p.SelfService)
	in.Liftoff, more = liftoffToAPI(ctx, p.Liftoff)
	return append(diags, more...)
}

// loadPresentation returns the presentation of item, as Iru returned it.
func loadPresentation(ctx context.Context, item *client.LibraryItem) (itemPresentation, diag.Diagnostics) {
	var diags, more diag.Diagnostics
	p := itemPresentation{IconID: types.StringPointerValue(item.IconID)}
	p.SelfService, diags = selfServiceFromAPI(ctx, item.SelfService)
	p.Liftoff, more = liftoffFromAPI(ctx, item.Liftoff)
	return p, append(diags, more...)
}

// keepDefaultLiftoff keeps the default in prior, which Iru does not tell from none.
func (p *itemPresentation) keepDefaultLiftoff(prior itemPresentation) {
	mode, _ := prior.Liftoff.Attributes()["mode"].(types.String)
	name, _ := prior.Liftoff.Attributes()["friendly_name"].(types.String)
	if p.Liftoff.IsNull() && mode.ValueString() == duringLiftoff && name.IsNull() {
		p.Liftoff = prior.Liftoff
	}
}

// checkSelfServiceOnly refuses the value self_service_only of the attribute at mode when
// Self Service does not offer the item. It skips unknown values.
func (p *itemPresentation) checkSelfServiceOnly(mode path.Path, value types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	if value.ValueString() == selfServiceOnly && p.SelfService.IsNull() {
		diags.AddAttributeError(path.Root("self_service"), "Self Service required",
			fmt.Sprintf("Iru requires self_service when %s is self_service_only.", mode))
	}
	return diags
}

// friendlyNameOnlyWhenShown refuses friendly_name with a mode that does not show the item.
type friendlyNameOnlyWhenShown struct{}

func (friendlyNameOnlyWhenShown) Description(context.Context) string {
	return "friendly_name needs the mode during_liftoff."
}

func (v friendlyNameOnlyWhenShown) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (friendlyNameOnlyWhenShown) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	mode, _ := req.ConfigValue.Attributes()["mode"].(types.String)
	name, _ := req.ConfigValue.Attributes()["friendly_name"].(types.String)
	if isKnown(mode) && isKnown(name) && mode.ValueString() != duringLiftoff {
		resp.Diagnostics.AddAttributeError(req.Path.AtName("friendly_name"), "friendly_name without during_liftoff",
			fmt.Sprintf("The mode %q does not show the item, so it takes no friendly_name.", mode.ValueString()))
	}
}
