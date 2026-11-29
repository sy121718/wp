// Package segmented 实现分段控制器：一组相连按钮切换视图。
//
// 语料来源 Motion Prompt #1-022（Segmented control）：选中背景 0.25 秒
// easeInOutCubic 滑到新位置，文字随之变白。真实可点，切换即生效。
package segmented

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.segmented"

const maxItems = 8

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("segmented", segmentedTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initSegmented"}, Feats: []string{"data-segmented"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"activeIndex": 0,
			"items": []any{
				map[string]any{"label": "日"},
				map[string]any{"label": "周"},
				map[string]any{"label": "月"},
			},
		},
		DisplayName: "分段控制器", Hint: "视图切换按钮组",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{AlignKey: "items", Field: "label", Noun: "分段", Label: "名称", AddText: "+ 添加分段", Plain: true}
}

type Item struct {
	Label string `json:"label,omitempty"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	ActiveIndex int `json:"activeIndex,omitempty" ct:"int,min=0,max=7,sec=content,label=默认选中"`

	Size string `json:"size,omitempty" ct:"select,sm=小,md=中,lg=大,default=md,sec=style,label=尺寸"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	TrackColor string `json:"trackColor,omitempty" ct:"color,maxlen=200,sec=style,label=底座颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 分段控制器为原子组件，不允许子节点", node.ID)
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
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 节点 %s: 分段控制器至少需要一个分段", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 分段最多 %d 个", node.ID, maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个分段缺少名称", node.ID, i+1)
		}
	}
	return nil
}

func activeIndex(p *Props) int {
	if p.ActiveIndex < 0 {
		return 0
	}
	if p.ActiveIndex >= len(p.Items) {
		if len(p.Items) == 0 {
			return 0
		}
		return len(p.Items) - 1
	}
	return p.ActiveIndex
}

//go:embed segmented.css
var segmentedCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	size := p.Size
	if size == "" {
		size = "md"
	}
	pad, fs, h := "7px 16px", "13px", "36px"
	switch size {
	case "sm":
		pad, fs, h = "5px 12px", "12px", "30px"
	case "lg":
		pad, fs, h = "9px 22px", "15px", "44px"
	}
	vars := map[string]string{
		"pad": pad, "fs": fs, "h": h,
		"active": orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"track":  orDefault(p.TrackColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, segmentedCSS, vars); err != nil {
		panic(fmt.Sprintf("segmented 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed segmented.jet
var segmentedTemplate string

//go:embed assets/enhance.js
var enhanceJS string
