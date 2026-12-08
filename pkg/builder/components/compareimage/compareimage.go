// Package compareimage 实现前后对比滑块：拖动中间分隔线比较两张图。
//
// 语料来源 Motion Prompt #1-027（Before/after slider）：拖动分隔线看处理前后差异。
// 交互基座是覆盖全幅的原生 input[type=range]（键盘可达、触屏可拖），视觉层由
// 它的值驱动裁切位置；没有脚本时仍按初始位置渲染静态对比图。
package compareimage

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.compareimage"

// 默认值：高度取常见展示位，分隔线取表面色（在照片上靠阴影与把手描边辨认）。
const (
	defaultHeight = "420px"
	defaultHandle = "var(--sky-c-surface, #fff)"
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("compareimage", compareimageTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initCompareImages"}, Feats: []string{"data-compare-image"}, Source: enhanceJS,
		DeferViewport: true,
	})
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

// Translatable 声明可翻译字段：两张图的 alt 会随站点语言切换。
func (c *Component) Translatable() []string { return core.TranslatableOf(c.PropsSpec()) }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"initialPos": 50,
			"height":     defaultHeight,
			// 插入即合法：两张示例图缺一张都会被校验判为未完成。
			"beforeSrc": "/static/img/compare-before.svg",
			"afterSrc":  "/static/img/compare-after.svg",
		},
		// 两张图是作者内容：服务端不替作者补图，缺图由校验按未完成阻断发布。
		ContentKeys: []string{"beforeSrc", "afterSrc"},
		DisplayName: "前后对比", Hint: "拖动比较两张图",
	}
}

type Props struct {
	BeforeSrc string `json:"beforeSrc,omitempty" ct:"media,sec=content,label=处理前图片" l10n:"-"`

	AfterSrc string `json:"afterSrc,omitempty" ct:"media,sec=content,label=处理后图片" l10n:"-"`

	BeforeAlt string `json:"beforeAlt,omitempty" ct:"text,maxlen=200,sec=content,label=处理前描述" l10n:"text,maxRunes=200"`

	AfterAlt string `json:"afterAlt,omitempty" ct:"text,maxlen=200,sec=content,label=处理后描述" l10n:"text"`

	BeforeLabel string `json:"beforeLabel,omitempty" ct:"text,maxlen=30,sec=content,label=左图角标文字" l10n:"text"`

	AfterLabel string `json:"afterLabel,omitempty" ct:"text,maxlen=30,sec=content,label=右图角标文字" l10n:"text,maxRunes=30"`

	// InitialPos 是初始分隔位置（百分比）。BuildView 会把它夹紧到 0~100。
	InitialPos int `json:"initialPos,omitempty" ct:"slider,min=0,max=100,sec=content,label=初始分隔位置"`

	MaxWidth string `json:"maxWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=最大宽度(如 100%)" l10n:"-"`

	Height string `json:"height,omitempty" ct:"dimension,maxlen=20,sec=style,label=高度" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=圆角" l10n:"-"`

	HandleColor string `json:"handleColor,omitempty" ct:"color,maxlen=200,sec=style,label=分隔线颜色" l10n:"-"`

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
	srcs := []struct{ name, raw string }{
		{"处理前图片", p.BeforeSrc},
		{"处理后图片", p.AfterSrc},
	}
	// 非法协议优先于「缺图」返回：坏地址是硬错误，不能被 incomplete 吞掉。
	for _, s := range srcs {
		if v := strings.TrimSpace(s.raw); v != "" && !core.IsSafeURL(v) {
			return fmt.Errorf("节点 %s: %s含危险协议: %q", node.ID, s.name, s.raw)
		}
	}
	for _, s := range srcs {
		if strings.TrimSpace(s.raw) == "" {
			return fmt.Errorf("%w: 节点 %s: 前后对比需要处理前与处理后两张图片", core.ErrIncompleteNode, node.ID)
		}
	}
	return nil
}

func clampPos(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

//go:embed compareimage.css
var compareimageCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	// 自由文本的 CSS 值一律过白名单：一个手填的坏高度不值得拖垮整篇文档。
	height := strings.TrimSpace(p.Height)
	if height == "" || !core.IsSafeCSSValue(height) {
		height = defaultHeight
	}
	handle := strings.TrimSpace(p.HandleColor)
	if handle == "" || !core.IsSafeCSSValue(handle) {
		handle = defaultHandle
	}
	widthDecl := "min(100%, 720px)"
	if mw := strings.TrimSpace(p.MaxWidth); mw != "" && core.IsSafeCSSValue(mw) {
		if strings.HasSuffix(strings.ToLower(mw), "px") {
			widthDecl = "min(100%, " + mw + ")"
		} else {
			widthDecl = mw
		}
	}
	radius := "var(--sky-radius-md, 6px)"
	if r := strings.TrimSpace(p.Radius); r != "" && core.IsSafeCSSValue(r) {
		radius = r
	}
	hasLabels := strings.TrimSpace(p.BeforeLabel) != "" || strings.TrimSpace(p.AfterLabel) != ""

	vars := map[string]string{
		"width":      widthDecl,
		"height":     height,
		"radius":     radius,
		"handle":     handle,
		"has_labels": core.BoolVar(hasLabels),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, compareimageCSS, vars); err != nil {
		panic(fmt.Sprintf("compareimage 组件样式解析失败: %v", err))
	}
}

//go:embed compareimage.jet
var compareimageTemplate string

//go:embed assets/enhance.js
var enhanceJS string
