package client

import (
	"context"
	"encoding/json"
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
	`{"attribute_id":"device.is_supervised","operator":"equals","type":"condition","value":true},` +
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

func TestParseConditionalBlocks_RejectsNull(t *testing.T) {
	cases := []struct{ input, where string }{
		{`[{},null]`, "[1]"},
		{`[{"conditional_nodes":[null]}]`, "[0].conditional_nodes[0]"},
		{branch(`"conditions":null`), "[0].conditional_nodes[0].conditions"},
		{branch(`"conditions":{"nodes":[null]}`), "[0].conditional_nodes[0].conditions.nodes[0]"},
		{branch(`"library_item_ids":["a",null]`), "[0].conditional_nodes[0].library_item_ids[1]"},
		{`[{"else_node":{"nested_block":{"else_node":{"library_item_ids":[null]}}}}]`,
			"[0].else_node.nested_block.else_node.library_item_ids[0]"},
	}
	for _, tc := range cases {
		_, err := ParseConditionalBlocks(tc.input)
		if err == nil || !strings.Contains(err.Error(), "null is not allowed at "+tc.where) {
			t.Errorf("%s: want null rejected at %s, got %v", tc.input, tc.where, err)
		}
	}
	mustParse(t, `[{"else_node":null},{"else_node":{"nested_block":null}}]`)
	mustParse(t, value(`[null]`))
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

func TestGetBlueprintMap_IncompleteMapIsAnError(t *testing.T) {
	const items, blocks = `"all_devices":{"library_item_ids":[]}`, `"conditional_blocks":[]`
	cases := []struct{ name, fields, part string }{
		{"empty", ``, "all_devices"},
		{"all_devices missing", blocks, "all_devices"},
		{"all_devices null", blocks + `,"all_devices":null`, "all_devices"},
		{"conditional_blocks missing", items, "conditional_blocks"},
		{"conditional_blocks null", items + `,"conditional_blocks":null`, "conditional_blocks"},
	}
	for _, tc := range cases {
		body := `{"data":{"id":"b1","assignment_map":{` + tc.fields + `}}}`
		got, err := newTestClient(t, respond(body)).GetBlueprintMap(context.Background(), "b1")
		if err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Errorf("%s: got %+v, %v", tc.name, got, err)
		}
	}
}

func unsetMap() AssignmentMap {
	return AssignmentMap{ConditionalBlocks: []ConditionalBlock{{ConditionalNodes: []ConditionalNode{{
		AssignmentNode: AssignmentNode{NestedBlock: &ConditionalBlock{}},
		Conditions: Condition{Type: "all_of", Nodes: []Condition{
			{Type: "condition", Value: json.RawMessage(`26.10`)},
			{Type: "condition", Value: json.RawMessage(`["b","a"]`)},
		}},
	}}}}}
}

const unsetMapBody = `{"assignment_map":{"all_devices":{"library_item_ids":[]},"conditional_blocks":[` +
	`{"conditional_nodes":[{"library_item_ids":[],"nested_block":{"conditional_nodes":[],` +
	`"else_node":{"library_item_ids":[],"nested_block":null}},"conditions":{"type":"all_of","nodes":[` +
	`{"type":"condition","value":26.10},{"type":"condition","value":["b","a"]}]}}],` +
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
	c := expectPatch(t, "", http.StatusOK, `{"data":{"id":"b/1","assignment_map":{"all_devices":{},"conditional_blocks":[]}}}`)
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
			`{"id":"b1","name":"n","assignment_map":` +
			`{"all_devices":{"library_item_ids":["a"]},"conditional_blocks":[]}}]}`))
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
