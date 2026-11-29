package expandsearch

import (
	_ "embed"
	"fmt"

	"go_wp/pkg/builder/core"
)

// Type 是展开搜索框的组件类型名。
const Type = "core.expandsearch"

// 缺省几何与时长：没有脚本时输入框始终可见，这两项只决定展开后的外观与过渡速度。
const (
	defaultWidth    = "320px"
	defaultDuration = 450
	maxDuration     = 5000
)

// Props 是展开搜索框的可编辑属性。
type Props struct {
	// Placeholder 是输入框的占位提示；可见中文由模板通过 t 取词，这里只存作者填写的文本。
	Placeholder string `json:"placeholder,omitempty" ct:"text,maxlen=200,sec=content,label=占位提示"`

	// Width 是展开后输入框的宽度，接受任意安全的 CSS 尺寸值。
	Width string `json:"width,omitempty" ct:"dimension,maxlen=30,sec=style,label=展开宽度"`

	// Duration 是展开过渡时长（毫秒），0 表示用缺省值。
	Duration int `json:"duration,omitempty" ct:"int,min=0,max=5000,sec=motion,label=展开时长(ms)"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

// Widget 按现有简单组件的 Atom 形态注册；校验放在 ValidateExtra 里。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "展开搜索框",
		Hint:            "点击展开的搜索输入",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"width":    defaultWidth,
			"duration": defaultDuration,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

// validateExtra 校验属性取值：宽度必须是安全 CSS 值，时长不能为负。
func validateExtra(p *Props, nodeID string) error {
	if p.Width != "" && !core.IsSafeCSSValue(p.Width) {
		return fmt.Errorf("节点 %s: 展开宽度值非法: %q", nodeID, p.Width)
	}
	if p.Duration < 0 {
		return fmt.Errorf("节点 %s: 展开时长不能为负: %d", nodeID, p.Duration)
	}
	if p.Duration > maxDuration {
		return fmt.Errorf("节点 %s: 展开时长不能超过 %d 毫秒: %d", nodeID, maxDuration, p.Duration)
	}
	return nil
}

// effectiveWidth 给出真正写进 CSS 的宽度：空值回落到缺省宽度。
func effectiveWidth(p *Props) string {
	if p.Width == "" {
		return defaultWidth
	}
	return p.Width
}

// effectiveDuration 给出真正写进属性与 CSS 的时长：非正数回落到缺省时长。
func effectiveDuration(p *Props) int {
	if p.Duration <= 0 {
		return defaultDuration
	}
	return p.Duration
}

//go:embed expandsearch.css
var expandsearchCSS string

//go:embed assets/enhance.js
var enhanceJS string

// compileCSS 把组件样式编译进当前渲染上下文的样式桶。
func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"width":    effectiveWidth(p),
		"duration": fmt.Sprintf("%dms", effectiveDuration(p)),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, expandsearchCSS, vars); err != nil {
		panic(fmt.Sprintf("expandsearch 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("expandsearch", expandsearchTemplate)

	// 触发特征只挂在根元素上；页面未使用本组件时这段脚本不会进产物。
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initExpandSearches"},
		Feats:  []string{"data-expandsearch"},
		Source: enhanceJS,
	})
}

//go:embed expandsearch.jet
var expandsearchTemplate string
