package articletags

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.articleTags"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type Props struct {
	DataMode     string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前文章/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	TagsLabel    string `json:"tagsLabel,omitempty" ct:"string,maxlen=24,sec=content,label=标签前缀文案" l10n:"plain"`
	ShowShare    bool   `json:"showShare,omitempty" ct:"bool,default=true,sec=content,label=显示分享链接栏"`
	ShowCopyLink bool   `json:"showCopyLink,omitempty" ct:"bool,default=true,sec=content,label=显示复制链接按钮"`
	DemoTags     string `json:"demoTags,omitempty" ct:"string,maxlen=200,showif=dataMode:static,sec=content,label=示例标签(逗号分隔)" l10n:"plain"`

	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主色" l10n:"-"`
	TagBg       string             `json:"tagBg,omitempty" ct:"color,maxlen=200,sec=style,label=标签底色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=标签圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "文章标签与分享栏",
		Hint:            "文章底部关键词标签胶囊组与零追踪社交分享/一键复制按钮",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":     ModeStatic,
			"tagsLabel":    "标签：",
			"showShare":    true,
			"showCopyLink": true,
			"demoTags":     "设计系统,性能优化,响应式架构",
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

//go:embed articletags.css
var atCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := "var(--sky-c-primary, #2563eb)"
	tagBg := "var(--sky-c-surface-muted, #f3f4f6)"
	border := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-pill, 999px)"
	if p != nil {
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
		if v := strings.TrimSpace(p.TagBg); v != "" {
			tagBg = v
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
		"tagBg":       tagBg,
		"borderColor": border,
		"radius":      radius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, atCSS, vars); err != nil {
		core.ReportCSSCompileFailure("articletags", err)
	}
}

//go:embed article_tags.html
var atTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"label": "sky-atags-label"})
	core.RegisterTemplate("article_tags", atTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initArticleTags"},
		Feats:  []string{"data-article-tags"},
		Source: enhanceJS,
	})
}
