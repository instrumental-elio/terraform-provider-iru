package client

import (
	"slices"
	"testing"
)

// branch wraps the fields of one conditional node in a block list.
func branch(fields string) string { return `[{"conditional_nodes":[{` + fields + `}]}]` }

func value(v string) string { return branch(`"conditions":{"value":` + v + `}`) }

const two = `[{"conditional_nodes":[{"library_item_ids":["a"]},{"library_item_ids":["b"]}]}]`
const swapped = `[{"conditional_nodes":[{"library_item_ids":["b"]},{"library_item_ids":["a"]}]}]`

var equalBlocksCases = []struct {
	name, a, b string
	equal      bool
}{
	{"item order", branch(`"library_item_ids":["a","b"]`), branch(`"library_item_ids":["b","a"]`), true},
	{"value array order", value(`["a","b"]`), value(`["b","a"]`), true},
	{"value object key order", value(`{"a":1,"b":2}`), value(`{"b":2,"a":1}`), true},
	{"block id left out", `[{"id":"x"}]`, `[{}]`, true},
	{"branch id left out", branch(`"id":"x"`), branch(``), true},
	{"else id left out", `[{"else_node":{"id":"x"}}]`, `[{"else_node":{}}]`, true},
	{"items missing or empty", branch(`"library_item_ids":[]`), branch(``), true},
	{"nested_block missing or null", branch(`"nested_block":null`), branch(``), true},
	{"else missing or null", `[{"else_node":null}]`, `[{}]`, true},
	{"else missing or empty", `[{"else_node":{"library_item_ids":[],"nested_block":null}}]`, `[{}]`, true},
	{"swapped branches", two, swapped, false},
	{"swapped blocks", `[{"id":"x"},{"id":"y"}]`, `[{"id":"y"},{"id":"x"}]`, false},
	{"swapped conditions", branch(`"conditions":{"nodes":[{"type":"a"},{"type":"b"}]}`),
		branch(`"conditions":{"nodes":[{"type":"b"},{"type":"a"}]}`), false},
	{"operator", branch(`"conditions":{"operator":"is"}`), branch(`"conditions":{"operator":"is_not"}`), false},
	{"value", value(`"a"`), value(`"b"`), false},
	{"number text", value(`26.1`), value(`26.10`), false},
	{"large numbers", value(`9007199254740992`), value(`9007199254740993`), false},
	{"array repeats", value(`["a","a","b"]`), value(`["a","b","b"]`), false},
	{"nested array order", value(`[["a","b"]]`), value(`[["b","a"]]`), false},
	{"value one side", value(`null`), branch(`"conditions":{}`), false},
	{"block ids", `[{"id":"x"}]`, `[{"id":"y"}]`, false},
	{"branch ids", branch(`"id":"x"`), branch(`"id":"y"`), false},
	{"ids of empty else", `[{"else_node":{"id":"x"}}]`, `[{"else_node":{"id":"y","library_item_ids":[]}}]`, true},
	{"else ids with items", `[{"else_node":{"id":"x","library_item_ids":["a"]}}]`,
		`[{"else_node":{"id":"y","library_item_ids":["a"]}}]`, false},
	{"else ids with nested block", `[{"else_node":{"id":"x","nested_block":{}}}]`,
		`[{"else_node":{"id":"y","nested_block":{}}}]`, false},
	{"else items", `[{"else_node":{"library_item_ids":["a"]}}]`, `[{}]`, false},
	{"nested block", branch(`"nested_block":{}`), branch(``), false},
	{"block count", `[{}]`, `[]`, false},
}

func TestEqualConditionalBlocks(t *testing.T) {
	for _, tc := range equalBlocksCases {
		t.Run(tc.name, func(t *testing.T) {
			a, b := mustParse(t, tc.a), mustParse(t, tc.b)
			beforeA, beforeB := mustFormat(t, a), mustFormat(t, b)
			if EqualConditionalBlocks(a, b) != tc.equal || EqualConditionalBlocks(b, a) != tc.equal {
				t.Errorf("equal(%s, %s), want %v", tc.a, tc.b, tc.equal)
			}
			if mustFormat(t, a) != beforeA || mustFormat(t, b) != beforeB {
				t.Error("an input was modified")
			}
		})
	}
}

func TestAssignmentMap_EqualAndIsEmpty(t *testing.T) {
	a := AssignmentMap{AllDevices: AllDevices{LibraryItemIDs: []string{"b", "a"}}}
	b := AssignmentMap{AllDevices: AllDevices{LibraryItemIDs: []string{"a", "b"}}}
	if !a.Equal(b) || a.Equal(AssignmentMap{}) {
		t.Error("all-devices items are compared as a set")
	}
	if !slices.Equal(a.AllDevices.LibraryItemIDs, []string{"b", "a"}) {
		t.Error("input was modified")
	}
	blocks := AssignmentMap{ConditionalBlocks: []ConditionalBlock{{}}}
	if a.IsEmpty() || blocks.IsEmpty() || a.Equal(blocks) {
		t.Error("a map with items or blocks is not empty")
	}
	empty := AssignmentMap{ConditionalBlocks: []ConditionalBlock{}}
	if !empty.IsEmpty() || !empty.Equal(AssignmentMap{}) {
		t.Error("a map without items and blocks is empty")
	}
}
