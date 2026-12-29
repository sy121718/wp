package productnav

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productNav"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type Props struct {
	DataMode   string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前商品/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	HomeLabel  string `json:"homeLabel,omitempty" ct:"string,maxlen=24,sec=content,label=首页文案" l10n:"plain"`
	HomeURL    string `json:"homeUrl,omitempty" ct:"url,maxlen=200,sec=content,label=首页链接" l10n:"-"`
	ShowThumbs bool   `json:"showThumbs,omitempty" ct:"bool,default=true,sec=content,label=显示上下件缩略图"`

	DemoCategory  string `json:"demoCategory,omitempty" ct:"string,maxlen=40,showif=dataMode:static,sec=content,label=示例分类" l10n:"plain"`
	DemoTitle     string `json:"demoTitle,omitempty" ct:"string,maxlen=100,showif=dataMode:static,sec=content,label=示例商品名" l10n:"plain"`
	DemoPrevTitle string `json:"demoPrevTitle,omitempty" ct:"string,maxlen=100,showif=dataMode:static,sec=content,label=示例上一件标题" l10n:"plain"`
	DemoPrevThumb string `json:"demoPrevThumb,omitempty" ct:"media,showif=dataMode:static,sec=content,label=示例上一件缩略图" l10n:"-"`
	DemoNextTitle string `json:"demoNextTitle,omitempty" ct:"string,maxlen=100,showif=dataMode:static,sec=content,label=示例下一件标题" l10n:"plain"`
	DemoNextThumb string `json:"demoNextThumb,omitempty" ct:"media,showif=dataMode:static,sec=content,label=示例下一件缩略图" l10n:"-"`

	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停高亮色" l10n:"-"`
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
		DisplayName:     "商品面包屑导航",
		Hint:            "首页/分类/商品名路径面包屑与右对齐上下件缩略图快速切换",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":      ModeStatic,
			"homeLabel":     "首页",
			"homeUrl":       "/",
			"showThumbs":    true,
			"demoCategory":  "无线耳机",
			"demoTitle":     "Studio Pro 无线主动降噪头戴耳机",
			"demoPrevTitle": "AirBuds 真无线降噪耳机",
			"demoPrevThumb": "/static/img/compare-before.svg",
			"demoNextTitle": "Mini DAC 便携平衡耳放",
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

func safeHref(raw, fallback string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return fallback
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "data:") {
		return fallback
	}
	return u
}

//go:embed productnav.css
var pnvCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := "var(--sky-c-primary, #2563eb)"
	border := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-lg, 8px)"
	if p != nil {
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			border = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"accentColor": accent,
		"borderColor": border,
		"radius":      radius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, pnvCSS, vars); err != nil {
		core.ReportCSSCompileFailure("productnav", err)
	}
}

//go:embed product_nav.html
var pnvTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-pnv-thumb"})
	core.RegisterTemplate("product_nav", pnvTemplate)
}
