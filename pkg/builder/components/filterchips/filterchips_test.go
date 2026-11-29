package filterchips

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestBuildViewValueFallback(t *testing.T) {
	v := BuildView(parseProps(t, `{"items":[{"label":"新品"},{"label":"热卖","value":"hot","active":true}]}`))
	if v.Items[0].Value != "新品" {
		t.Errorf("缺 value 时应回落到 label，实际 %q", v.Items[0].Value)
	}
	if v.Items[1].Value != "hot" || !v.Items[1].Active {
		t.Errorf("显式 value/active 应保留，实际 %+v", v.Items[1])
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空标签应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空名称应报错")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("c", parseProps(t, `{"items":[{"label":"a"}]}`), &b)
	css := b.String()
	for _, want := range []string{".sky-c-c", ".sky-chip", "is-active", "var(--sky-c-primary, #2563eb)", ".sky-chip-check"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-filter-chips" {
				return
			}
		}
	}
	t.Error("缺少 data-filter-chips 增强特征")
}
