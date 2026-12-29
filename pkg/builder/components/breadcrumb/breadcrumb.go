package breadcrumb

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.breadcrumb"

const maxItems = 20

const maxLabelLen = 60

const defaultSeparator = "/"

const defaultGap = "8px"

const (
	defaultColor          = "var(--sky-c-text-muted, #6b7280)"
	defaultHoverColor     = "var(--sky-c-primary, #2563eb)"
	defaultActiveColor    = "var(--sky-c-text, #18181b)"
	defaultSeparatorColor = "var(--sky-c-text-muted, #6b7280)"
)

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`

	URL string `json:"url,omitempty" l10n:"-"`
}

type Props struct {
	HomeLabel string `json:"homeLabel,omitempty" ct:"text,maxlen=60,sec=content,label=首页文案" l10n:"text"`

	Items []Item `json:"items,omitempty"`

	HideHome bool `json:"hideHome,omitempty" ct:"bool,sec=content,label=隐藏首页项"`

	JSONLD bool `json:"jsonLd,omitempty" ct:"bool,sec=content,label=输出 BreadcrumbList 结构化数据"`

	Separator string `json:"separator,omitempty" ct:"safe,maxlen=8,sec=style,label=分隔符" l10n:"-"`

	Color          string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=链接色" l10n:"-"`
	HoverColor     string `json:"hoverColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停色" l10n:"-"`
	ActiveColor    string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前项色" l10n:"-"`
	SeparatorColor string `json:"separatorColor,omitempty" ct:"color,maxlen=200,sec=style,label=分隔符色" l10n:"-"`
	FontSize       string `json:"fontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=字号" l10n:"-"`
	Gap            string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=style,label=项间距" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items",
		Field:    "label",
		Noun:     "层级",
		Label:    "层级名称",
		AddText:  "+ 手工指定面包屑层级",
		Extra: []core.RepeaterExtra{
			{Key: "url", Label: "链接（末项留空表示当前页）", Kind: "text"},
		},
		Plain: true,
	}
}

var Widget = Component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			DisplayName:     "面包屑",
			Hint:            "当前页层级（自动按路径派生或手工指定）",
			PaletteCategory: core.PaletteCategoryBasic,
			TypeName:        Type,
			ValidateExtra:   validateExtra,
		},
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if len(p.Items) > maxItems {
		return fmt.Errorf("面包屑层级过多（上限 %d 项）", maxItems)
	}
	for i, it := range p.Items {
		label := strings.TrimSpace(it.Label)
		if label == "" {
			return fmt.Errorf("第 %d 个面包屑项缺少文字", i+1)
		}
		if len([]rune(label)) > maxLabelLen {
			return fmt.Errorf("第 %d 个面包屑项文字过长（上限 %d 字符）", i+1, maxLabelLen)
		}
		if u := strings.TrimSpace(it.URL); u != "" {
			if len(u) > 300 || !core.IsSafeURL(u) {
				return fmt.Errorf("第 %d 个面包屑项链接非法: %q", i+1, u)
			}
		}
	}

	if p.HideHome && len(p.Items) == 0 {
		return fmt.Errorf("隐藏首页项时必须手工提供面包屑层级（否则没有可显示的层级）")
	}
	return nil
}

func effectiveValue(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed breadcrumb.css
var breadcrumbCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"color":          effectiveValue(p.Color, defaultColor),
		"hoverColor":     effectiveValue(p.HoverColor, defaultHoverColor),
		"activeColor":    effectiveValue(p.ActiveColor, defaultActiveColor),
		"separatorColor": effectiveValue(p.SeparatorColor, defaultSeparatorColor),
		"fontSize":       p.FontSize,
		"gap":            effectiveValue(p.Gap, defaultGap),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, breadcrumbCSS, vars); err != nil {

		core.ReportCSSCompileFailure("breadcrumb", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"text": "sky-breadcrumb-text"})
	core.RegisterTemplate("breadcrumb", breadcrumbTemplate)
}

//go:embed breadcrumb.html
var breadcrumbTemplate string
