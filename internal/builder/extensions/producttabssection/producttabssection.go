package producttabssection

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productTabsSection"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"

	NavUnderline = "underline"
	NavPills     = "pills"
	NavAccordion = "accordion"

	SourceCustom      = "custom"
	SourceDescription = "description"
	SourceSpecs       = "specs"
)

type ProductTabItem struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title   string `json:"title,omitempty" l10n:"-"`
	Source  string `json:"source,omitempty" l10n:"-"`
	Content string `json:"content,omitempty" l10n:"-"`
}

type Props struct {
	DataMode        string           `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前商品/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	NavStyle        string           `json:"navStyle,omitempty" ct:"select,underline=下划线页签,pills=胶囊页签,accordion=手风琴折叠,default=underline,sec=content,label=切换形态" l10n:"-"`
	StickyNav       bool             `json:"stickyNav,omitempty" ct:"bool,default=false,sec=content,label=吸顶页签栏"`
	MobileAccordion bool             `json:"mobileAccordion,omitempty" ct:"bool,default=true,sec=content,label=手机端自动变手风琴"`
	Tabs            []ProductTabItem `json:"tabs,omitempty"`

	ActiveColor string             `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=激活主色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	PanelBg     string             `json:"panelBg,omitempty" ct:"color,maxlen=200,sec=style,label=内容区底色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=内容区圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "tabs",
		Field:    "title",
		Noun:     "选项卡",
		Label:    "标签标题",
		AddText:  "+ 添加详情选项卡",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{
				Key:   "source",
				Label: "内容来源",
				Kind:  "select",
				Options: []core.RepeaterOption{
					{Value: SourceCustom, Label: "自定义富文本"},
					{Value: SourceDescription, Label: "绑定当前商品详情"},
					{Value: SourceSpecs, Label: "绑定当前商品参数"},
				},
			},
			{
				Key:      "content",
				Label:    "自定义正文",
				Kind:     "richtext",
				ShowWhen: &core.RepeaterShowWhen{Key: "source", Values: []string{"custom"}},
			},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商品详情选项卡",
		Hint:            "产品说明、规格参数与售后政策分栏或折叠切换，支持自动绑定当前商品详情与参数",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":        ModeStatic,
			"navStyle":        NavUnderline,
			"stickyNav":       false,
			"mobileAccordion": true,
			"tabs": []any{
				map[string]any{"title": "商品详情", "source": SourceDescription, "content": "<p>高精度声学腔体与严苛品控工艺，呈现细节丰富的自然听感。</p>"},
				map[string]any{"title": "规格参数", "source": SourceSpecs, "content": "<p>频响范围 10Hz - 40kHz · 阻抗 32Ω · 净重 240g。</p>"},
				map[string]any{"title": "包装与售后", "source": SourceCustom, "content": "<p>包装清单：耳机主机、便携收纳盒、Type-C 充电线及 2 年质保凭证。</p>"},
			},
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectiveNavStyle(p) {
	case NavUnderline, NavPills, NavAccordion:
	default:
		return fmt.Errorf("无效的切换形态 %q", p.NavStyle)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveNavStyle(p *Props) string {
	if p == nil || strings.TrimSpace(p.NavStyle) == "" {
		return NavUnderline
	}
	return strings.TrimSpace(p.NavStyle)
}

//go:embed producttabssection.css
var tabsCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	active := "var(--sky-c-primary, #2563eb)"
	border := "var(--sky-c-border, #e5e7eb)"
	panelBg := "var(--sky-c-surface, #fff)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.ActiveColor); v != "" {
			active = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			border = v
		}
		if v := strings.TrimSpace(p.PanelBg); v != "" {
			panelBg = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"activeColor": active,
		"borderColor": border,
		"panelBg":     panelBg,
		"radius":      radius,
		"sticky":      core.BoolVar(p != nil && p.StickyNav),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, tabsCSS, vars); err != nil {
		panic(fmt.Sprintf("producttabssection 组件样式解析失败: %v", err))
	}
}

//go:embed product_tabs_section.jet
var tabsTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("product_tabs_section", tabsTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initProductTabsSections"},
		Feats:  []string{"data-product-tabs"},
		Source: enhanceJS,
	})
}
