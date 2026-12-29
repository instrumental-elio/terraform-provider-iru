package client

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// roundTripJSON is compact with sorted keys, as Terraform's jsonencode writes it.
const roundTripJSON = `[{"conditional_nodes":[{"conditions":{"nodes":[` +
	`{"attribute_id":"device.name","operator":"is","type":"condition","value":"a\u003cb\u0026c"},` +
	`{"nodes":[{"attribute_id":"device.macos","operator":"gte","type":"condition","value":26.10},` +
	`{"attribute_id":"device.supervised","operator":"is","type":"condition","value":true},` +
	`{"attribute_id":"device.model","operator":"in","type":"condition","value":["b","a"]}],"type":"any_of"}],` +
	`"type":"all_of"},"id":"n1","library_item_ids":["li-2","li-1"],"nested_block":{"conditional_nodes":[` +
	`{"conditions":{"type":"all_of"},"library_item_ids":[],"nested_block":{"conditional_nodes":[],` +
	`"else_node":{"library_item_ids":["li-3"],"nested_block":null}}}],"else_node":null}}],` +
	`"else_node":{"id":"e1","library_item_ids":[],"nested_block":null},"id":"b1"}]`

func TestParseConditionalBlocks_RejectsUnknownField(t *testing.T) {
	const deep = `[{"conditional_nodes":[{"nested_block":{"conditional_nodes":[{"nested_block":` +
		`{"else_node":{%s}}}]}}]}]`
	cases := []struct{ name, input, field string }{
		{"branch", `[{"conditional_nodes":[{"librry_item_ids":[]}]}]`, "librry_item_ids"},
		{"two levels deep", strings.Replace(deep, "%s", `"librry_item_ids":[]`, 1), "librry_item_ids"},
		{"condition", `[{"conditional_nodes":[{"conditions":{"type":"all_of","valu":1}}]}]`, "valu"},
		{"any_of member", `[{"conditional_nodes":[{"conditions":{"nodes":[{"nodes":[{"valu":1}]}]}}]}]`, "valu"},
		{"wrong case in block", `[{"Else_node":null}]`, "Else_node"},
		{"wrong case in branch", `[{"conditional_nodes":[{"Library_item_ids":[]}]}]`, "Library_item_ids"},
		{"wrong case in condition", `[{"conditional_nodes":[{"conditions":{"Type":"all_of"}}]}]`, "Type"},
		{"duplicate key", `[{"else_node":{"library_item_ids":["a"],"library_item_ids":[]}}]`, "library_item_ids"},
		{"duplicate key in value", `[{"conditional_nodes":[{"conditions":{"value":{"k":1,"k":2}}}]}]`, "k"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseConditionalBlocks(tc.input)
			if err == nil || !strings.Contains(err.Error(), `"`+tc.field+`"`) {
				t.Fatalf("want an error naming %q, got %v", tc.field, err)
			}
		})
	}
}

func TestParseConditionalBlocks_RejectsInvalid(t *testing.T) {
	for _, input := range []string{`null`, `{}`, `[] []`, `[]]`, `[] x`, ``} {
		if blocks, err := ParseConditionalBlocks(input); err == nil {
			t.Errorf("%q: want an error, got %+v", input, blocks)
		}
	}
	blocks, err := ParseConditionalBlocks(" [] \n")
	if err != nil || blocks == nil || len(blocks) != 0 {
		t.Errorf("[] = %#v, %v", blocks, err)
	}
}

func mustParse(t *testing.T, s string) []ConditionalBlock {
	t.Helper()
	blocks, err := ParseConditionalBlocks(s)
	if err != nil {
		t.Fatalf("parsing %s: %v", s, err)
	}
	return blocks
}

func mustFormat(t *testing.T, blocks []ConditionalBlock) string {
	t.Helper()
	s, err := FormatConditionalBlocks(blocks)
	if err != nil {
		t.Fatalf("formatting: %v", err)
	}
	return s
}

func TestFormatConditionalBlocks_RoundTrip(t *testing.T) {
	if got := mustFormat(t, mustParse(t, roundTripJSON)); got != roundTripJSON {
		t.Errorf("got  %s\nwant %s", got, roundTripJSON)
	}
}

func TestFormatConditionalBlocks_FillsOnlySlices(t *testing.T) {
	blocks := []ConditionalBlock{{ConditionalNodes: []ConditionalNode{{Conditions: Condition{Type: "all_of"}}}}}
	want := `[{"conditional_nodes":[{"conditions":{"type":"all_of"},"library_item_ids":[],` +
		`"nested_block":null}],"else_node":null}]`
	if got := mustFormat(t, blocks); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if blocks[0].ConditionalNodes[0].LibraryItemIDs != nil {
		t.Error("input was modified")
	}
	if got := mustFormat(t, nil); got != "[]" {
		t.Errorf("nil = %s", got)
	}
}

// branch wraps the fields of one conditional node in a block list.
func branch(fields string) string { return `[{"conditional_nodes":[{` + fields + `}]}]` }

func value(v string) string { return branch(`"conditions":{"value":` + v + `}`) }

func TestEqualConditionalBlocks(t *testing.T) {
	const two = `[{"conditional_nodes":[{"library_item_ids":["a"]},{"library_item_ids":["b"]}]}]`
	const swapped = `[{"conditional_nodes":[{"library_item_ids":["b"]},{"library_item_ids":["a"]}]}]`
	cases := []struct {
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
		{"else ids", `[{"else_node":{"id":"x"}}]`, `[{"else_node":{"id":"y"}}]`, false},
		{"else items", `[{"else_node":{"library_item_ids":["a"]}}]`, `[{}]`, false},
		{"nested block", branch(`"nested_block":{}`), branch(``), false},
		{"block count", `[{}]`, `[]`, false},
	}
	for _, tc := range cases {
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

func TestGetBlueprintMap_RejectsUnknownMapField(t *testing.T) {
	const ok = `{"data":{"id":"b1","name":"n","color":"red","assignment_map":` +
		`{"all_devices":{"library_item_ids":["a"]},"conditional_blocks":[]}}}`
	got, err := newTestClient(t, respond(ok)).GetBlueprintMap(context.Background(), "b1")
	if err != nil {
		t.Fatalf("an unknown blueprint field must be ignored: %v", err)
	}
	if got.ID != "b1" || got.Name != "n" || !slices.Equal(got.AssignmentMap.AllDevices.LibraryItemIDs, []string{"a"}) {
		t.Errorf("decoded = %+v", got)
	}
	for _, m := range []string{`{"new_rule":1}`, `{"All_devices":{}}`,
		`{"conditional_blocks":[{"else_node":{"new_rule":1}}]}`} {
		body := `{"data":{"id":"b1","assignment_map":` + m + `}}`
		_, err := newTestClient(t, respond(body)).GetBlueprintMap(context.Background(), "b1")
		if err == nil || !strings.Contains(err.Error(), "provider must be updated") {
			t.Errorf("%s: error = %v", m, err)
		}
	}
}

func TestGetBlueprintMap_NoMapIsAnError(t *testing.T) {
	for _, body := range []string{`{"data":{"id":"b1"}}`, `{"data":{"id":"b1","assignment_map":null}}`} {
		got, err := newTestClient(t, respond(body)).GetBlueprintMap(context.Background(), "b1")
		if err == nil || !strings.Contains(err.Error(), "no assignment map") {
			t.Errorf("%s: got %+v, %v", body, got, err)
		}
	}
}

func unsetMap() AssignmentMap {
	return AssignmentMap{ConditionalBlocks: []ConditionalBlock{{ConditionalNodes: []ConditionalNode{{
		AssignmentNode: AssignmentNode{NestedBlock: &ConditionalBlock{}},
		Conditions:     Condition{Type: "all_of"},
	}}}}}
}

const unsetMapBody = `{"assignment_map":{"all_devices":{"library_item_ids":[]},"conditional_blocks":[` +
	`{"conditional_nodes":[{"library_item_ids":[],"nested_block":{"conditional_nodes":[],` +
	`"else_node":{"library_item_ids":[],"nested_block":null}},"conditions":{"type":"all_of"}}],` +
	`"else_node":{"library_item_ids":[],"nested_block":null}}]}}`

// expectPatch checks the request a map write sends and answers it.
func expectPatch(t *testing.T, query string, status int, body string) *Client {
	t.Helper()
	return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPatch || r.URL.EscapedPath() != "/api/v2/blueprints/b%2F1" || r.URL.RawQuery != query {
			t.Errorf("request = %s %s?%s", r.Method, r.URL.EscapedPath(), r.URL.RawQuery)
		}
		if string(got) != unsetMapBody {
			t.Errorf("body = %s\nwant %s", got, unsetMapBody)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestUpdateBlueprintMap_Request(t *testing.T) {
	c := expectPatch(t, "", http.StatusOK, `{"data":{"id":"b/1","assignment_map":{}}}`)
	m := unsetMap()
	got, err := c.UpdateBlueprintMap(context.Background(), "b/1", m)
	if err != nil || got.ID != "b/1" {
		t.Fatalf("UpdateBlueprintMap = %+v, %v", got, err)
	}
	node := m.ConditionalBlocks[0].ConditionalNodes[0]
	if m.AllDevices.LibraryItemIDs != nil || m.ConditionalBlocks[0].ElseNode != nil ||
		node.LibraryItemIDs != nil || node.NestedBlock.ElseNode != nil || node.NestedBlock.ConditionalNodes != nil {
		t.Errorf("input was modified: %+v", m)
	}
}

func TestValidateBlueprintMap_UsesDryRun(t *testing.T) {
	c := expectPatch(t, "dry_run=true", http.StatusNoContent, "")
	if err := c.ValidateBlueprintMap(context.Background(), "b/1", unsetMap()); err != nil {
		t.Fatalf("ValidateBlueprintMap: %v", err)
	}
}

func TestListBlueprintMaps_RequestsMaps(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/blueprints" || r.URL.Query().Get("fields") != "assignment_map" {
			t.Errorf("request = %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"classic","assignment_map":null},` +
			`{"id":"b1","name":"n","assignment_map":{"all_devices":{"library_item_ids":["a"]}}}]}`))
	}))
	got, err := c.ListBlueprintMaps(context.Background())
	if err != nil {
		t.Fatalf("ListBlueprintMaps: %v", err)
	}
	if len(got) != 1 || got[0].ID != "b1" || got[0].AssignmentMap.IsEmpty() {
		t.Errorf("maps = %+v", got)
	}
}

func TestListBlueprintMaps_RejectsUnknownMapField(t *testing.T) {
	c := newTestClient(t, respond(`{"data":[{"id":"b1","assignment_map":{"new_rule":1}}]}`))
	if got, err := c.ListBlueprintMaps(context.Background()); err == nil {
		t.Fatalf("want an error, got %+v", got)
	}
}

func TestFormatConditionalBlocks_EscapesValue(t *testing.T) {
	got := mustFormat(t, mustParse(t, value(`"<&"`)))
	if !strings.Contains(got, `"value":"\u003c\u0026"`) {
		t.Errorf("got %s", got)
	}
}
