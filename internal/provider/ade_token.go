package provider

import (
	"encoding/base64"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// tokenPart is the length from which text that is also in the token counts as a part of
// it. Shorter text may be in the token by chance.
const tokenPart = 16

// isBase64File reports whether token is a file in standard base64 with padding. Line breaks
// in it do not matter. An empty token passes, because its length is checked elsewhere.
func isBase64File(token string) bool {
	decoded, err := base64.StdEncoding.DecodeString(token)
	return err == nil && (len(decoded) > 0 || token == "")
}

// hideServerToken returns the message of err without token, in base64 or decoded, which
// the API may quote whole or cut off. Every part of tokenPart bytes or more is hidden. A
// shorter part stays visible, and so does the rest, because it has the reason of Apple.
func hideServerToken(err error, token types.String) string {
	forms := []string{token.ValueString()}
	if decoded, err := base64.StdEncoding.DecodeString(token.ValueString()); err == nil {
		forms = append(forms, string(decoded))
	}
	parts, short := indexParts(forms)
	return redactMarked(err.Error(), func(plain unescaped, hidden []bool) {
		for _, form := range short {
			plain.hide(form, hidden)
		}
		for i := 0; i+tokenPart <= len(plain.text); i++ {
			if parts[string(plain.text[i:i+tokenPart])] {
				plain.mark(i, i+tokenPart, hidden)
			}
		}
	})
}

// indexParts returns every part of tokenPart bytes of forms, so that a search takes time
// linear in the text, and the forms that are too short to have one.
func indexParts(forms []string) (parts map[string]bool, short []string) {
	parts = map[string]bool{}
	for _, form := range forms {
		if form != "" && len(form) < tokenPart {
			short = append(short, form)
		}
		for i := 0; i+tokenPart <= len(form); i++ {
			parts[form[i:i+tokenPart]] = true
		}
	}
	return parts, short
}
