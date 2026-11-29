package magneticoptions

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

func TestActiveIndexClamp(t *testing.T) {
	p := parseProps(t, `{"activeIndex":9,"items":[{"label":"a"},{"label":"b"}]}`)
	if got := activeIndex(p); got != 1 {
		t.Errorf("越界应夹到末项，实际 %d", got)
	}
	if got := activeIndex(parseProps(t, `{"activeIndex":-2,"items":[{"label":"a"}]}`)); got != 0 {
		t.Errorf("负值应夹到 0，实际 %d", got)
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空选项应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空名称应报错")
	}
}

func TestBuildViewValueFallback(t *testing.T) {
	v := BuildView(parseProps(t, `{"items":[{"label":"基础"},{"label":"进阶","value":"pro"}]}`))
	if v.Items[0].Value != "基础" {
		t.Errorf("缺 value 应回落 label，实际 %q", v.Items[0].Value)
	}
	if v.Items[1].Value != "pro" {
		t.Errorf("显式 value 应保留，实际 %q", v.Items[1].Value)
	}
}

func TestDeclareFeaturesAlways(t *testing.T) {
	if a, _ := BuildView(parseProps(t, `{"items":[{"label":"a"}]}`)).DeclareFeatures(); len(a) == 0 {
		t.Error("data-magnetic-options 总在模板输出，必须登记")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("m", parseProps(t, `{"items":[{"label":"a"}],"diameter":80,"gap":12}`), &b)
	css := b.String()
	for _, want := range []string{"sky-mg-item", "80px", "12px", "is-active", "sky-mg-rx", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
