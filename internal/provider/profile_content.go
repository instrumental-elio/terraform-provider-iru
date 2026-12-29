package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"golang.org/x/text/unicode/norm"
)

// profileContent is the file of a profile, in one of two forms. The other one is null.
type profileContent struct {
	Mobileconfig       types.String `tfsdk:"mobileconfig"`
	MobileconfigBase64 types.String `tfsdk:"mobileconfig_base64"`
}

// newProfileContent returns content as text if Terraform keeps its bytes in a string, and
// in base64 otherwise. Terraform holds strings in UTF-8 and normalizes them to NFC.
func newProfileContent(content []byte) profileContent {
	if utf8.Valid(content) && norm.NFC.IsNormal(content) {
		return profileContent{Mobileconfig: types.StringValue(string(content))}
	}
	return base64Content(content)
}

func base64Content(content []byte) profileContent {
	return profileContent{MobileconfigBase64: types.StringValue(base64.StdEncoding.EncodeToString(content))}
}

// bytes returns the file. The error of invalid base64 does not quote it.
func (c *profileContent) bytes() ([]byte, error) {
	if c.MobileconfigBase64.IsNull() {
		return []byte(c.Mobileconfig.ValueString()), nil
	}
	return base64.StdEncoding.DecodeString(c.MobileconfigBase64.ValueString())
}

// keepForm writes c in base64 if prior is, and exactly as prior if the file is the same.
func (c *profileContent) keepForm(prior profileContent) {
	if prior.MobileconfigBase64.IsNull() {
		return
	}
	current, errCurrent := c.bytes()
	before, errBefore := prior.bytes()
	switch {
	case errCurrent != nil:
	case errBefore == nil && bytes.Equal(current, before):
		*c = prior
	default:
		*c = base64Content(current)
	}
}

// spellings returns the file as it is written and as Iru gets it and may quote it.
func (c *profileContent) spellings() []types.String {
	spellings := []types.String{c.Mobileconfig, c.MobileconfigBase64}
	content, err := c.bytes()
	if err != nil {
		return spellings
	}
	return append(spellings,
		base64Content(content).MobileconfigBase64,
		types.StringValue(string(content)),
		// A JSON decoder replaces each byte that is not UTF-8.
		types.StringValue(string([]rune(string(content)))))
}

// base64File accepts the base64 of a file that is not empty. Its error never shows it.
type base64File struct{}

func (base64File) Description(context.Context) string {
	return "The value must be the base64 of a file, as from filebase64()."
}

func (v base64File) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v base64File) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !isKnown(req.ConfigValue) {
		return
	}
	content, err := base64.StdEncoding.DecodeString(req.ConfigValue.ValueString())
	if err != nil || len(content) == 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid base64", v.Description(ctx))
	}
}
