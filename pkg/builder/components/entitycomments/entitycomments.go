package entitycomments

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.entityComments"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type Props struct {
	DataMode          string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前内容页(自动关联实体),default=static,sec=content,label=数据来源" l10n:"-"`
	Heading           string `json:"heading,omitempty" ct:"string,maxlen=40,sec=content,label=评论区标题" l10n:"plain"`
	Placeholder       string `json:"placeholder,omitempty" ct:"string,maxlen=100,sec=content,label=输入框占位提示" l10n:"plain"`
	PageSize          int    `json:"pageSize,omitempty" ct:"int,min=1,max=50,default=10,sec=content,label=每页评论条数"`
	EntityType        string `json:"entityType,omitempty" ct:"select,=自动识别,article=文章,product=商品,default=,sec=content,label=目标实体类型" l10n:"-"`
	EntityID          string `json:"entityId,omitempty" ct:"string,maxlen=64,sec=content,label=指定实体ID(留空自动识别)" l10n:"-"`
	ShowRatingSummary bool   `json:"showRatingSummary,omitempty" ct:"bool,default=false,sec=content,label=显示星级评分分布(商品适用)"`
	LoginURL          string `json:"loginUrl,omitempty" ct:"url,maxlen=200,sec=content,label=访客登录页地址" l10n:"-"`

	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮/高亮主色" l10n:"-"`
	BgColor     string             `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`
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
		DisplayName:     "访客评论区",
		Hint:            "对接 /api/site/comments 访客评论流与发表表单，支持嵌套回复与审核提示",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":    ModeStatic,
			"heading":     "读者评价与讨论",
			"placeholder": "写下你的想法、问题或真实使用体验...",
			"pageSize":    10,
			"loginUrl":    "/login",
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch strings.TrimSpace(p.EntityType) {
	case "", "article", "product":
	default:
		return fmt.Errorf("无效的目标实体类型 %q", p.EntityType)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectivePageSize(p *Props) int {
	if p == nil || p.PageSize <= 0 {
		return 10
	}
	if p.PageSize > 50 {
		return 50
	}
	return p.PageSize
}

func safeLoginURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "/login"
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "data:") {
		return "/login"
	}
	return u
}

//go:embed entitycomments.css
var commentsCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := "var(--sky-c-primary, #2563eb)"
	bg := "var(--sky-c-surface, #fff)"
	border := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
		if v := strings.TrimSpace(p.BgColor); v != "" {
			bg = v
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
		"bgColor":     bg,
		"borderColor": border,
		"radius":      radius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, commentsCSS, vars); err != nil {
		core.ReportCSSCompileFailure("entitycomments", err)
	}
}

//go:embed entity_comments.html
var commentsTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ec-title", "value": "sky-ec-rating-score"})
	core.RegisterTemplate("entity_comments", commentsTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initEntityComments"},
		Feats:         []string{"data-entity-comments"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}
