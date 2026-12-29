package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// Comparison and rewriting of the JSON objects of library items. Numbers keep
// their text, and errors name paths, never values, which may be secrets.

// secretFields is the secret field of each type that has one. "*" stands for every
// element of an array.
var secretFields = map[string]string{
	"airplay_security":  "security/password",
	"laps":              "users/*/initial_password",
	"liftoff":           "exit_password",
	"login_window":      "auto_login/password",
	"passport":          "authentication/client_secret",
	"recovery_password": "password/value",
	"scep":              "shared/challenge",
	"sso_extension":     "platform_sso/registration_token",
}

var pointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")

// FirstMismatch returns the path of the first field of want that got does not
// have with the same value, or "" when got contains want. A null or an absent
// document in got equals a missing field. A difference of the whole value is "/".
func FirstMismatch(want, got json.RawMessage) (string, error) {
	wanted, err := decodeNumbers(want)
	if err != nil {
		return "", err
	}
	var actual any
	if len(got) > 0 {
		if actual, err = decodeNumbers(got); err != nil {
			return "", err
		}
	}
	path, found := mismatch(wanted, actual, "")
	if found && path == "" {
		return "/", nil
	}
	return path, nil
}

// mismatch walks want in key order and returns the path of the first difference.
func mismatch(want, got any, path string) (string, bool) {
	switch w := want.(type) {
	case map[string]any:
		return objectMismatch(w, got, path)
	case []any:
		return arrayMismatch(w, got, path)
	case json.Number:
		g, ok := got.(json.Number)
		return path, !ok || !equalNumber(w, g)
	default: // string, bool or null
		return path, want != got
	}
}

func objectMismatch(want map[string]any, got any, path string) (string, bool) {
	object, ok := got.(map[string]any)
	if !ok {
		return path, true
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if p, found := mismatch(want[key], object[key], path+"/"+pointerEscaper.Replace(key)); found {
			return p, true
		}
	}
	return "", false
}

func arrayMismatch(want []any, got any, path string) (string, bool) {
	array, ok := got.([]any)
	if !ok || len(array) != len(want) {
		return path, true
	}
	for i := range want {
		if p, found := mismatch(want[i], array[i], path+"/"+strconv.Itoa(i)); found {
			return p, true
		}
	}
	return "", false
}

// equalNumber compares by value and without rounding.
func equalNumber(a, b json.Number) bool {
	x, okX := new(big.Rat).SetString(a.String())
	y, okY := new(big.Rat).SetString(b.String())
	if !okX || !okY { // an exponent too large to expand
		return a == b
	}
	return x.Cmp(y) == 0
}

// MergeJSON lays overlay over base: objects merge by key, arrays of objects merge
// by position and every other overlay value wins. An empty document adds nothing.
func MergeJSON(base, overlay json.RawMessage) (json.RawMessage, error) {
	if len(base) == 0 {
		base, overlay = overlay, nil
	}
	merged, err := decodeNumbers(base)
	if err != nil {
		return nil, err
	}
	if len(overlay) > 0 {
		over, err := decodeNumbers(overlay)
		if err != nil {
			return nil, err
		}
		if merged, err = merge(merged, over, ""); err != nil {
			return nil, err
		}
	}
	return canonicalJSON(merged)
}

func merge(base, overlay any, path string) (any, error) {
	switch o := overlay.(type) {
	case map[string]any:
		if b, ok := base.(map[string]any); ok {
			return mergeObjects(b, o, path)
		}
	case []any:
		if b, ok := base.([]any); ok && allObjects(b) && allObjects(o) {
			return mergeArrays(b, o, path)
		}
	}
	return overlay, nil
}

func mergeObjects(base, overlay map[string]any, path string) (any, error) {
	out := maps.Clone(base)
	for key, value := range overlay {
		if old, found := base[key]; found {
			merged, err := merge(old, value, path+"/"+pointerEscaper.Replace(key))
			if err != nil {
				return nil, err
			}
			value = merged
		}
		out[key] = value
	}
	return out, nil
}

func mergeArrays(base, overlay []any, path string) (any, error) {
	if len(base) != len(overlay) {
		return nil, fmt.Errorf("cannot merge the arrays at %s: they have %d and %d elements",
			path, len(base), len(overlay))
	}
	out := make([]any, len(base))
	for i := range base {
		merged, err := merge(base[i], overlay[i], path+"/"+strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		out[i] = merged
	}
	return out, nil
}

func allObjects(values []any) bool {
	return !slices.ContainsFunc(values, func(v any) bool {
		_, ok := v.(map[string]any)
		return !ok
	})
}

// StripReadOnly removes what the API returns but does not accept: the boolean
// <field>_set that stands for each secret, and the channels of custom settings.
func StripReadOnly(itemType string, configuration json.RawMessage) (json.RawMessage, error) {
	value, err := decodeNumbers(configuration)
	if err != nil {
		return nil, err
	}
	if object, ok := value.(map[string]any); ok && itemType == "custom_settings" {
		delete(object, "channels")
	}
	stripSetFlags(value)
	return canonicalJSON(value)
}

func stripSetFlags(value any) {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if _, flag := child.(bool); flag && strings.HasSuffix(key, "_set") {
				delete(v, key)
				continue
			}
			stripSetFlags(child)
		}
	case []any:
		for _, child := range v {
			stripSetFlags(child)
		}
	}
}

// SecretPaths returns the secret fields present in configuration.
func SecretPaths(itemType string, configuration json.RawMessage) ([]string, error) {
	value, err := decodeNumbers(configuration)
	if err != nil {
		return nil, err
	}
	field, found := secretFields[itemType]
	if !found {
		return nil, nil
	}
	return presentPaths(value, strings.Split(field, "/"), ""), nil
}

// presentPaths returns the paths under value that match the segments.
func presentPaths(value any, segments []string, path string) []string {
	if len(segments) == 0 {
		return []string{strings.TrimPrefix(path, "/")}
	}
	var found []string
	switch v := value.(type) {
	case map[string]any:
		if child, ok := v[segments[0]]; ok {
			found = presentPaths(child, segments[1:], path+"/"+segments[0])
		}
	case []any:
		if segments[0] == "*" {
			for i, child := range v {
				found = append(found, presentPaths(child, segments[1:], path+"/"+strconv.Itoa(i))...)
			}
		}
	}
	return found
}

// decodeNumbers decodes the single JSON value in data, keeping the text of numbers.
func decodeNumbers(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	// The decoder's own errors quote the input, so they are not passed on.
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("not a valid JSON value")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected content after the JSON value")
	}
	return value, nil
}
