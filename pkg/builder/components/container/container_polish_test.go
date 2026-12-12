package container

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestContainerGridPresetLinkAndAnchor(t *testing.T) {
	raw := json.RawMessage(`{
		"tag": "section",
		"anchorId": "features-sec",
		"linkUrl": "/cases/evne",
		"linkBlank": true,
		"linkLabel": "打开案例",
		"layout": {
			"engine": "grid",
			"grid": {
				"preset": {"desktop": "1.5-1"},
				"align": {"desktop": "center"},
				"justify": {"desktop": "stretch"},
				"columnGap": {"desktop": "32px"},
				"rowGap": {"desktop": "24px"}
			}
		}
	}`)
	node := &core.Node{ID: "c1", Type: Type, Props: raw}
	ids := map[string]bool{}
	if err := (Container{}).Validate(node, ids); err != nil {
		t.Fatalf("Validate 失败: %v", err)
	}
	if !ids["features-sec"] {
		t.Fatalf("AnchorID 应写入页面 ID 集合以防重复")
	}

	// 重复锚点 ID 必须拒绝。
	dup := &core.Node{ID: "c2", Type: Type, Props: raw}
	if err := (Container{}).Validate(dup, ids); err == nil {
		t.Fatalf("重复 AnchorID 应当报错")
	}

	var p Props
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	b := core.NewCSSBuckets()
	CompileCSS("c1", &p, b)
	css := b.String()
	for _, want := range []string{
		"grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr)",
		"align-items: center",
		"justify-items: stretch",
		"grid-template-columns: repeat(1, minmax(0, 1fr))",
		".sky-container-link",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q:\n%s", want, css)
		}
	}
}
