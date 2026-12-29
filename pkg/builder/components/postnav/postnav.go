package postnav

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.postNav"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type Props struct {
	DataMode  string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前文章/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	ShowThumb bool   `json:"showThumb,omitempty" ct:"bool,default=true,sec=content,label=显示缩略图"`
	PrevLabel string `json:"prevLabel,omitempty" ct:"string,maxlen=24,sec=content,label=上一篇引导词" l10n:"plain"`
	NextLabel string `json:"nextLabel,omitempty" ct:"string,maxlen=24,sec=content,label=下一篇引导词" l10n:"plain"`

	DemoPrevTitle string `json:"demoPrevTitle,omitempty" ct:"string,maxlen=120,showif=dataMode:static,sec=content,label=示例上一篇标题" l10n:"plain"`
	DemoPrevURL   string `json:"demoPrevUrl,omitempty" ct:"url,maxlen=200,showif=dataMode:static,sec=content,label=示例上一篇链接" l10n:"-"`
	DemoPrevThumb string `json:"demoPrevThumb,omitempty" ct:"media,showif=dataMode:static,sec=content,label=示例上一篇缩略图" l10n:"-"`
	DemoNextTitle string `json:"demoNextTitle,omitempty" ct:"string,maxlen=120,showif=dataMode:static,sec=content,label=示例下一篇标题" l10n:"plain"`
	DemoNextURL   string `json:"demoNextUrl,omitempty" ct:"url,maxlen=200,showif=dataMode:static,sec=content,label=示例下一篇链接" l10n:"-"`
	DemoNextThumb string `json:"demoNextThumb,omitempty" ct:"media,showif=dataMode:static,sec=content,label=示例下一篇缩略图" l10n:"-"`

	CardBg      string             `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停主色" l10n:"-"`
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
		DisplayName:     "上下篇导航",
		Hint:            "文章末尾前一篇/后一篇双栏卡片导航，支持缩略图与空态自适应",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":      ModeStatic,
			"showThumb":     true,
			"prevLabel":     "上一篇",
			"nextLabel":     "下一篇",
			"demoPrevTitle": "设计令牌体系如何统一多终端视觉质感",
			"demoPrevUrl":   "/articles/design-tokens",
			"demoPrevThumb": "/static/img/placeholder-card.svg",
			"demoNextTitle": "静态发布引擎与动态交互区域的边界实践",
			"demoNextUrl":   "/articles/static-publishing",
			"demoNextThumb": "/static/img/compare-after.svg",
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

func safeHref(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "data:") {
		return ""
	}
	return u
}

//go:embed postnav.css
var postNavCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	bg := "var(--sky-c-surface, #fff)"
	border := "var(--sky-c-border, #e5e7eb)"
	accent := "var(--sky-c-primary, #2563eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.CardBg); v != "" {
			bg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			border = v
		}
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"cardBg":      bg,
		"borderColor": border,
		"accentColor": accent,
		"radius":      radius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, postNavCSS, vars); err != nil {
		core.ReportCSSCompileFailure("postnav", err)
	}
}

//go:embed post_nav.html
var postNavTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-pnav-title", "image": "sky-pnav-thumb"})
	core.RegisterTemplate("post_nav", postNavTemplate)
}
