package client

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFirstMismatch(t *testing.T) {
	cases := []struct{ name, want, got, path string }{
		{"equal", `{"a":[1,{"b":true}]}`, `{"a":[1,{"b":true}]}`, ""},
		{"extra keys at any depth", `{"a":{"b":[{"c":1}]}}`, `{"a":{"b":[{"c":1,"d":2}],"e":3},"f":4}`, ""},
		{"key order", `{"a":1,"b":2}`, `{"b":2,"a":1}`, ""},
		{"null against missing key", `{"a":null}`, `{}`, ""},
		{"same number, other text", `{"v":1.10}`, `{"v":1.1}`, ""},
		{"off value", `{"mode":"on"}`, `{"mode":"off"}`, "/mode"},
		{"missing key", `{"mode":"on"}`, `{}`, "/mode"},
		{"nested in array", `{"a":{"b":[1,{"c":2}]}}`, `{"a":{"b":[1,{"c":3}]}}`, "/a/b/1/c"},
		{"array length", `{"a":[1]}`, `{"a":[1,2]}`, "/a"},
		{"array order", `{"a":[1,2]}`, `{"a":[2,1]}`, "/a/0"},
		{"number against string", `{"type":1}`, `{"type":"1"}`, "/type"},
		{"string against number", `{"type":"1"}`, `{"type":1}`, "/type"},
		{"null against value", `{"a":null}`, `{"a":0}`, "/a"},
		{"large integers", `{"a":12345678901234567890}`, `{"a":12345678901234567891}`, "/a"},
		{"object against scalar", `{"a":{}}`, `{"a":1}`, "/a"},
		{"first in key order", `{"b":1,"a":1}`, `{"a":2,"b":2}`, "/a"},
		{"escaped key", `{"a/b~c":1}`, `{}`, "/a~1b~0c"},
		{"root", `null`, `{}`, "/"},
		{"null against absent document", `null`, ``, ""},
		{"object against absent document", `{}`, ``, "/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path, err := FirstMismatch(json.RawMessage(tc.want), json.RawMessage(tc.got))
			if err != nil || path != tc.path {
				t.Errorf("FirstMismatch = %q, %v, want %q", path, err, tc.path)
			}
		})
	}
}

func TestMergeJSON(t *testing.T) {
	cases := []struct{ name, base, overlay, want string }{
		{"objects by key", `{"a":{"b":1,"c":2},"d":3}`, `{"a":{"e":4}}`, `{"a":{"b":1,"c":2,"e":4},"d":3}`},
		{"arrays by position", `{"u":[{"n":"a"},{"n":"b"}]}`, `{"u":[{},{"p":"x"}]}`,
			`{"u":[{"n":"a"},{"n":"b","p":"x"}]}`},
		{"scalar wins", `{"a":1,"b":{"c":1}}`, `{"a":2,"b":false}`, `{"a":2,"b":false}`},
		{"scalar array replaced", `{"a":[1,2]}`, `{"a":[3]}`, `{"a":[3]}`},
		{"number text", `{"v":26.10}`, `{"n":12345678901234567890}`, `{"n":12345678901234567890,"v":26.10}`},
		{"no base", ``, `{"a":1}`, `{"a":1}`},
		{"no overlay", `{"b":1,"a":2}`, ``, `{"a":2,"b":1}`},
		{"neither", ``, ``, ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MergeJSON(json.RawMessage(tc.base), json.RawMessage(tc.overlay))
			if err != nil || string(got) != tc.want {
				t.Errorf("MergeJSON = %s, %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestMergeJSON_Errors(t *testing.T) {
	cases := []struct{ name, base, overlay, mention string }{
		{"array lengths", `{"u":[{},{}]}`, `{"u":[{"p":"hunter2"}]}`, "/u"},
		{"empty base array", `{"u":[]}`, `{"u":[{"p":"hunter2"}]}`, "/u"},
		{"invalid overlay", `{}`, `{"p":hunter2}`, "JSON"},
		{"trailing content", `{} hunter2`, `{}`, "JSON"},
		{"scalar overlay", `{}`, `"hunter2"`, "object"},
		{"array overlay", `{}`, `["hunter2"]`, "object"},
		{"null overlay", `{"p":"hunter2"}`, `null`, "object"},
		{"scalar base", `"hunter2"`, `{}`, "object"},
		{"null base", `null`, `{"p":"hunter2"}`, "object"},
		{"scalar alone", ``, `"hunter2"`, "object"},
		{"null alone", `null`, ``, "object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := MergeJSON(json.RawMessage(tc.base), json.RawMessage(tc.overlay))
			if err == nil || !strings.Contains(err.Error(), tc.mention) {
				t.Fatalf("error = %v, want one mentioning %q", err, tc.mention)
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Errorf("the error shows a value: %v", err)
			}
		})
	}
}
