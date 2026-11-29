package dragsort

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

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空项应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空名称应报错")
	}
}

func TestBuildViewValueFallback(t *testing.T) {
	v := BuildView(parseProps(t, `{"items":[{"label":"甲"},{"label":"乙","value":"b"}]}`))
	if v.Items[0].Value != "甲" || v.Items[1].Value != "b" {
		t.Errorf("value 回落不符: %+v", v.Items)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("d", parseProps(t, `{"items":[{"label":"a"}],"gap":8,"showHandle":true}`), &b)
	css := b.String()
	for _, want := range []string{"sky-ds-item", "is-dragging", "8px", "sky-ds-handle", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-dragsort" {
				return
			}
		}
	}
	t.Error("缺少 data-dragsort 增强特征")
}
