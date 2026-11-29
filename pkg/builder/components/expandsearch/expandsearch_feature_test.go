package expandsearch

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 增强脚本的 feature 标记必须三处一致：注册块、View 声明、模板根元素。
// 少任何一处，脚本要么不进产物、要么进产物但找不到目标节点。
func TestEnhanceFeatureMarkers(t *testing.T) {
	var found *core.EnhanceBlock
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, fn := range b.Fns {
			if fn == "initExpandSearches" {
				found = &b
			}
		}
	}
	if found == nil {
		t.Fatal("initExpandSearches 未注册增强块")
	}
	joined := strings.Join(found.Feats, ",")
	if !strings.Contains(joined, "data-expandsearch") {
		t.Errorf("增强块未声明 data-expandsearch 触发特征: %v", found.Feats)
	}
	if !strings.Contains(found.Source, "function initExpandSearches()") {
		t.Errorf("增强块源码里找不到初始化函数:\n%s", found.Source)
	}
	for _, token := range []string{"addEventListener('click'", "addEventListener('keydown'", "Escape", "focus()"} {
		if !strings.Contains(found.Source, token) && !strings.Contains(found.Source, strings.ReplaceAll(token, "'", `"`)) {
			t.Errorf("增强脚本缺少交互 %q（点击 / Escape / 焦点管理）", token)
		}
	}

	attrs, classes := (View{}).DeclareFeatures()
	if len(classes) != 0 {
		t.Errorf("不该声明额外的类特征: %v", classes)
	}
	joined = strings.Join(attrs, ",")
	for _, want := range []string{"data-expandsearch", "data-duration"} {
		if !strings.Contains(joined, want) {
			t.Errorf("View.DeclareFeatures 缺少 %q: %v", want, attrs)
		}
	}

	src, ok := core.OwnedTemplate("expandsearch")
	if !ok {
		t.Fatal("expandsearch 模板未注册")
	}
	if !strings.Contains(src, `data-expandsearch="1"`) {
		t.Errorf("模板根元素没有 feature 标记:\n%s", src)
	}
	if !strings.Contains(src, `data-duration="{{ .V.DurationData }}"`) {
		t.Errorf("模板未输出时长属性:\n%s", src)
	}
}

// 无脚本时输入框必须是真实表单控件：form + input[type=search] 常驻，不依赖 JS 生成 DOM。
func TestTemplateDegradesWithoutJS(t *testing.T) {
	src, ok := core.OwnedTemplate("expandsearch")
	if !ok {
		t.Fatal("expandsearch 模板未注册")
	}
	for _, want := range []string{
		`<form class="sky-es-form"`,
		`type="search"`,
		`name="q"`,
		`aria-expanded="true"`,
		`t("searchhint", "输入关键词")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("无脚本退化形态缺少 %q:\n%s", want, src)
		}
	}

	v := BuildView(&Props{Placeholder: "搜索商品"})
	if !v.HasPlaceholder || v.Placeholder != "搜索商品" {
		t.Errorf("自定义占位提示未进入 View: %+v", v)
	}
	if v.DurationData != "450" {
		t.Errorf("缺省时长属性 = %q, 期望 450", v.DurationData)
	}
}
