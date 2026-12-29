package client

import (
	"encoding/json"
	"maps"
	"math/big"
	"slices"
	"strconv"
)

// Comparison of JSON documents. Numbers are compared by value.

// EqualJSON reports whether a and b are the same JSON value, however it is written.
// Unlike FirstMismatch, it tells a null field from a missing one.
func EqualJSON(a, b json.RawMessage) bool {
	x, errX := decodeNumbers(a)
	y, errY := decodeNumbers(b)
	return errX == nil && errY == nil && equalValues(x, y)
}

func equalValues(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		return ok && maps.EqualFunc(x, y, equalValues)
	case []any:
		y, ok := b.([]any)
		return ok && slices.EqualFunc(x, y, equalValues)
	case json.Number:
		y, ok := b.(json.Number)
		return ok && equalNumber(x, y)
	default: // string, bool or null
		return a == b
	}
}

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
