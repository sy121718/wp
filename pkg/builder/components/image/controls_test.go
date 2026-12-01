package image

import (
	"slices"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

func controlByKey(t *testing.T, controls []core.Control, key string) core.Control {
	t.Helper()
	for _, c := range controls {
		if c.Key == key {
			return c
		}
	}
	keys := make([]string, 0, len(controls))
	for _, c := range controls {
		keys = append(keys, c.Key)
	}
	t.Fatalf("控件 %q 不存在，现有: %s", key, strings.Join(keys, ", "))
	return core.Control{}
}

// 链接三件套只在「点击动作 = 打开链接」时出现。
func TestImageLinkFieldsConditional(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	for _, key := range []string{"link", "linkTarget", "linkRel"} {
		c := controlByKey(t, controls, key)
		if len(c.ShowIf) != 1 {
			t.Fatalf("%s 应有一条 showif，实际 %+v", key, c.ShowIf)
		}
		if c.ShowIf[0].Key != "clickAction" {
			t.Errorf("%s 的 showif 应引用 clickAction，实际 %q", key, c.ShowIf[0].Key)
		}
		if !slices.Equal(c.ShowIf[0].Values, []string{"link"}) {
			t.Errorf("%s 的 showif 取值应为 [link]，实际 %v", key, c.ShowIf[0].Values)
		}
	}
	// 判据字段自己（点击动作）必须始终可见，否则作者再也切不回来。
	if c := controlByKey(t, controls, "clickAction"); len(c.ShowIf) != 0 {
		t.Errorf("clickAction 不该有条件: %+v", c.ShowIf)
	}
}

// 自定义宽高比是一个控件（ratio），且只在选「自定义」时出现。
func TestImageAspectRatioControl(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	c := controlByKey(t, controls, "advanced.aspectRatio")
	if c.Kind != core.ControlRText {
		t.Fatalf("比例须为公共三端文本: %+v", c)
	}
}
func TestImageAspectRatioValueValidation(t *testing.T) {
	for _, v := range []string{"16 / 9", "4 / 3", "auto"} {
		a := core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: v}}
		if err := core.ValidateAdvanced(&a, "n", map[string]bool{}); err != nil {
			t.Fatal(err)
		}
	}
	a := core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: "bad"}}
	if core.ValidateAdvanced(&a, "n", map[string]bool{}) == nil {
		t.Fatal("非法比例应报错")
	}
}

// 尺寸控件：宽 / 最大宽度 / 高度同属「尺寸与布局」，作者只在一个地方调大小。
func TestImageSizeControls(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	for _, key := range []string{"advanced.width", "advanced.maxWidth"} {
		c := controlByKey(t, controls, key)
		if c.Kind != core.ControlRSize {
			t.Errorf("%s 应为 dimension 控件（带单位），实际 %q", key, c.Kind)
		}
		if c.Section != "layout" {
			t.Errorf("%s 应归入 layout 分组，实际 %q", key, c.Section)
		}
	}
	if c := controlByKey(t, controls, "advanced.height"); c.Section != "layout" || c.Kind != core.ControlRSize {
		t.Errorf("height 应为 layout 下的 rsize 控件，实际 %q/%q", c.Kind, c.Section)
	}
}

// schema JSON 是检查器的唯一入口：showif 必须随控件一起发到浏览器。
func TestImageSchemaJSONCarriesShowIf(t *testing.T) {
	data, err := core.SchemaJSON(&Props{})
	if err != nil {
		t.Fatalf("生成 schema 失败: %v", err)
	}
	var items []core.ControlSchema
	if err := json.Unmarshal(data, &items); err != nil {
		t.Fatalf("schema JSON 解析失败: %v", err)
	}
	var found bool
	for _, item := range items {
		if item.Key != "link" {
			continue
		}
		found = true
		if len(item.ShowIf) != 1 || item.ShowIf[0].Key != "clickAction" {
			t.Errorf("link 的 showIf 未序列化: %+v", item.ShowIf)
		}
	}
	if !found {
		t.Fatal("schema 里没有 link 控件")
	}
}

// 图片地址、CSS 滤镜、悬停缩放与 CMS 绑定全部由 schema 声明，且滑杆 0~100 全域合法。
func TestImageSourceAndMissingPanelsInSchema(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	src := controlByKey(t, controls, "src")
	if src.Kind != core.ControlMedia || src.Section != "content" || src.Label != "图片" {
		t.Fatalf("src 控件不符: %+v", src)
	}
	for _, c := range controls {
		if strings.HasPrefix(c.Key, "src.") {
			t.Fatalf("src 不应拆成子字段重复进 schema: %q", c.Key)
		}
	}

	for _, key := range []string{
		"filters.brightness", "filters.contrast", "filters.saturation",
		"filters.grayscale", "filters.blur",
	} {
		ctl := controlByKey(t, controls, key)
		if ctl.Kind != core.ControlSlider || ctl.Min != 0 || ctl.Max != 100 || ctl.Section != "style" || ctl.Label == "" {
			t.Errorf("滤镜控件 %s 不符合预期: %+v", key, ctl)
		}
	}

	for _, key := range []string{"hover.scale", "hover.restoreColor", "hover.duration"} {
		if ctl := controlByKey(t, controls, key); ctl.Label == "" || ctl.Section != "style" {
			t.Errorf("悬停控件 %s 缺少标签或分组错误: %+v", key, ctl)
		}
	}
	for _, key := range []string{"binding.field", "binding.fallback", "altBinding.field", "altBinding.fallback"} {
		if ctl := controlByKey(t, controls, key); ctl.Label == "" || ctl.Section != "content" {
			t.Errorf("绑定控件 %s 缺少标签或分组错误: %+v", key, ctl)
		}
	}

	// 验证滤镜滑杆在 0、50、100 下均可通过 ValidateSpec 与 validateExtra。
	for _, v := range []int{0, 1, 50, 100} {
		p := &Props{
			Src:     Sources{Desktop: "https://example.com/a.png"},
			Filters: Filters{Brightness: v, Contrast: v, Saturation: v, Grayscale: v, Blur: v},
			Hover:   Hover{Scale: "1.05", RestoreColor: true, Duration: "300ms"},
		}
		if err := core.ValidateSpec(p, "img1"); err != nil {
			t.Fatalf("滤镜值 %d 未通过 ValidateSpec: %v", v, err)
		}
		if err := validateExtra(p, "img1"); err != nil {
			t.Fatalf("滤镜值 %d 未通过 validateExtra: %v", v, err)
		}
	}
}
