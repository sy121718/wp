package utils

import (
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
)

func TestJsonSafe(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "ordinary", input: `{"name":"alpha"}`, want: `{"name":"alpha"}`},
		{name: "script close", input: `{"html":"</script><script>"}`, want: `{"html":"\u003c/script\u003e\u003cscript\u003e"}`},
		{name: "case preserved", input: `{"html":"</ScRiPt></SCRIPT>"}`, want: `{"html":"\u003c/ScRiPt\u003e\u003c/SCRIPT\u003e"}`},
		{name: "html comment", input: `{"html":"<!-- x -->"}`, want: `{"html":"\u003c!-- x --\u003e"}`},
		{name: "adjacent boundaries", input: `{"html":"</<!--</"}`, want: `{"html":"\u003c/\u003c!--\u003c/"}`},
		{name: "existing escape also gets unicode lt", input: `{"html":"<\/script>"}`, want: `{"html":"\u003c\/script\u003e"}`},
		{name: "amp and line sep", input: "{\"k\":\"a&b\u2028\u2029\"}", want: `{"k":"a\u0026b\u2028\u2029"}`},
		{name: "empty", input: "", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := JsonSafe(tc.input); got != tc.want {
				t.Errorf("JsonSafe(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestJsonSafeOutputIsValidJSONAndPreservesValue(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{name: "script close", input: `{"html":"</script><script>alert('<!-- comment -->')</script>"}`},
		{name: "script and comment", input: `{"html":"</ScRiPt>\u003c!-- note --\u003e","nested":["</",1,true,null]}`},
		{name: "unicode and escaped slash", input: `{"html":"\u4f60\u597d <\/script> \u003c!-- \u003c"}`},
		{name: "plain object", input: `{"items":[],"ok":false}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var before, after any
			if err := json.Unmarshal([]byte(tc.input), &before); err != nil {
				t.Fatalf("invalid test input: %v", err)
			}
			safe := JsonSafe(tc.input)
			if strings.Contains(safe, "</") || strings.Contains(safe, "<!--") {
				t.Fatalf("JsonSafe 输出仍含危险序列: %s", safe)
			}
			if err := json.Unmarshal([]byte(safe), &after); err != nil {
				t.Fatalf("escaped JSON became invalid: %v\n%s", err, safe)
			}
			original, _ := json.Marshal(before)
			escaped, _ := json.Marshal(after)
			if string(original) != string(escaped) {
				t.Errorf("decoded values differ: %s != %s", original, escaped)
			}
		})
	}
}
