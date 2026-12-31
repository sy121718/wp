// Package spacefit 实现空间尺寸比较。
package spacefit

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.spacefit"

//go:embed spacefit.html
var componentTemplate string

//go:embed spacefit.css
var componentCSS string

//go:embed assets/enhance.js
var enhanceJS string

func (View) DeclareFeatures() ([]string, []string) {
	return []string{"data-space-fit"}, []string{"btn", "form-input"}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("spacefit", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{Fns: []string{"initSpaceFit"}, Feats: []string{"data-space-fit"}, Source: enhanceJS, DeferViewport: true})
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "spacefit", CompileCSS, func(p *Props) View { return BuildView(p, ctx.ResolveSiteLink) })
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), componentCSS, nil); err != nil {
		core.ReportCSSCompileFailure("spacefit", err)
	}
}

var Widget = component{core.Atom[Props]{Spec: core.AtomSpec[Props]{
	TypeName: Type, DisplayName: "空间尺寸比较", Hint: "输入净空并对照多款圆形或矩形占地", PaletteCategory: core.PaletteCategoryMarketing, PaletteIcon: "component",
	ValidateExtra: validateExtra,
	DefaultProps: map[string]any{"title": "空间尺寸比较", "width": 120, "depth": 80, "initial": 1, "items": []any{
		map[string]any{"label": "Ø 60", "width": "60"},
		map[string]any{"label": "90 × 50", "width": "90", "depth": "50"},
	}},
	ContentKeys: []string{"title", "items"},
}}}

type component struct{ core.Atom[Props] }

func (component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{Type: Type, AlignKey: "items", Field: "label", Noun: "规格", Label: "规格名称", AddText: "+ 添加规格", Plain: true, Extra: []core.RepeaterExtra{
		{Key: "width", Kind: "text", Label: "宽度或直径 (cm)"},
		{Key: "depth", Kind: "text", Label: "深度 (cm)，圆形留空"},
		{Key: "url", Kind: "text", Label: "详情链接"},
		{Key: "linkText", Kind: "text", Label: "链接文字"},
		{Key: "options", Kind: "text", Label: "商品规格，如 size=m"},
	}}
}

type Item struct {
	ID       string `json:"id,omitempty" l10n:"-"`
	Label    string `json:"label,omitempty" ct:"text,maxlen=48,sec=content,label=规格名称" l10n:"plain"`
	Width    string `json:"width,omitempty" ct:"text,maxlen=5,sec=content,label=宽度或直径" l10n:"-"`
	Depth    string `json:"depth,omitempty" ct:"text,maxlen=5,sec=content,label=深度" l10n:"-"`
	URL      string `json:"url,omitempty" ct:"text,maxlen=500,sec=content,label=详情链接" l10n:"-"`
	LinkText string `json:"linkText,omitempty" ct:"text,maxlen=100,sec=content,label=链接文字" l10n:"plain"`
	Options  string `json:"options,omitempty" ct:"text,maxlen=300,sec=content,label=商品规格" l10n:"-"`
}

type Props struct {
	Title    string             `json:"title,omitempty" ct:"text,maxlen=120,sec=content,label=标题" l10n:"plain"`
	Hint     string             `json:"hint,omitempty" ct:"text,maxlen=300,sec=content,label=测量说明" l10n:"plain"`
	Width    int                `json:"width,omitempty" ct:"int,min=1,max=999,sec=content,label=初始净宽 (cm)"`
	Depth    int                `json:"depth,omitempty" ct:"int,min=1,max=999,sec=content,label=初始净深 (cm)"`
	Initial  int                `json:"initial,omitempty" ct:"int,min=1,max=32,sec=content,label=初选规格序号"`
	Items    []Item             `json:"items,omitempty"`
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var sizeRE = regexp.MustCompile(`^[1-9][0-9]{0,2}(?:\.[0-9])?$`)
var optionRE = regexp.MustCompile(`^[A-Za-z0-9_-]+=[A-Za-z0-9_-]+(?:&[A-Za-z0-9_-]+=[A-Za-z0-9_-]+)*$`)

func validateExtra(p *Props, _ string) error {
	if len(p.Items) > 32 {
		return fmt.Errorf("最多可配置 32 个规格")
	}
	incomplete := len(p.Items) == 0
	for i, item := range p.Items {
		if len([]rune(item.Label)) > 48 || len([]rune(item.LinkText)) > 100 || len(item.Options) > 300 || len(item.URL) > 500 {
			return fmt.Errorf("第 %d 项内容过长", i+1)
		}
		if item.URL != "" && !core.IsSafeURL(item.URL) {
			return fmt.Errorf("第 %d 项链接不可用", i+1)
		}
		if item.Options != "" && !optionRE.MatchString(item.Options) {
			return fmt.Errorf("第 %d 项商品规格无效", i+1)
		}
		for _, v := range []string{item.Width, item.Depth} {
			if v == "" {
				continue
			}
			size, err := strconv.ParseFloat(v, 64)
			if err != nil || size > 999 || !sizeRE.MatchString(v) {
				return fmt.Errorf("第 %d 项尺寸须在 1 至 999 厘米之间，最多一位小数", i+1)
			}
		}
		if strings.TrimSpace(item.Label) == "" || item.Width == "" {
			incomplete = true
		}
	}
	if incomplete {
		return fmt.Errorf("%w: 请填写规格名称和宽度或直径", core.ErrIncompleteNode)
	}
	return nil
}

type View Props

func BuildView(p *Props, resolve func(string) string) View {
	v := View(*p)
	if v.Initial < 1 || v.Initial > len(v.Items) {
		v.Initial = 1
	}
	if v.Width == 0 {
		v.Width = 120
	}
	if v.Depth == 0 {
		v.Depth = 80
	}
	v.Items = append([]Item(nil), p.Items...)
	for i := range v.Items {
		item := &v.Items[i]
		if core.IsSafeURL(item.URL) {
			item.URL = core.SiteLinkOrSame(resolve, item.URL)
		} else {
			item.URL = ""
		}
	}
	return v
}
