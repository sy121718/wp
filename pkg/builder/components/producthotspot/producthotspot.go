package producthotspot

import (
	_ "embed"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productHotspot"

type HotspotItem struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title string  `json:"title,omitempty" l10n:"-"`
	X     float64 `json:"x,omitempty"`
	Y     float64 `json:"y,omitempty"`
	Price string  `json:"price,omitempty" l10n:"-"`
	Badge string  `json:"badge,omitempty" l10n:"-"`
	Image string  `json:"image,omitempty" l10n:"-"`
	URL   string  `json:"url,omitempty" l10n:"-"`
}

type Props struct {
	SceneImage  string        `json:"sceneImage,omitempty" ct:"media,sec=content,label=场景主图" l10n:"-"`
	SceneAlt    string        `json:"sceneAlt,omitempty" ct:"string,maxlen=100,sec=content,label=场景主图说明" l10n:"plain"`
	Currency    string        `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=货币符号" l10n:"-"`
	Spots       []HotspotItem `json:"spots,omitempty"`
	ShowLabels  bool          `json:"showLabels,omitempty" ct:"bool,sec=content,label=常显热区名称"`
	OpenFirst   bool          `json:"openFirst,omitempty" ct:"bool,default=true,sec=content,label=默认展开首个热区"`
	TriggerType string        `json:"triggerType,omitempty" ct:"select,click=点击触发,hover=悬停或点击触发,default=click,sec=content,label=气泡触发方式" l10n:"-"`

	DotColor    string             `json:"dotColor,omitempty" ct:"color,maxlen=200,sec=style,label=锚点高亮色" l10n:"-"`
	CardBg      string             `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=气泡底色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=主图圆角" l10n:"-"`
	AspectRatio string             `json:"aspectRatio,omitempty" ct:"select,16:9=16:9 宽屏,4:3=4:3 标准,1:1=1:1 正方,auto=原图比例,default=16:9,sec=style,label=场景比例" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "spots",
		Field:    "title",
		Noun:     "热区锚点",
		Label:    "商品名称",
		AddText:  "+ 添加场景热区商品",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "x", Label: "横向坐标(%)", Kind: "number"},
			{Key: "y", Label: "纵向坐标(%)", Kind: "number"},
			{Key: "price", Label: "售价", Kind: "text"},
			{Key: "badge", Label: "角标", Kind: "text"},
			{Key: "image", Label: "缩略图", Kind: "media"},
			{Key: "url", Label: "商品链接", Kind: "url"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "场景图热区导购",
		Hint:            "在实景图中标记多件商品坐标点，点击锚点弹出便携商品导购卡",
		DefaultProps: map[string]any{
			"sceneImage":  "/static/img/placeholder-card.svg",
			"sceneAlt":    "工作室桌面搭配",
			"currency":    "¥",
			"openFirst":   true,
			"triggerType": "click",
			"aspectRatio": "16:9",
			"spots": []any{
				map[string]any{"title": "主桌声学监听音箱", "x": 32, "y": 42, "price": "1899.00", "badge": "热销", "image": "/static/img/compare-before.svg", "url": "/product/speakers"},
				map[string]any{"title": "无线主动降噪耳机", "x": 68, "y": 58, "price": "1299.00", "badge": "新品", "image": "/static/img/compare-after.svg", "url": "/product/headphones"},
			},
		},
	},
}}

func effectiveAspect(p *Props) string {
	if p == nil {
		return "16 / 9"
	}
	switch strings.TrimSpace(p.AspectRatio) {
	case "4:3":
		return "4 / 3"
	case "1:1":
		return "1 / 1"
	case "auto":
		return "auto"
	default:
		return "16 / 9"
	}
}

//go:embed producthotspot.css
var hotspotCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	dot := "var(--sky-c-primary, #2563eb)"
	cardBg := "var(--sky-c-surface, #fff)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.DotColor); v != "" {
			dot = v
		}
		if v := strings.TrimSpace(p.CardBg); v != "" {
			cardBg = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"dotColor": dot,
		"cardBg":   cardBg,
		"radius":   radius,
		"ratio":    effectiveAspect(p),
		"labels":   core.BoolVar(p != nil && p.ShowLabels),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, hotspotCSS, vars); err != nil {
		core.ReportCSSCompileFailure("producthotspot", err)
	}
}

//go:embed product_hotspot.html
var hotspotTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ph-title", "price": "sky-ph-price"})
	core.RegisterTemplate("product_hotspot", hotspotTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initProductHotspots"},
		Feats:         []string{"data-product-hotspot"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}
