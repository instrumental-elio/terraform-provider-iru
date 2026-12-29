package provider

import (
	"encoding/base64"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// minTokenPart is the length from which a word of an error counts as a part of the token.
// A shorter one may be an ordinary word that is in the token by chance.
const minTokenPart = 16

// hideServerToken returns the message of err without token, which the API may quote whole
// or in part, in base64 or decoded. The rest stays, because it has the reason of Apple.
func hideServerToken(err error, token types.String) string {
	message := err.Error()
	if token.ValueString() == "" {
		return message
	}
	forms := []string{token.ValueString()}
	if decoded, err := base64.StdEncoding.DecodeString(token.ValueString()); err == nil && len(decoded) > 0 {
		forms = append(forms, string(decoded))
	}
	return redactValues(message, slices.Concat(forms, quotedParts(message, forms)))
}

// quotedParts returns the words of message, with and without its JSON escapes, that are a
// part of one of forms. The decoded token is a text with lines of base64.
func quotedParts(message string, forms []string) []string {
	var parts []string
	plain := asWritten(message)
	for range maxEscapes + 1 {
		for _, word := range strings.FieldsFunc(string(plain.text), notBase64) {
			isPart := func(form string) bool { return strings.Contains(form, word) }
			if len(word) >= minTokenPart && slices.ContainsFunc(forms, isPart) {
				parts = append(parts, word)
			}
		}
		plain = plain.unescape()
	}
	return parts
}

func notBase64(char rune) bool {
	return !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/=", char)
}
