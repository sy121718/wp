package articlecontent

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.articleContent"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type Props struct {
	DataMode       string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前文章/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	DropCap        bool   `json:"dropCap,omitempty" ct:"bool,default=false,sec=content,label=首字下沉"`
	ShowReadingBar bool   `json:"showReadingBar,omitempty" ct:"bool,default=true,sec=content,label=顶部阅读进度条"`
	Collapsible    bool   `json:"collapsible,omitempty" ct:"bool,default=false,sec=content,label=长文折叠(展开全文)"`
	ExpandLabel    string `json:"expandLabel,omitempty" ct:"text,maxlen=24,sec=content,label=展开按钮文案,showif=collapsible:true" l10n:"plain"`
	CollapseLabel  string `json:"collapseLabel,omitempty" ct:"text,maxlen=24,sec=content,label=收起按钮文案,showif=collapsible:true" l10n:"plain"`
	DemoBody       string `json:"demoBody,omitempty" ct:"richtext,showif=dataMode:static,sec=content,label=示例文章正文" l10n:"html"`

	MaxWidth    string             `json:"maxWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=阅读栏最大宽度" l10n:"-"`
	FontSize    string             `json:"fontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=正文字号" l10n:"-"`
	LineHeight  string             `json:"lineHeight,omitempty" ct:"string,maxlen=12,sec=style,label=行高" l10n:"-"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=链接/进度条主色" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "文章正文",
		Hint:            "富文本深度排版容器，内置标题锚点间距、代码块与引用样式及顶部阅读进度条",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":       ModeStatic,
			"dropCap":        false,
			"showReadingBar": true,
			"demoBody":       "<h2 id=\"sec-1\">核心结构与排版节奏</h2><p>长文阅读体验首先取决于舒适的行宽、清晰的标题层级与可扫描的段落间距。良好的排版能让复杂观点自然流动。</p><blockquote>优秀的内容排版，是把注意力完完整整还给文字本身。</blockquote><h2 id=\"sec-2\">实践要点</h2><p>在多端适配上，正文图片自动收口到容器宽度内，表格与代码区块支持横向平滑滚动。</p>",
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

//go:embed articlecontent.css
var contentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	maxWidth := "760px"
	fontSize := "16px"
	lineHeight := "1.8"
	accent := "var(--sky-c-primary, #2563eb)"
	dropCap := false
	if p != nil {
		if v := strings.TrimSpace(p.MaxWidth); v != "" {
			maxWidth = v
		}
		if v := strings.TrimSpace(p.FontSize); v != "" {
			fontSize = v
		}
		if v := strings.TrimSpace(p.LineHeight); v != "" {
			lineHeight = v
		}
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
		dropCap = p.DropCap
	}
	vars := map[string]string{
		"maxWidth":    maxWidth,
		"fontSize":    fontSize,
		"lineHeight":  lineHeight,
		"accentColor": accent,
		"dropCap":     core.BoolVar(dropCap),
		"collapsible": core.BoolVar(p != nil && p.Collapsible),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, contentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("articlecontent", err)
	}
}

//go:embed article_content.html
var contentTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("article_content", contentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initArticleReadingBars"},
		Feats:  []string{"data-article-progress"},
		Source: enhanceJS,
	})
}
