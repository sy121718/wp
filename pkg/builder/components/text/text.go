package text

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.text"

const (
	ModeRichText  = "richtext"
	ModePlainText = "plaintext"
)

const (
	maxPlainLen = 2000
	maxExcerpt  = 400
	maxClamp    = 10
)

type Binding struct {
	Field    string `json:"field,omitempty" ct:"bindingfield,maxlen=60,sec=content,label=内容字段" l10n:"-"`
	Fallback string `json:"fallback,omitempty" l10n:"-"`
}

type Props struct {
	// Mode 内容模式：richtext = 富文本（Trix 所见即所得），plaintext = 纯文本（多行输入）。
	// 两者对作者是同一件事的两种编辑形态，所以默认给富文本（排版能力强），
	// 纯文本只在需要「行内文字」时才有意义（见下面的 PlainTag）。
	Mode string `json:"mode,omitempty" ct:"select,richtext=富文本,plaintext=纯文本,default=richtext,sec=content,label=内容模式" l10n:"-"`

	// PlainTag 只对纯文本有意义：段落 = 独占一行（<p>），行内 = 与前后文字接排（<span>）。
	// 富文本由编辑器自己产出段落，这一项不参与。
	PlainTag string `json:"plainTag,omitempty" ct:"select,p=独占一段,span=接在前后的文字中间,default=p,sec=content,label=文字排布" l10n:"-"`

	Text string `json:"text,omitempty" ct:"richtext,maxlen=30000,sec=content" l10n:"html"`

	Binding *Binding `json:"binding,omitempty"`

	Typography core.TextStyle `json:"typography,omitempty"`

	ParagraphSpacing string `json:"paragraphSpacing,omitempty" ct:"dimension,maxlen=30,sec=style" l10n:"-"`

	// Align 整块文字的对齐：三端各自可设，空 = 继承上一端。
	Align Align `json:"align,omitempty" ct:"ralign,sec=layout,label=对齐"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style" l10n:"-"`

	LinkColor string `json:"linkColor,omitempty" ct:"color,maxlen=200,sec=style" l10n:"-"`

	LineClamp int `json:"lineClamp,omitempty" ct:"slider,min=0,max=10,step=1,sec=style"`

	Excerpt int `json:"excerpt,omitempty" ct:"slider,min=0,max=400,step=5,sec=style"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

// Align 三端对齐值（left / center / right，空 = 继承）。
type Align struct {
	Desktop string `json:"desktop,omitempty" l10n:"-"`
	Tablet  string `json:"tablet,omitempty" l10n:"-"`
	Mobile  string `json:"mobile,omitempty" l10n:"-"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "文本",
		Hint:            "正文段落",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			// 默认富文本：作者多数时候要的是能加粗、能分段的正文；
			// 纯文本只在做行内文字时才选。
			"mode":     "richtext",
			"plainTag": "p",
			"text":     "在这里输入正文内容。",
		},
		TypeName:    Type,
		Cacheable:   true,
		ContentKeys: []string{"text"},

		ValidateExtra: validateExtra,
	},
}

var fieldPathRe = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-zA-Z][a-zA-Z0-9_]*$`)

func validateExtra(p *Props, nodeID string) (err error) {
	if p.Binding != nil && p.Binding.Field != "" {
		if !fieldPathRe.MatchString(p.Binding.Field) {
			return fmt.Errorf("无效的绑定字段路径: %q", p.Binding.Field)
		}
		if len(p.Binding.Fallback) > maxPlainLen {
			return fmt.Errorf("兜底文本过长（上限 %d 字符）", maxPlainLen)
		}
	}
	if p.Mode == ModePlainText && len(p.Text) > maxPlainLen {
		return fmt.Errorf("纯文本过长（上限 %d 字符）", maxPlainLen)
	}
	if p.Mode == ModeRichText && len(p.Text) > 30000 {
		return fmt.Errorf("富文本过长（上限 30000 字符）")
	}
	if p.Excerpt > 0 && p.Mode != ModeRichText {
		return fmt.Errorf("摘要模式仅限富文本绑定场景")
	}
	if err = core.ValidateTextStyle(nodeID, &p.Typography); err != nil {
		return err
	}
	for bp, a := range map[string]string{"desktop": p.Align.Desktop, "tablet": p.Align.Tablet, "mobile": p.Align.Mobile} {
		if a != "" && a != "left" && a != "center" && a != "right" {
			return fmt.Errorf("无效的 %s 端对齐: %q", bp, a)
		}
	}
	if strings.TrimSpace(p.Text) == "" && (p.Binding == nil || p.Binding.Field == "") {
		return fmt.Errorf("%w: 必须提供内容或 CMS 绑定", core.ErrIncompleteNode)
	}
	return nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

//go:embed text.css
var textCSS string

func typoDecls(p *Props, bp string) string {
	return strings.Join(p.Typography.BreakpointDecls(bp), "; ")
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	clamp := ""
	if p.LineClamp > 0 {
		clamp = fmt.Sprintf("%d", p.LineClamp)
	}
	alignOf := func(a string) string {
		switch a {
		case "left", "center", "right":
			return a
		}
		return ""
	}
	hasContent := ""
	if strings.TrimSpace(p.Text) != "" || p.Binding != nil {
		hasContent = "1"
	}
	// 富文本才可能包含链接；纯文本与空组件不产出链接规则。
	linkColor := p.LinkColor
	if linkColor == "" && isRichText(p) {
		linkColor = "var(--sky-link-color, revert)"
	}
	vars := map[string]string{
		"has_content":   hasContent,
		"typo_desktop":  typoDecls(p, core.BreakpointDesktop),
		"typo_tablet":   typoDecls(p, core.BreakpointTablet),
		"typo_mobile":   typoDecls(p, core.BreakpointMobile),
		"align_desktop": alignOf(p.Align.Desktop),
		"align_tablet":  alignOf(p.Align.Tablet),
		"align_mobile":  alignOf(p.Align.Mobile),
		"color":         p.Color,
		"link_color":    linkColor,
		"para_spacing":  effectiveParagraphSpacing(p),
		"clamp":         clamp,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, textCSS, vars); err != nil {

		panic(fmt.Sprintf("text 组件样式解析失败: %v", err))
	}

	if isRichText(p) {
		if err := core.ApplyComponentCSSTmpl(b, sel, textRichCSS, nil); err != nil {
			panic(fmt.Sprintf("text 富文本样式解析失败: %v", err))
		}
	}
}

func effectiveParagraphSpacing(p *Props) string {
	if p != nil {
		if v := strings.TrimSpace(p.ParagraphSpacing); v != "" {
			return v
		}
	}

	if !isRichText(p) {
		return ""
	}
	return defaultParagraphSpacing
}

func isRichText(p *Props) bool {
	if p == nil {
		return false
	}
	if p.Mode == ModePlainText {
		return false
	}
	return strings.TrimSpace(p.Text) != "" || p.Binding != nil
}

const defaultParagraphSpacing = "1em"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("text", textTemplate)
}

//go:embed text_richtext.css
var textRichCSS string

//go:embed text.jet
var textTemplate string
