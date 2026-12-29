// Package deckstage 实现「叠卡展台」预设组件：
// 左侧不对称叠卡队列（前卡左移淡化、当前卡置前、后卡向右紧凑层叠），
// 右侧同步切换详情白卡（带序号计数、分类徽标、简介、元信息与操作按钮），
// 可选底部分类筛选条与文章/商品集合数据源绑定，并天然支持 advanced.syncGroup 与外部组件联动。
package deckstage

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.deckstage"

const (
	maxItems               = 24
	defaultCollectionLimit = 6
)

const (
	StyleCard    = "card"
	StyleGlass   = "glass"
	StyleSurface = "surface"
)

const (
	Ratio34 = "3:4"
	Ratio45 = "4:5"
	Ratio11 = "1:1"
	Ratio43 = "4:3"
)

var ratioCSSMap = map[string]string{
	Ratio34: "3 / 4",
	Ratio45: "4 / 5",
	Ratio11: "1 / 1",
	Ratio43: "4 / 3",
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ds-card-title", "subtitle": "sky-ds-card-sub", "image": "sky-ds-img", "badge": "sky-ds-badge"})
	core.RegisterTemplate("deckstage", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initDeckStages"},
		Feats:         []string{"data-deckstage"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type component struct{ core.Atom[Props] }

func (component) CollectionProp() string { return "collectionSource" }

func (component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		Type:     Type,
		AlignKey: "items",
		Field:    "title",
		Noun:     "展台卡片",
		Label:    "标题",
		AddText:  "+ 添加展台卡片",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "subtitle", Label: "来源/副标题", Kind: "text"},
			{Key: "category", Label: "分类标签", Kind: "text"},
			{Key: "desc", Label: "详细描述", Kind: "text"},
			{Key: "cover", Label: "封面图", Kind: "media"},
			{Key: "badge", Label: "底部徽标", Kind: "text"},
			{Key: "meta", Label: "元信息/路径", Kind: "text"},
			{Key: "buttonText", Label: "按钮文字", Kind: "text"},
			{Key: "link", Label: "跳转链接", Kind: "text"},
		},
	}
}

// Widget 是叠卡展台组件契约。
var Widget = component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			TypeName:        Type,
			DisplayName:     "叠卡展台",
			Hint:            "左叠卡切换 + 右侧详情展台",
			PaletteCategory: core.PaletteCategoryMarketing,
			PaletteIcon:     "component",
			PaletteKeywords: []string{"叠卡", "展台", "卡片", "切换", "详情", "deck", "stage", "showcase"},
			DefaultProps: map[string]any{
				"items": []any{
					map[string]any{
						"title":      "Remotion for Studio",
						"subtitle":   "plugins/video",
						"category":   "Video",
						"desc":       "把四段光影剪成五秒成片，点击封面进入时间线编排。",
						"cover":      "/static/img/arc-sample-1.svg",
						"badge":      "STUDIO",
						"meta":       "plugins/video/remotion",
						"buttonText": "Open",
						"link":       "#remotion",
					},
					map[string]any{
						"title":      "Orbit Shader Lab",
						"subtitle":   "plugins/3d",
						"category":   "3D",
						"desc":       "实时调校材质折射与光斑层级，导出轻量 CSS/WebGL 预设。",
						"cover":      "/static/img/arc-sample-2.svg",
						"badge":      "WEBGL",
						"meta":       "plugins/3d/orbit-shader",
						"buttonText": "Open",
						"link":       "#orbit",
					},
					map[string]any{
						"title":      "Spring Deck Engine",
						"subtitle":   "plugins/motion",
						"category":   "Motion",
						"desc":       "阻尼弹簧物理曲线驱动叠卡位移，支持拖动、滚轮与键盘联动。",
						"cover":      "/static/img/arc-sample-3.svg",
						"badge":      "MOTION",
						"meta":       "plugins/motion/spring-deck",
						"buttonText": "Open",
						"link":       "#spring",
					},
					map[string]any{
						"title":      "Waveform Cut",
						"subtitle":   "plugins/sound",
						"category":   "Sound",
						"desc":       "按节拍吸附关键帧，自动匹配转场时长与微交互反馈声。",
						"cover":      "/static/img/arc-sample-4.svg",
						"badge":      "AUDIO",
						"meta":       "plugins/sound/waveform-cut",
						"buttonText": "Open",
						"link":       "#wave",
					},
					map[string]any{
						"title":      "Static Canvas Ship",
						"subtitle":   "plugins/ship",
						"category":   "Video",
						"desc":       "一键编译为确定性静态 HTML/CSS/按需增强脚本，零冗余打包。",
						"cover":      "/static/img/arc-sample-5.svg",
						"badge":      "SHIP",
						"meta":       "plugins/ship/static-canvas",
						"buttonText": "Open",
						"link":       "#ship",
					},
				},
				"showFilter":  true,
				"showCounter": true,
				"showArrows":  true,
				"loop":        false,
				"detailStyle": StyleCard,
				"cardRatio":   Ratio34,
			},
			ContentKeys:   []string{"items"},
			Cacheable:     true,
			ValidateExtra: validateExtra,
		},
	},
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title string `json:"title,omitempty" ct:"text,maxlen=80,sec=content,label=标题" l10n:"plain"`

	Subtitle string `json:"subtitle,omitempty" ct:"text,maxlen=60,sec=content,label=来源/副标题" l10n:"plain"`

	Category string `json:"category,omitempty" ct:"text,maxlen=32,sec=content,label=分类标签" l10n:"plain"`

	Desc string `json:"desc,omitempty" ct:"text,maxlen=320,sec=content,label=详细描述" l10n:"plain"`

	Cover string `json:"cover,omitempty" ct:"media,sec=content,label=封面图" l10n:"-"`

	Badge string `json:"badge,omitempty" ct:"text,maxlen=24,sec=content,label=底部徽标" l10n:"plain"`

	Meta string `json:"meta,omitempty" ct:"text,maxlen=120,sec=content,label=元信息/路径" l10n:"plain"`

	ButtonText string `json:"buttonText,omitempty" ct:"text,maxlen=24,sec=content,label=按钮文字" l10n:"plain"`

	Link string `json:"link,omitempty" ct:"url,maxlen=500,sec=content,label=跳转链接" l10n:"-"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	CollectionSource string `json:"collectionSource,omitempty" ct:"select,=不使用,content:article=文章列表,content:product=商品列表,content:article_category=分类列表,sec=collection,label=内容集合" l10n:"-"`

	CollectionLimit int `json:"collectionLimit,omitempty" ct:"slider,min=1,max=20,step=1,sec=collection,label=取几条,showif=collectionSource:content:article|content:product|content:article_category"`

	CollectionEmpty string `json:"collectionEmpty,omitempty" ct:"select,=显示占位文案,hide=隐藏整个组件,sec=collection,label=无内容时,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CollectionEmptyText string `json:"collectionEmptyText,omitempty" ct:"text,maxlen=60,sec=collection,label=占位文案,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardLinkText string `json:"cardLinkText,omitempty" ct:"text,maxlen=24,sec=collection,label=默认按钮文案,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	ShowFilter bool `json:"showFilter,omitempty" ct:"bool,sec=content,label=显示底部分类筛选条"`

	ShowCounter bool `json:"showCounter,omitempty" ct:"bool,sec=content,label=显示序号计数"`

	ShowArrows bool `json:"showArrows,omitempty" ct:"bool,sec=content,label=显示翻页按钮"`

	Loop bool `json:"loop,omitempty" ct:"bool,sec=motion,label=循环切换"`

	DetailStyle string `json:"detailStyle,omitempty" ct:"select,card=纯白详情卡,glass=磨砂玻璃卡,surface=跟随主题,default=card,sec=style,label=详情卡风格" l10n:"-"`

	CardRatio string `json:"cardRatio,omitempty" ct:"select,3:4=竖版 3:4,4:5=书页 4:5,1:1=方形 1:1,4:3=横版 4:3,default=3:4,sec=style,label=封面比例" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主强调色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func collectionSource(p *Props) string {
	return strings.TrimSpace(p.CollectionSource)
}

func effectiveCollectionLimit(p *Props) int {
	if p.CollectionLimit <= 0 {
		return defaultCollectionLimit
	}
	if p.CollectionLimit > 20 {
		return 20
	}
	return p.CollectionLimit
}

func effectiveDetailStyle(p *Props) string {
	switch p.DetailStyle {
	case StyleGlass, StyleSurface:
		return p.DetailStyle
	}
	return StyleCard
}

func effectiveCardRatio(p *Props) string {
	if v, ok := ratioCSSMap[p.CardRatio]; ok {
		return v
	}
	return ratioCSSMap[Ratio34]
}

func validateExtra(p *Props, _ string) error {
	if collectionSource(p) == "" {
		if len(p.Items) == 0 {
			return fmt.Errorf("%w: 叠卡展台至少需要 1 张卡片", core.ErrIncompleteNode)
		}
		if len(p.Items) > maxItems {
			return fmt.Errorf("叠卡展台最多 %d 张卡片", maxItems)
		}
	}
	for i, it := range p.Items {
		n := i + 1
		if strings.TrimSpace(it.Title) == "" {
			return fmt.Errorf("第 %d 张卡片缺少标题", n)
		}
		if it.Cover != "" && !core.IsSafeURL(it.Cover) {
			return fmt.Errorf("第 %d 张卡片的封面地址无效: %q", n, it.Cover)
		}
		if it.Link != "" && !core.IsSafeURL(it.Link) {
			return fmt.Errorf("第 %d 张卡片的链接地址无效: %q", n, it.Link)
		}
	}
	switch p.DetailStyle {
	case "", StyleCard, StyleGlass, StyleSurface:
	default:
		return fmt.Errorf("无效的详情卡风格: %q", p.DetailStyle)
	}
	switch p.CardRatio {
	case "", Ratio34, Ratio45, Ratio11, Ratio43:
	default:
		return fmt.Errorf("无效的封面比例: %q", p.CardRatio)
	}
	if p.AccentColor != "" && !core.IsSafeCSSValue(p.AccentColor) {
		return fmt.Errorf("无效的主强调色: %q", p.AccentColor)
	}
	return nil
}

//go:embed deckstage.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	style := effectiveDetailStyle(p)
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #111827)"
	}
	vars := map[string]string{
		"accent":       accent,
		"ratio":        effectiveCardRatio(p),
		"styleCard":    core.BoolVar(style == StyleCard),
		"styleGlass":   core.BoolVar(style == StyleGlass),
		"styleSurface": core.BoolVar(style == StyleSurface),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("deckstage", err)
	}
}

//go:embed deckstage.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
