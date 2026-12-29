package quote

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.quote"

const (
	AlignLeft   = "left"
	AlignCenter = "center"
)

type Props struct {
	Text string `json:"text,omitempty" ct:"richtext,maxlen=1000,sec=content,label=引用内容" l10n:"html"`

	Author string `json:"author,omitempty" ct:"text,maxlen=100,sec=content,label=作者" l10n:"text"`

	Role string `json:"role,omitempty" ct:"text,maxlen=100,sec=content,label=头衔/公司" l10n:"text"`

	Avatar string `json:"avatar,omitempty" ct:"media,sec=content,label=作者头像" l10n:"-"`

	Rating int `json:"rating,omitempty" ct:"int,min=0,max=5,sec=content,label=星级(0不显示)"`

	Source string `json:"source,omitempty" ct:"text,maxlen=500,sec=content,label=出处链接" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,sec=style,label=对齐" l10n:"-"`

	ShowQuoteIcon bool `json:"showQuoteIcon,omitempty" ct:"bool,sec=style,label=显示装饰引号"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框/竖线颜色" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "引用",
		Hint:            "引用块",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text":   "引用一段有力量的话。",
			"author": "作者名",
			"align":  "left",
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.Text == "" {
		return fmt.Errorf("必须提供引用内容")
	}
	if p.Source != "" && !core.IsSafeURL(p.Source) {
		return fmt.Errorf("出处链接协议非法: %q", p.Source)
	}
	if a := strings.TrimSpace(p.Avatar); a != "" && !core.IsSafeURL(a) {
		return fmt.Errorf("头像地址协议非法: %q", p.Avatar)
	}
	if p.Rating < 0 || p.Rating > 5 {
		return fmt.Errorf("星级需在 0~5 之间: %d", p.Rating)
	}
	if p.Radius != "" && !core.IsSafeCSSValue(p.Radius) {
		return fmt.Errorf("无效的圆角: %q", p.Radius)
	}
	return nil
}

//go:embed quote.css
var quoteCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	hasExtraMeta := strings.TrimSpace(p.Role) != "" || strings.TrimSpace(p.Avatar) != ""
	vars := map[string]string{
		"center":       core.BoolVar(p.Align == AlignCenter),
		"card_bg":      strings.TrimSpace(p.CardBg),
		"border_color": strings.TrimSpace(p.BorderColor),
		"radius":       strings.TrimSpace(p.Radius),
		"has_icon":     core.BoolVar(p.ShowQuoteIcon),
		"has_rating":   core.BoolVar(p.Rating > 0),
		"has_meta":     core.BoolVar(hasExtraMeta),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, quoteCSS, vars); err != nil {
		core.ReportCSSCompileFailure("quote", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"text": "sky-quote-text"})
	core.RegisterTemplate("quote", quoteTemplate)
}

//go:embed quote.html
var quoteTemplate string
