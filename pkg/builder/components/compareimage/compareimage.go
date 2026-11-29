// Package compareimage 实现前后对比滑块：拖动中间分隔线比较两张图。
//
// 语料来源 Motion Prompt #1-027（Before/after slider）：拖动分隔线看处理前后差异。
// 无障碍基座是覆盖全宽的 input[type=range]（原生键盘可达、可触屏拖动）。
package compareimage

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.compareimage"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("compareimage", compareimageTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initCompareImages"}, Feats: []string{"data-compare-image"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

// Translatable 声明可翻译字段：两张图的 alt 是会随站点语言切换的文案。
func (c *Component) Translatable() []string { return []string{"beforeAlt", "afterAlt"} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"initialPos": 50, "height": "420px",
			// 两张示例图：没有它们拖进组件库即校验失败。
			"beforeSrc": "/static/img/compare-before.jpg",
			"afterSrc":  "/static/img/compare-after.jpg",
		},
		DisplayName: "前后对比", Hint: "拖动比较两张图",
	}
}

type Props struct {
	BeforeSrc string `json:"beforeSrc,omitempty" ct:"media,sec=content,label=处理前图片"`

	AfterSrc string `json:"afterSrc,omitempty" ct:"media,sec=content,label=处理后图片"`

	BeforeAlt string `json:"beforeAlt,omitempty" ct:"text,maxlen=120,sec=content,label=处理前描述"`

	AfterAlt string `json:"afterAlt,omitempty" ct:"text,maxlen=120,sec=content,label=处理后描述"`

	InitialPos int `json:"initialPos,omitempty" ct:"slider,min=0,max=100,sec=content,label=初始分隔位置"`

	Height string `json:"height,omitempty" ct:"dimension,maxlen=20,sec=style,label=高度"`

	HandleColor string `json:"handleColor,omitempty" ct:"color,maxlen=200,sec=style,label=分隔线颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 前后对比为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	for name, u := range map[string]string{"处理前图片": p.BeforeSrc, "处理后图片": p.AfterSrc} {
		if v := strings.TrimSpace(u); v != "" && !core.IsSafeURL(v) {
			return fmt.Errorf("节点 %s: %s 含危险协议: %q", node.ID, name, u)
		}
	}
	if strings.TrimSpace(p.BeforeSrc) == "" || strings.TrimSpace(p.AfterSrc) == "" {
		return fmt.Errorf("%w: 节点 %s: 前后对比需要两张图片", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

func initialPos(p *Props) int {
	if p.InitialPos <= 0 {
		return 50
	}
	if p.InitialPos > 100 {
		return 100
	}
	return p.InitialPos
}

//go:embed compareimage.css
var compareimageCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"height": orDefault(p.Height, "420px"),
		"handle": orDefault(p.HandleColor, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, compareimageCSS, vars); err != nil {
		panic(fmt.Sprintf("compareimage 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed compareimage.jet
var compareimageTemplate string

//go:embed assets/enhance.js
var enhanceJS string
