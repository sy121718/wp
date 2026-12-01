package taginput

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

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &b)
	if b.String() == "" {
		t.Error("CSS 不应为空")
	}
	if strings.Contains(b.String(), "@hover") {
		t.Error("@hover 应在构建期展开")
	}
}

func TestBuildViewPlaceholder(t *testing.T) {
	if v := BuildView(parseProps(t, `{}`)); v.Placeholder == "" {
		t.Error("占位应有兜底")
	}
}

func TestValidateTooMany(t *testing.T) {
	c := &Component{}
	var b strings.Builder
	b.WriteString(`{"tags":[`)
	for i := 0; i < maxTags+1; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"label":"t"}`)
	}
	b.WriteString(`]}`)
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(b.String())}, map[string]bool{}); err == nil {
		t.Fatal("超上限应报错")
	}
}

func TestTagInputEmptyPlaceholderAriaLabel(t *testing.T) {
	tpl, ok := core.OwnedTemplate("taginput")
	if !ok || !strings.Contains(tpl, `t("taginputlabel"`) {
		t.Fatalf("模板缺少空 placeholder 时的 aria-label 兜底取词")
	}
}
