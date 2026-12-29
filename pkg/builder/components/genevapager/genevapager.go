// Package genevapager 实现槽轮翻页组件：马耳他十字星轮间歇分度转动同步切换内容页卡。
package genevapager

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.genevapager"

const maxItems = 12

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-gp-title", "subtitle": "sky-gp-sub", "text": "sky-gp-desc", "value": "sky-gp-metric"})
	core.RegisterTemplate("genevapager", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initGenevaPager"},
		Feats:         []string{"data-genevapager"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type component struct{ core.Atom[Props] }

func (component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		Type:     Type,
		AlignKey: "items",
		Field:    "title",
		Noun:     "页卡",
		Label:    "标题",
		AddText:  "+ 添加页卡",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "subtitle", Label: "副标题", Kind: "text"},
			{Key: "metric", Label: "右上角标值", Kind: "text"},
			{Key: "desc", Label: "说明正文", Kind: "text"},
		},
	}
}

// Widget 是槽轮翻页组件契约。
var Widget = component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			TypeName:        Type,
			DisplayName:     "槽轮翻页",
			Hint:            "马耳他十字机构创意翻页卡",
			PaletteCategory: core.PaletteCategoryMarketing,
			PaletteIcon:     "component",
			PaletteKeywords: []string{"槽轮", "翻页", "分页", "轮播", "geneva", "pager"},
			DefaultProps: map[string]any{
				"items": []any{
					map[string]any{"title": "阻尼物理内核", "subtitle": "机制 01", "metric": "240Hz", "desc": "打断继承速度、帧率无关子步进与异常 dt 钳制，告别机械线性缓动。"},
					map[string]any{"title": "确定性静产构建", "subtitle": "机制 02", "metric": "0ms JS", "desc": "编译器识别页面特征，仅内联实际用到的行为与样式片段，拒绝全量打包。"},
					map[string]any{"title": "主题令牌穿透", "subtitle": "机制 03", "metric": "Tokens", "desc": "亮暗模式与自定义品牌色全链路联动，无主题静态导出也保有完备兜底。"},
					map[string]any{"title": "键盘与减动效", "subtitle": "机制 04", "metric": "A11y", "desc": "所有交互组件均支持方向键切换、语义聚焦环及 prefers-reduced-motion 直达终态。"},
				},
				"autoplayMs": 0,
			},
			ContentKeys:   []string{"items"},
			Cacheable:     true,
			ValidateExtra: validateExtra,
		},
	},
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title string `json:"title,omitempty" ct:"text,maxlen=60,sec=content,label=标题" l10n:"plain"`

	Subtitle string `json:"subtitle,omitempty" ct:"text,maxlen=40,sec=content,label=副标题" l10n:"plain"`

	Metric string `json:"metric,omitempty" ct:"safe,maxlen=24,sec=content,label=右上角标值" l10n:"-"`

	Desc string `json:"desc,omitempty" ct:"text,maxlen=240,sec=content,label=说明正文" l10n:"plain"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	AutoplayMs int `json:"autoplayMs,omitempty" ct:"int,min=0,max=15000,sec=content,label=自动拨页间隔(ms，0 关闭)"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) < 2 {
		return fmt.Errorf("%w: 槽轮翻页至少需要 2 张页卡", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("槽轮翻页最多 %d 张页卡", maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Title) == "" {
			return fmt.Errorf("第 %d 张页卡缺少标题", i+1)
		}
	}
	return nil
}

//go:embed genevapager.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, map[string]string{"accent": accent}); err != nil {
		core.ReportCSSCompileFailure("genevapager", err)
	}
}

//go:embed genevapager.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
