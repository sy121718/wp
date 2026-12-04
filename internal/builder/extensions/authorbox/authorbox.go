package authorbox

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.authorBox"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"

	LayoutCard   = "card"
	LayoutInline = "inline"
)

type Props struct {
	DataMode string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前文章/档案页(无则兜底),default=static,sec=content,label=数据来源" l10n:"-"`
	Layout   string `json:"layout,omitempty" ct:"select,card=独立名片框,inline=简洁横排,default=card,sec=content,label=布局形态" l10n:"-"`

	Name     string `json:"name,omitempty" ct:"string,maxlen=60,sec=content,label=作者名称(或兜底)" l10n:"plain"`
	Role     string `json:"role,omitempty" ct:"string,maxlen=60,sec=content,label=头衔/职位" l10n:"plain"`
	Bio      string `json:"bio,omitempty" ct:"textarea,maxlen=400,sec=content,label=个人简介" l10n:"text"`
	Avatar   string `json:"avatar,omitempty" ct:"media,sec=content,label=作者头像" l10n:"-"`
	LinkURL  string `json:"linkUrl,omitempty" ct:"url,maxlen=200,sec=content,label=主页链接" l10n:"-"`
	LinkText string `json:"linkText,omitempty" ct:"string,maxlen=24,sec=content,label=主页链接文字" l10n:"plain"`

	ShowRole bool `json:"showRole,omitempty" ct:"bool,default=true,sec=content,label=显示头衔"`
	ShowBio  bool `json:"showBio,omitempty" ct:"bool,default=true,sec=content,label=显示简介"`

	BgColor     string             `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=名片背景色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=链接主色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=容器圆角" l10n:"-"`
	AvatarSize  string             `json:"avatarSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=头像尺寸" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "作者信息框",
		Hint:            "文章底部作者名片，含头像、头衔、简介与专栏主页跳转",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode": ModeStatic,
			"layout":   LayoutCard,
			"name":     "林深",
			"role":     "首席体验架构师",
			"bio":      "专注设计系统、独立站性能优化与高转化电商体验架构十年，持续分享产品工程化实践。",
			"avatar":   "/static/img/placeholder-card.svg",
			"linkUrl":  "/articles",
			"linkText": "查看全部文章",
			"showRole": true,
			"showBio":  true,
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectiveLayout(p) {
	case LayoutCard, LayoutInline:
	default:
		return fmt.Errorf("无效的布局形态 %q", p.Layout)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveLayout(p *Props) string {
	if p == nil || strings.TrimSpace(p.Layout) == "" {
		return LayoutCard
	}
	return strings.TrimSpace(p.Layout)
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

//go:embed authorbox.css
var authorCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	bg := "var(--sky-c-surface-muted, #f3f4f6)"
	border := "var(--sky-c-border, #e5e7eb)"
	accent := "var(--sky-c-primary, #2563eb)"
	radius := "var(--sky-radius-xl, 12px)"
	avatarSize := "64px"
	if p != nil {
		if v := strings.TrimSpace(p.BgColor); v != "" {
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
		if v := strings.TrimSpace(p.AvatarSize); v != "" {
			avatarSize = v
		}
	}
	vars := map[string]string{
		"bgColor":     bg,
		"borderColor": border,
		"accentColor": accent,
		"radius":      radius,
		"avatarSize":  avatarSize,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, authorCSS, vars); err != nil {
		panic(fmt.Sprintf("authorbox 组件样式解析失败: %v", err))
	}
}

//go:embed author_box.jet
var authorTemplate string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("author_box", authorTemplate)
}
