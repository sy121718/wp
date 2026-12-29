// Package avatarstack 实现悬停展开头像堆叠组件（纯 CSS 波浪错峰展开与气泡提示，零 JS）。
package avatarstack

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.avatarstack"

const maxItems = 12

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-av-circle", "caption": "sky-av-caption"})
	core.RegisterTemplate("avatarstack", componentTemplate)
}

type component struct{ core.Atom[Props] }

func (component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		Type:     Type,
		AlignKey: "items",
		Field:    "name",
		Noun:     "成员",
		Label:    "姓名",
		AddText:  "+ 添加成员",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "initials", Label: "缩写", Kind: "text"},
			{Key: "role", Label: "角色/头衔", Kind: "text"},
			{Key: "imageUrl", Label: "头像图片", Kind: "media"},
		},
	}
}

// Widget 是头像堆叠组件契约。
var Widget = component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			TypeName:        Type,
			DisplayName:     "头像堆叠",
			Hint:            "悬停展开波浪头像组",
			PaletteCategory: core.PaletteCategoryContent,
			PaletteIcon:     "component",
			PaletteKeywords: []string{"头像", "堆叠", "团队", "成员", "avatar", "stack", "team"},
			DefaultProps: map[string]any{
				"items": []any{
					map[string]any{"name": "林晓", "initials": "L", "role": "交互设计"},
					map[string]any{"name": "陈默", "initials": "C", "role": "架构前端"},
					map[string]any{"name": "周然", "initials": "Z", "role": "动效工程"},
				},
				"extraCount":  5,
				"caption":     "8 人正在查看",
				"showLiveDot": true,
				"size":        "md",
				"align":       "center",
			},
			ContentKeys:   []string{"items", "caption"},
			Cacheable:     true,
			ValidateExtra: validateExtra,
		},
	},
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Name string `json:"name,omitempty" ct:"text,maxlen=60,sec=content,label=姓名" l10n:"plain"`

	Initials string `json:"initials,omitempty" ct:"safe,maxlen=6,sec=content,label=缩写" l10n:"plain"`

	Role string `json:"role,omitempty" ct:"text,maxlen=60,sec=content,label=角色/头衔" l10n:"plain"`

	ImageURL string `json:"imageUrl,omitempty" ct:"media,maxlen=500,sec=content,label=头像图片" l10n:"-"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	ExtraCount int `json:"extraCount,omitempty" ct:"int,min=0,max=9999,sec=content,label=额外人数(+N)"`

	Caption string `json:"caption,omitempty" ct:"text,maxlen=100,sec=content,label=补充说明" l10n:"plain"`

	ShowLiveDot bool `json:"showLiveDot,omitempty" ct:"bool,sec=content,label=显示在线脉冲点"`

	Size string `json:"size,omitempty" ct:"select,sm=紧凑(36px),md=标准(44px),lg=醒目(54px),default=md,sec=style,label=头像尺寸" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=在线点与高亮色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 头像堆叠至少需要 1 个成员", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("头像堆叠最多 %d 个成员", maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Name) == "" && strings.TrimSpace(it.Initials) == "" {
			return fmt.Errorf("第 %d 个成员缺少姓名或缩写", i+1)
		}
	}
	switch strings.TrimSpace(p.Size) {
	case "", "sm", "md", "lg":
	default:
		return fmt.Errorf("无效的头像尺寸: %q", p.Size)
	}
	switch strings.TrimSpace(p.Align) {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("无效的对齐方式: %q", p.Align)
	}
	return nil
}

//go:embed avatarstack.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	sizePx, overlapPx, fontPx := "44px", "-12px", "15px"
	switch strings.TrimSpace(p.Size) {
	case "sm":
		sizePx, overlapPx, fontPx = "36px", "-10px", "13px"
	case "lg":
		sizePx, overlapPx, fontPx = "54px", "-15px", "18px"
	}

	alignJustify := "center"
	switch strings.TrimSpace(p.Align) {
	case "left":
		alignJustify = "flex-start"
	case "right":
		alignJustify = "flex-end"
	}

	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-success, #16a34a)"
	}

	vars := map[string]string{
		"size":    sizePx,
		"overlap": overlapPx,
		"font":    fontPx,
		"align":   alignJustify,
		"accent":  accent,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("avatarstack", err)
	}
}

//go:embed avatarstack.html
var componentTemplate string
