package provider

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

const redacted = "(sensitive)"

// maxEscapes is how many times over a secret may be JSON-escaped and still be found:
// a raw error body escapes it once, and a JSON document quoted inside it twice.
const maxEscapes = 2

// shortEscapes are the characters that follow a backslash, and what they stand for.
var shortEscapes = map[byte]rune{
	'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t', '"': '"', '\'': '\'', '/': '/', '\\': '\\',
}

// redactSecrets replaces each string value of secrets, a JSON document, in text. An
// API error may quote what was sent, as it is or escaped inside a JSON body.
func redactSecrets(text string, secrets types.String) string {
	var document any
	if secrets.IsNull() || json.Unmarshal([]byte(secrets.ValueString()), &document) != nil {
		return text
	}
	return redactValues(text, stringValues(document))
}

// redactValues is redactSecrets for values, none of which may be empty.
func redactValues(text string, values []string) string {
	return redactMarked(text, func(plain unescaped, hidden []bool) {
		for _, value := range values {
			plain.hide(value, hidden)
		}
	})
}

// redactMarked replaces the bytes of text that mark sets in hidden. mark gets text as it
// is, and then without each level of escapes.
func redactMarked(text string, mark func(plain unescaped, hidden []bool)) string {
	hidden := make([]bool, len(text)) // the bytes of text that belong to a secret
	plain := unescaped{text: []byte(text), source: make([]int, len(text)+1)}
	for i := range plain.source {
		plain.source[i] = i
	}
	for range maxEscapes + 1 {
		mark(plain, hidden)
		plain = plain.unescape()
	}
	return replaceHidden(text, hidden)
}

// stringValues returns every string in value that is not empty.
func stringValues(value any) []string {
	var out []string
	switch v := value.(type) {
	case string:
		if v != "" {
			out = append(out, v)
		}
	case []any:
		for _, child := range v {
			out = append(out, stringValues(child)...)
		}
	case map[string]any:
		for _, child := range v {
			out = append(out, stringValues(child)...)
		}
	}
	return out
}

// replaceHidden writes one marker for each run of hidden bytes, so a secret that
// contains or overlaps another leaves nothing behind.
func replaceHidden(text string, hidden []bool) string {
	var out strings.Builder
	for i := range len(text) {
		switch {
		case !hidden[i]:
			out.WriteByte(text[i])
		case i == 0 || !hidden[i-1]:
			out.WriteString(redacted)
		}
	}
	return out.String()
}

// unescaped is a text without its JSON escapes. source holds the position in the
// original text of each byte, and of the end.
type unescaped struct {
	text   []byte
	source []int
}

// hide marks where value is in the original text.
func (u unescaped) hide(value string, hidden []bool) {
	for from := 0; ; from++ {
		i := bytes.Index(u.text[from:], []byte(value))
		if i < 0 {
			return
		}
		from += i
		u.mark(from, from+len(value), hidden)
	}
}

// mark hides, in the original text, the bytes of u from start up to end.
func (u unescaped) mark(start, end int, hidden []bool) {
	for position := u.source[start]; position < u.source[end]; position++ {
		hidden[position] = true
	}
}

// unescape removes one level of escapes. What is not an escape stays as it is.
func (u unescaped) unescape() unescaped {
	var out unescaped
	for i := 0; i < len(u.text); {
		decoded, size := u.text[i:i+1], 1
		if char, length := decodeEscape(u.text[i:]); length > 0 {
			decoded, size = utf8.AppendRune(nil, char), length
		}
		for range decoded {
			out.source = append(out.source, u.source[i])
		}
		out.text = append(out.text, decoded...)
		i += size
	}
	out.source = append(out.source, u.source[len(u.text)])
	return out
}

// decodeEscape returns the character of the escape that text starts with and the
// length of the escape, or a length of 0 if it starts with none.
func decodeEscape(text []byte) (char rune, length int) {
	if len(text) < 2 || text[0] != '\\' {
		return 0, 0
	}
	if char, ok := shortEscapes[text[1]]; ok {
		return char, 2
	}
	first, ok := hexEscape(text)
	if !ok {
		return 0, 0
	}
	if second, ok := hexEscape(text[6:]); ok && utf16.IsSurrogate(first) {
		if pair := utf16.DecodeRune(first, second); pair != utf8.RuneError {
			return pair, 12
		}
	}
	return first, 6
}

// hexEscape decodes the \uXXXX that text starts with.
func hexEscape(text []byte) (rune, bool) {
	if len(text) < 6 || text[0] != '\\' || text[1] != 'u' {
		return 0, false
	}
	unit, err := strconv.ParseUint(string(text[2:6]), 16, 16)
	return rune(unit), err == nil
}
