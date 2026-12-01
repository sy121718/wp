// Package skeleton 实现骨架屏：加载时用灰色形状占据内容位置。
//
// 语料来源 Motion Prompt #1-051（Skeleton screen）：占位形状保持内容轮廓，
// 避免加载完成时布局跳动。纯 CSS 微光扫描，无 JS。
package skeleton

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.skeleton"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("skeleton", skeletonTemplate)
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"lines": 3, "avatar": true},
		DisplayName:  "骨架屏", Hint: "加载占位",
	}
}

type Props struct {
	// Avatar 在左侧显示圆形头像占位。
	Avatar bool `json:"avatar,omitempty" ct:"bool,sec=content,label=头像占位"`

	Lines int `json:"lines,omitempty" ct:"int,min=1,max=8,sec=content,label=行数"`

	LineHeight int `json:"lineHeight,omitempty" ct:"int,min=8,max=40,sec=style,label=行高(px)"`

	Radius int `json:"radius,omitempty" ct:"int,min=0,max=24,sec=style,label=条块圆角(px)"`

	BaseColor string `json:"baseColor,omitempty" ct:"color,maxlen=200,sec=style,label=底色"`

	HighlightColor string `json:"highlightColor,omitempty" ct:"color,maxlen=200,sec=style,label=微光颜色"`

	// Shimmer 让占位块有微光扫过；减弱动效时由全局收口。
	Shimmer bool `json:"shimmer,omitempty" ct:"bool,sec=motion,label=微光动画"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 骨架屏为原子组件，不允许子节点", node.ID)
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
	return core.ValidateSpec(&p, node.ID)
}

func lineCount(p *Props) int {
	switch {
	case p.Lines <= 0:
		return 3
	case p.Lines > 8:
		return 8
	}
	return p.Lines
}

func lineHeight(p *Props) int {
	if p.LineHeight <= 0 {
		return 12
	}
	return p.LineHeight
}

func radiusOf(p *Props) int {
	if p.Radius < 0 {
		return 0
	}
	if p.Radius > 24 {
		return 24
	}
	if p.Radius == 0 {
		return 6
	}
	return p.Radius
}

//go:embed skeleton.css
var skeletonCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"line_height": fmt.Sprintf("%dpx", lineHeight(p)),
		"radius":      fmt.Sprintf("%dpx", radiusOf(p)),
		"base":        orDefault(p.BaseColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
		"shimmer":     core.BoolVar(p.Shimmer),
		"highlight":   orDefault(p.HighlightColor, "rgba(255,255,255,.35)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, skeletonCSS, vars); err != nil {
		panic(fmt.Sprintf("skeleton 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed skeleton.jet
var skeletonTemplate string
