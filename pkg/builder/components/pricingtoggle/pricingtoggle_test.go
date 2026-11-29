package pricingtoggle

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

func TestValidateNeedsPrices(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"monthlyPrice":"1"}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺年付价格应报未完成")
	}
}

func TestBuildViewPeriod(t *testing.T) {
	if v := BuildView(parseProps(t, `{"monthlyPrice":"9","yearlyPrice":"90"}`)); !v.Monthly {
		t.Error("默认应为月付")
	}
	if v := BuildView(parseProps(t, `{"monthlyPrice":"9","yearlyPrice":"90","defaultPeriod":"yearly"}`)); v.Monthly {
		t.Error("defaultPeriod=yearly 时应为年付")
	}
}
