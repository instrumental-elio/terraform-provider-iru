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

// ProjectJSON returns value limited to the fields that shape has, at any depth. Array
// elements beyond those of shape take the shape of its last one. A value that shape
// says nothing about, because it is of another kind or shape is an empty array, is
// returned whole.
func ProjectJSON(shape, value json.RawMessage) (json.RawMessage, error) {
	wanted, err := decodeNumbers(shape)
	if err != nil {
		return nil, err
	}
	actual, err := decodeNumbers(value)
	if err != nil {
		return nil, err
	}
	return canonicalJSON(project(wanted, actual))
}

func project(shape, value any) any {
	switch s := shape.(type) {
	case map[string]any:
		if v, ok := value.(map[string]any); ok {
			return projectObject(s, v)
		}
	case []any:
		if v, ok := value.([]any); ok && len(s) > 0 {
			return projectArray(s, v)
		}
	}
	return value
}

func projectObject(shape, value map[string]any) map[string]any {
	out := map[string]any{}
	for key, child := range shape {
		if actual, found := value[key]; found {
			out[key] = project(child, actual)
		}
	}
	return out
}

func projectArray(shape, value []any) []any {
	out := make([]any, len(value))
	for i := range value {
		out[i] = project(shape[min(i, len(shape)-1)], value[i])
	}
	return out
}

// MergeJSON lays overlay over base: objects merge by key, arrays of objects merge
// by position and every other overlay value wins. Each document must be an object
// or empty. An empty one adds nothing, and two of them give nil.
func MergeJSON(base, overlay json.RawMessage) (json.RawMessage, error) {
	var merged any
	for _, document := range []json.RawMessage{base, overlay} {
		if len(document) == 0 {
			continue
		}
		object, err := decodeObject(document)
		if err != nil {
			return nil, err
		}
		if merged == nil {
			merged = object
			continue
		}
		if merged, err = merge(merged, object, ""); err != nil {
			return nil, err
		}
	}
	if merged == nil {
		return nil, nil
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

// ReplacedNulls returns the paths that are null in base and have a value in overlay,
// in key order. They are written as those of SecretPaths.
func ReplacedNulls(base, overlay json.RawMessage) ([]string, error) {
	below, err := decodeObject(base)
	if err != nil {
		return nil, err
	}
	above, err := decodeObject(overlay)
	if err != nil {
		return nil, err
	}
	return replacedNulls(below, above, ""), nil
}

func replacedNulls(base, overlay any, path string) []string {
	var paths []string
	switch b := base.(type) {
	case nil:
		if overlay != nil {
			paths = append(paths, strings.TrimPrefix(path, "/"))
		}
	case map[string]any:
		object, _ := overlay.(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(b)) {
			paths = append(paths, replacedNulls(b[key], object[key], path+"/"+key)...)
		}
	case []any:
		array, _ := overlay.([]any)
		for i := range min(len(b), len(array)) {
			paths = append(paths, replacedNulls(b[i], array[i], path+"/"+strconv.Itoa(i))...)
		}
	}
	return paths
}

func allObjects(values []any) bool {
	return !slices.ContainsFunc(values, func(v any) bool {
		_, ok := v.(map[string]any)
		return !ok
	})
}

// decodeObject decodes data, which must hold a JSON object.
func decodeObject(data []byte) (map[string]any, error) {
	value, err := decodeNumbers(data)
	if err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("not a JSON object")
	}
	return object, nil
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
