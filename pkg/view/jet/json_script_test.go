package jet

import (
	"bytes"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	engine "go_wp/pkg/view/engine"
)

func TestJsonScriptEscapesDangerousSequencesAndPreservesJSON(t *testing.T) {
	payload, err := json.Marshal(map[string]string{
		"html":    "</script><script>alert(1)</script><!--comment-->",
		"amp":     "a&b>c<d",
		"unicode": "line1\u2028line2\u2029end",
	})
	if err != nil {
		t.Fatal(err)
	}

	loader := engine.NewInMemLoader()
	loader.Set("t.html", `<script type="application/json" id="data">{{ .Data | jsonScript }}</script>`)
	set := engine.NewSet(loader)
	injectGlobals(set)

	tpl, err := set.GetTemplate("t.html")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, nil, map[string]any{"Data": string(payload)}); err != nil {
		t.Fatal(err)
	}
	rendered := buf.String()

	for _, bad := range []string{"</script><script>", "<!--", "&>", "\u2028", "\u2029"} {
		if strings.Contains(rendered, bad) {
			t.Fatalf("输出仍包含未转义危险序列 %q: %s", bad, rendered)
		}
	}

	inner := strings.TrimPrefix(rendered, `<script type="application/json" id="data">`)
	inner = strings.TrimSuffix(inner, `</script>`)
	var decoded map[string]string
	if err := json.Unmarshal([]byte(inner), &decoded); err != nil {
		t.Fatalf("转义后 JSON 无法还原: %v (%s)", err, inner)
	}
	if decoded["html"] != "</script><script>alert(1)</script><!--comment-->" ||
		decoded["amp"] != "a&b>c<d" ||
		decoded["unicode"] != "line1\u2028line2\u2029end" {
		t.Fatalf("还原数据不一致: %+v", decoded)
	}
}
