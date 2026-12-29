package client

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The fields of a library item configuration that are secret or read-only.

// secretFields lists the secret fields of each type that has any, in the order in
// which SecretPaths reports them. "*" stands for every element of an array.
var secretFields = map[string][]string{
	"airplay_security": {"security/password"},
	"ethernet": {
		"authentication/credentials/password",
		"identity_certificate/password",
		"identity_certificate/challenge",
		"identity_certificate/certificate_data",
		"proxy/password",
	},
	"laps":              {"users/*/initial_password"},
	"liftoff":           {"exit_password"},
	"login_window":      {"auto_login/password"},
	"passport":          {"authentication/client_secret"},
	"recovery_password": {"password/value", "legacy_passwords"},
	"scep":              {"shared/challenge"},
	"sso_extension":     {"platform_sso/registration_token"},
}

// StripReadOnly removes what must not be kept from a response: the boolean
// <field>_set that stands for a secret, every secret of the type, which some
// responses carry, and the channels of custom settings.
func StripReadOnly(itemType string, configuration json.RawMessage) (json.RawMessage, error) {
	value, err := decodeNumbers(configuration)
	if err != nil {
		return nil, err
	}
	if object, ok := value.(map[string]any); ok && itemType == "custom_settings" {
		delete(object, "channels")
	}
	stripSetFlags(value)
	for _, field := range secretFields[itemType] {
		visitFields(value, strings.Split(field, "/"), "", func(object map[string]any, key, _ string) {
			delete(object, key)
		})
	}
	return canonicalJSON(value)
}

// stripSetFlags goes by name and kind alone, so a boolean *_set inside free-form
// data, such as a custom_settings declaration payload, is removed too.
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

// SecretPaths returns the secret fields that configuration gives a value other
// than null, in the order of secretFields and then of array position. A path is
// keys and array positions joined by "/", with no leading slash, as in
// users/1/initial_password. FirstMismatch differs: its paths are JSON Pointers,
// which start with "/" and escape "~" and "/" in keys.
func SecretPaths(itemType string, configuration json.RawMessage) ([]string, error) {
	value, err := decodeNumbers(configuration)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, field := range secretFields[itemType] {
		visitFields(value, strings.Split(field, "/"), "", func(object map[string]any, key, path string) {
			if object[key] != nil {
				paths = append(paths, path)
			}
		})
	}
	return paths, nil
}

// visitFields calls visit for each field under value that matches the segments,
// with the object that holds it.
func visitFields(value any, segments []string, path string, visit func(object map[string]any, key, path string)) {
	segment, rest := segments[0], segments[1:]
	switch v := value.(type) {
	case map[string]any:
		child, found := v[segment]
		if !found {
			return
		}
		childPath := strings.TrimPrefix(path+"/"+segment, "/")
		if len(rest) == 0 {
			visit(v, segment, childPath)
			return
		}
		visitFields(child, rest, childPath, visit)
	case []any:
		if segment != "*" {
			return
		}
		for i, child := range v {
			visitFields(child, rest, path+"/"+strconv.Itoa(i), visit)
		}
	}
}

// SecretFields returns the paths of the secret fields of itemType, written as those of
// SecretPaths, with "*" for every element of an array.
func SecretFields(itemType string) []string { return slices.Clone(secretFields[itemType]) }

// TypesWithSecrets returns the item types that have secret fields, sorted.
func TypesWithSecrets() []string { return slices.Sorted(maps.Keys(secretFields)) }
