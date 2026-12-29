package articletoc

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.articleToc"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type TocItem struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type Props struct {
	DataMode  string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前文章/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	Heading   string `json:"heading,omitempty" ct:"string,maxlen=30,sec=content,label=目录标题" l10n:"plain,maxRunes=30"`
	Sticky    bool   `json:"sticky,omitempty" ct:"bool,default=true,sec=content,label=桌面端吸顶"`
	MaxDepth  int    `json:"maxDepth,omitempty" ct:"select,2=仅 H2,3=H2-H3,4=H2-H4,default=3,sec=content,label=收录深度"`
	DemoItems string `json:"demoItems,omitempty" ct:"textarea,maxlen=800,showif=dataMode:static,sec=content,label=示例目录(标题每行一项)" l10n:"-"`

	BgColor     string             `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=面板背景色" l10n:"-"`
	ActiveColor string             `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前高亮色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "文章目录",
		Hint:            "自动解析正文 H2-H4 锚点，支持吸顶、Scroll-Spy 高亮与移动端折叠",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":  ModeStatic,
			"heading":   "文章目录",
			"sticky":    true,
			"maxDepth":  3,
			"demoItems": "引言：为什么需要信息层次\n视觉留白与阅读节奏\n响应式断点的工程实现\n总结与落地建议",
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveMaxDepth(p *Props) int {
	if p == nil || p.MaxDepth < 2 || p.MaxDepth > 4 {
		return 3
	}
	return p.MaxDepth
}

//go:embed articletoc.css
var tocCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	bg := "var(--sky-c-surface, #fff)"
	active := "var(--sky-c-primary, #2563eb)"
	border := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.BgColor); v != "" {
			bg = v
		}
		if v := strings.TrimSpace(p.ActiveColor); v != "" {
			active = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			border = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"bgColor":     bg,
		"activeColor": active,
		"borderColor": border,
		"radius":      radius,
		"sticky":      core.BoolVar(p != nil && p.Sticky),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, tocCSS, vars); err != nil {
		core.ReportCSSCompileFailure("articletoc", err)
	}
}

//go:embed article_toc.html
var tocTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-atoc-head"})
	core.RegisterTemplate("article_toc", tocTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initArticleTocs"},
		Feats:  []string{"data-article-toc"},
		Source: enhanceJS,
	})
}
