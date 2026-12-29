package client

import (
	"encoding/json"
	"slices"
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

func TestProjectJSON(t *testing.T) {
	cases := []struct{ name, shape, value, want string }{
		{"only fields of the shape", `{"a":1,"b":{"c":2}}`, `{"b":{"d":4,"c":3},"a":5,"e":6}`, `{"a":5,"b":{"c":3}}`},
		{"field that is gone", `{"a":1,"b":{"c":2}}`, `{"b":{}}`, `{"b":{}}`},
		{"array by position", `{"u":[{"a":1},{"b":1}]}`, `{"u":[{"a":2,"b":2},{"a":3,"b":3}]}`, `{"u":[{"a":2},{"b":3}]}`},
		{"longer array", `{"u":[{"a":1},{"b":1}]}`, `{"u":[{"a":2},{"b":2},{"a":3,"b":3},{"a":4}]}`,
			`{"u":[{"a":2},{"b":2},{"b":3},{}]}`},
		{"shorter array", `{"u":[{"a":1},{"b":1}]}`, `{"u":[{"a":2,"b":2}]}`, `{"u":[{"a":2}]}`},
		{"empty prior array", `{"u":[]}`, `{"u":[{"a":1}]}`, `{"u":[{"a":1}]}`},
		{"nested arrays", `[[{"a":1}]]`, `[[{"a":2,"b":2}],[{"a":3,"b":3}]]`, `[[{"a":2}],[{"a":3}]]`},
		{"scalar became object", `{"a":1}`, `{"a":{"b":2}}`, `{"a":{"b":2}}`},
		{"object became scalar", `{"a":{"b":2}}`, `{"a":"x"}`, `{"a":"x"}`},
		{"object became array", `{"a":{"b":2}}`, `{"a":[1]}`, `{"a":[1]}`},
		{"null became object", `null`, `{"b":1,"a":2}`, `{"a":2,"b":1}`},
		{"number text", `{"v":1,"n":1}`, `{"v":26.10,"n":12345678901234567890}`, `{"n":12345678901234567890,"v":26.10}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ProjectJSON(json.RawMessage(tc.shape), json.RawMessage(tc.value))
			if err != nil || string(got) != tc.want {
				t.Errorf("ProjectJSON = %s, %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestProjectJSON_InvalidDocument(t *testing.T) {
	for _, documents := range [][2]string{{`{"p":hunter2}`, `{}`}, {`{}`, `{"p":hunter2}`}} {
		_, err := ProjectJSON(json.RawMessage(documents[0]), json.RawMessage(documents[1]))
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("ProjectJSON(%q) error = %v", documents, err)
		}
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

func TestReplacedNulls(t *testing.T) {
	for name, tc := range map[string]struct {
		base, overlay string
		want          []string
	}{
		"nested, in key order": {`{"b":{"x":null},"a":null}`, `{"a":1,"b":{"x":"s"}}`, []string{"a", "b/x"}},
		"whole object":         {`{"a":null}`, `{"a":{"b":"s"}}`, []string{"a"}},
		"array element":        {`{"a":[{"x":1},{"x":null}]}`, `{"a":[{"x":"s"},{"x":"s"}]}`, []string{"a/1/x"}},
		"array of values":      {`{"a":["x",null]}`, `{"a":["y","s","z"]}`, []string{"a/1"}},
		"null in both":         {`{"a":null}`, `{"a":null}`, nil},
		"only in one":          {`{"a":null}`, `{"b":"s"}`, nil},
		"other kinds":          {`{"a":{"x":null},"b":[null]}`, `{"a":"s","b":"s"}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ReplacedNulls(json.RawMessage(tc.base), json.RawMessage(tc.overlay))
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("got %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}
