// Package scramble 实现文字解码标题组件：视口触发字符逐个落定解码与多词轮播。
package scramble

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.scramble"

const maxPhrases = 12

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("scramble", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initScramble"},
		Feats:         []string{"data-scramble"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是文字解码组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "文字解码",
		Hint:            "视口触发字符解码标题",
		PaletteCategory: core.PaletteCategoryTypography,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"文字", "解码", "标题", "scramble", "decode", "typing"},
		DefaultProps: map[string]any{
			"phrases":    "灵动交互\n克制秩序\n即时响应",
			"tag":        "h2",
			"speedMs":    700,
			"intervalMs": 2800,
			"loop":       true,
			"showCursor": true,
			"align":      "center",
		},
		ContentKeys:   []string{"phrases"},
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(n *core.Node, ids map[string]bool) error {
	return Widget.Validate(n, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Phrases string `json:"phrases,omitempty" ct:"textarea,maxlen=400,sec=content,label=解码词组(每行一条)" l10n:"plain"`

	Tag string `json:"tag,omitempty" ct:"select,h1=H1 大标题,h2=H2 标题,h3=H3 小标题,p=段落,span=行内,default=h2,sec=content,label=语义标签" l10n:"-"`

	SpeedMs int `json:"speedMs,omitempty" ct:"int,min=200,max=4000,sec=content,label=单次解码时长(ms)"`

	IntervalMs int `json:"intervalMs,omitempty" ct:"int,min=800,max=15000,sec=content,label=多词轮播间隔(ms)"`

	Loop bool `json:"loop,omitempty" ct:"bool,sec=content,label=多词循环播放"`

	ShowCursor bool `json:"showCursor,omitempty" ct:"bool,sec=style,label=显示解码光标"`

	Mode string `json:"mode,omitempty" ct:"select,=字符解码,scramble=字符解码,roll=垂直滚动切换,fade=淡入淡出切换,default=,sec=content,label=切换方式" l10n:"-"`

	FontSize string `json:"fontSize,omitempty" ct:"dimension,maxlen=30,sec=style,label=字号" l10n:"-"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=乱码高亮色" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func splitPhrases(raw string) []string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		s := strings.TrimSpace(line)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func validateExtra(p *Props, nodeID string) error {
	phrases := splitPhrases(p.Phrases)
	if len(phrases) == 0 {
		return fmt.Errorf("%w: 文字解码至少需要一条词组", core.ErrIncompleteNode)
	}
	if len(phrases) > maxPhrases {
		return fmt.Errorf("文字解码最多 %d 条词组", maxPhrases)
	}
	switch strings.TrimSpace(p.Tag) {
	case "", "h1", "h2", "h3", "p", "span":
	default:
		return fmt.Errorf("无效的语义标签: %q", p.Tag)
	}
	switch strings.TrimSpace(p.Align) {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("无效的对齐方式: %q", p.Align)
	}
	switch strings.TrimSpace(p.Mode) {
	case "", "scramble", "roll", "fade":
	default:
		return fmt.Errorf("无效的切换方式: %q", p.Mode)
	}
	return nil
}

//go:embed scramble.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	color := strings.TrimSpace(p.Color)
	if color == "" {
		color = "var(--sky-c-text, #111827)"
	}
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}
	fontSize := strings.TrimSpace(p.FontSize)
	if fontSize == "" {
		switch strings.TrimSpace(p.Tag) {
		case "h1":
			fontSize = "clamp(1.85rem, 4vw, 2.75rem)"
		case "h3":
			fontSize = "1.35rem"
		case "p", "span":
			fontSize = "1rem"
		default:
			fontSize = "clamp(1.45rem, 3vw, 2.1rem)"
		}
	}
	align := strings.TrimSpace(p.Align)
	if align == "" {
		align = "center"
	}

	vars := map[string]string{
		"color":    color,
		"accent":   accent,
		"fontSize": fontSize,
		"align":    align,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("scramble", err)
	}
}

//go:embed scramble.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
