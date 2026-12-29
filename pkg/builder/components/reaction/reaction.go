// Package reaction 实现连击表情回应组件：点击胶囊累加回应数、显示连击倍率并释放微粒子动画。
package reaction

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.reaction"

const maxItems = 10

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"icon": "sky-react-emoji", "label": "sky-react-label", "value": "sky-react-count"})
	core.RegisterTemplate("reaction", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initReaction"},
		Feats:         []string{"data-reaction"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type component struct{ core.Atom[Props] }

func (component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		Type:     Type,
		AlignKey: "items",
		Field:    "label",
		Noun:     "表情项",
		Label:    "名称",
		AddText:  "+ 添加表情",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "emoji", Label: "表情符号", Kind: "text"},
			{Key: "count", Label: "初始计数", Kind: "number"},
		},
	}
}

// Widget 是连击表情回应组件契约。
var Widget = component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			TypeName:        Type,
			DisplayName:     "连击表情回应",
			Hint:            "连击倍率与粒子表情胶囊",
			PaletteCategory: core.PaletteCategoryMarketing,
			PaletteIcon:     "component",
			PaletteKeywords: []string{"表情", "点赞", "连击", "鼓掌", "reaction", "emoji", "clap"},
			DefaultProps: map[string]any{
				"items": []any{
					map[string]any{"emoji": "👏", "label": "赞赏", "count": 42},
					map[string]any{"emoji": "🔥", "label": "惊艳", "count": 28},
					map[string]any{"emoji": "✨", "label": "灵感", "count": 19},
					map[string]any{"emoji": "❤️", "label": "喜欢", "count": 35},
				},
				"maxCombo":  20,
				"showLabel": true,
				"showTotal": true,
				"align":     "center",
			},
			ContentKeys:   []string{"items"},
			Cacheable:     true,
			ValidateExtra: validateExtra,
		},
	},
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Emoji string `json:"emoji,omitempty" ct:"text,maxlen=16,sec=content,label=表情符号" l10n:"-"`

	Label string `json:"label,omitempty" ct:"text,maxlen=30,sec=content,label=文字标签" l10n:"plain"`

	Count int `json:"count,omitempty" ct:"int,min=0,max=999999,sec=content,label=初始计数"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	MaxCombo int `json:"maxCombo,omitempty" ct:"int,min=1,max=99,sec=content,label=单人连击上限"`

	ShowLabel bool `json:"showLabel,omitempty" ct:"bool,sec=content,label=显示文字标签"`

	ShowTotal bool `json:"showTotal,omitempty" ct:"bool,sec=content,label=显示总回应数"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中主色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 连击表情回应至少需要 1 个表情项", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("连击表情回应最多 %d 个表情项", maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Emoji) == "" && strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("第 %d 个表情项缺少表情符号或文字标签", i+1)
		}
		if it.Count < 0 {
			return fmt.Errorf("第 %d 个表情项初始计数不能为负", i+1)
		}
	}
	switch strings.TrimSpace(p.Align) {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("无效的对齐方式: %q", p.Align)
	}
	return nil
}

//go:embed reaction.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}
	alignJustify := "center"
	switch strings.TrimSpace(p.Align) {
	case "left":
		alignJustify = "flex-start"
	case "right":
		alignJustify = "flex-end"
	}
	vars := map[string]string{
		"accent": accent,
		"align":  alignJustify,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("reaction", err)
	}
}

//go:embed reaction.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
