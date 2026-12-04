package articleheader

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.articleHeader"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"

	LayoutStacked  = "stacked"
	LayoutCentered = "centered"
	LayoutSplit    = "split"
)

type Props struct {
	DataMode string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前文章/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	Layout   string `json:"layout,omitempty" ct:"select,stacked=大图在下,centered=居中头部,split=左文右图,default=stacked,sec=content,label=排版形态" l10n:"-"`
	TitleTag string `json:"titleTag,omitempty" ct:"select,h1=H1,h2=H2,default=h1,sec=content,label=标题标签" l10n:"-"`

	ShowCategory bool `json:"showCategory,omitempty" ct:"bool,default=true,sec=content,label=显示分类徽标"`
	ShowExcerpt  bool `json:"showExcerpt,omitempty" ct:"bool,default=true,sec=content,label=显示导语摘要"`
	ShowAuthor   bool `json:"showAuthor,omitempty" ct:"bool,default=true,sec=content,label=显示作者"`
	ShowDate     bool `json:"showDate,omitempty" ct:"bool,default=true,sec=content,label=显示发布日期"`
	ShowReadTime bool `json:"showReadTime,omitempty" ct:"bool,default=true,sec=content,label=显示预计阅读时长"`
	ShowImage    bool `json:"showImage,omitempty" ct:"bool,default=true,sec=content,label=显示头图"`
	ShowShare    bool `json:"showShare,omitempty" ct:"bool,default=true,sec=content,label=显示分享按钮"`

	DemoCategory string `json:"demoCategory,omitempty" ct:"string,maxlen=40,showif=dataMode:static,sec=content,label=示例分类" l10n:"plain"`
	DemoTitle    string `json:"demoTitle,omitempty" ct:"string,maxlen=140,showif=dataMode:static,sec=content,label=示例标题" l10n:"plain"`
	DemoExcerpt  string `json:"demoExcerpt,omitempty" ct:"textarea,maxlen=400,showif=dataMode:static,sec=content,label=示例摘要" l10n:"text"`
	DemoAuthor   string `json:"demoAuthor,omitempty" ct:"string,maxlen=40,showif=dataMode:static,sec=content,label=示例作者" l10n:"plain"`
	DemoDate     string `json:"demoDate,omitempty" ct:"string,maxlen=30,showif=dataMode:static,sec=content,label=示例日期" l10n:"-"`
	DemoReadMins string `json:"demoReadMins,omitempty" ct:"string,maxlen=12,showif=dataMode:static,sec=content,label=示例阅读分钟数" l10n:"-"`
	DemoImage    string `json:"demoImage,omitempty" ct:"media,showif=dataMode:static,sec=content,label=示例头图" l10n:"-"`

	TitleColor string             `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`
	BadgeBg    string             `json:"badgeBg,omitempty" ct:"color,maxlen=200,sec=style,label=分类徽标底色" l10n:"-"`
	ImageRatio string             `json:"imageRatio,omitempty" ct:"select,16:9=16:9 宽屏,21:9=21:9 电影宽幅,4:3=4:3 传统,auto=原图比例,default=16:9,sec=style,label=头图比例" l10n:"-"`
	Radius     string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=头图圆角" l10n:"-"`
	Advanced   core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "文章头部区",
		Hint:            "分类徽标、标题、导语、作者、发布时间、阅读时长、头图与分享复制",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":     ModeStatic,
			"layout":       LayoutStacked,
			"titleTag":     "h1",
			"showCategory": true,
			"showExcerpt":  true,
			"showAuthor":   true,
			"showDate":     true,
			"showReadTime": true,
			"showImage":    true,
			"showShare":    true,
			"demoCategory": "设计观察",
			"demoTitle":    "构建高转化率独立站体验：从信息架构到视觉节奏的系统实践",
			"demoExcerpt":  "探讨页面留白、色彩对比度与转化动线如何共同作用于读者停留时长与信任建立。",
			"demoAuthor":   "陈默",
			"demoDate":     "2026-11-28",
			"demoReadMins": "6",
			"demoImage":    "/static/img/placeholder-card.svg",
			"imageRatio":   "16:9",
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
	case LayoutStacked, LayoutCentered, LayoutSplit:
	default:
		return fmt.Errorf("无效的排版形态 %q", p.Layout)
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
		return LayoutStacked
	}
	return strings.TrimSpace(p.Layout)
}

func effectiveTitleTag(p *Props) string {
	if p == nil || strings.TrimSpace(p.TitleTag) != "h2" {
		return "h1"
	}
	return "h2"
}

func effectiveRatio(p *Props) string {
	if p == nil {
		return "16 / 9"
	}
	switch strings.TrimSpace(p.ImageRatio) {
	case "21:9":
		return "21 / 9"
	case "4:3":
		return "4 / 3"
	case "auto":
		return "auto"
	default:
		return "16 / 9"
	}
}

//go:embed articleheader.css
var headerCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	titleColor := "var(--sky-c-text, #111827)"
	badgeBg := "var(--sky-c-primary, #2563eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.TitleColor); v != "" {
			titleColor = v
		}
		if v := strings.TrimSpace(p.BadgeBg); v != "" {
			badgeBg = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"titleColor": titleColor,
		"badgeBg":    badgeBg,
		"radius":     radius,
		"ratio":      effectiveRatio(p),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, headerCSS, vars); err != nil {
		panic(fmt.Sprintf("articleheader 组件样式解析失败: %v", err))
	}
}

//go:embed article_header.jet
var headerTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("article_header", headerTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initArticleHeaders"},
		Feats:  []string{"data-article-header"},
		Source: enhanceJS,
	})
}
