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
	for _, want := range []string{"grid-template-columns: repeat(3, minmax(0, 1fr))", "grid-template-columns: 1fr", ".sky-pt-card.is-featured"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("CSS 缺少 %q:\n%s", want, b.String())
		}
	}
}

func TestValidateNeedsPrices(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"monthlyPrice":"1"}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺年付价格应报未完成")
	}
}

func TestValidateAndBuildPlans(t *testing.T) {
	c := &Component{}
	meta := c.Palette()
	raw, err := json.Marshal(meta.DefaultProps)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(&core.Node{ID: "pt1", Type: Type, Props: raw}, map[string]bool{}); err != nil {
		t.Fatalf("默认三栏套餐应通过校验: %v", err)
	}
	p := parseProps(t, string(raw))
	v := BuildView(p)
	if !v.HasPlans || len(v.Plans) != 3 {
		t.Fatalf("应生成 3 档套餐，实际 %+v", v.Plans)
	}
	if !v.Plans[1].Featured || v.Plans[1].Badge != "最受欢迎" || len(v.Plans[1].Features) < 4 {
		t.Errorf("主推套餐字段解析不符: %+v", v.Plans[1])
	}
	if err := c.Validate(&core.Node{ID: "pt2", Type: Type, Props: []byte(`{"plans":[{"name":"Starter","monthlyPrice":"29"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("套餐缺年付价格应报错")
	}
	if err := c.Validate(&core.Node{ID: "pt3", Type: Type, Props: []byte(`{"plans":[{"name":"Starter","monthlyPrice":"29","yearlyPrice":"24","ctaUrl":"javascript:alert(1)"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("非法套餐链接应报错")
	}
}

func TestBuildViewPeriod(t *testing.T) {
	if v := BuildView(parseProps(t, `{"monthlyPrice":"9","yearlyPrice":"90"}`)); !v.Monthly || v.HasPlans {
		t.Error("旧单值模式默认应为月付且不启用套餐网格")
	}
	if v := BuildView(parseProps(t, `{"monthlyPrice":"9","yearlyPrice":"90","defaultPeriod":"yearly"}`)); v.Monthly {
		t.Error("defaultPeriod=yearly 时应为年付")
	}
}
