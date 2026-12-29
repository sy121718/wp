package productgallery

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productGallery"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"

	ThumbBottom   = "bottom"
	ThumbLeft     = "left"
	ThumbNone     = "none"
	ThumbGrid2    = "grid2"
	ThumbCombined = "combined"
)

type DemoImageItem struct {
	ID string `json:"id,omitempty" l10n:"-"`

	URL string `json:"url,omitempty" l10n:"-"`
	Alt string `json:"alt,omitempty" l10n:"-"`
}

type Props struct {
	DataMode       string          `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前商品/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	ThumbPos       string          `json:"thumbPos,omitempty" ct:"select,bottom=底部缩略图,left=左侧缩略图,grid2=双列对称网格,combined=1大+2小混排,none=仅单张主图,default=bottom,sec=content,label=画廊布局形态" l10n:"-"`
	MainRatio      string          `json:"mainRatio,omitempty" ct:"select,1:1=1:1 正方,4:5=4:5 竖版,4:3=4:3 横版,16:9=16:9 宽屏,auto=自适应,default=1:1,sec=content,label=主图比例" l10n:"-"`
	EnableZoom     bool            `json:"enableZoom,omitempty" ct:"bool,default=true,sec=content,label=开启主图缩放"`
	EnableLightbox bool            `json:"enableLightbox,omitempty" ct:"bool,default=true,sec=content,label=点击放大看图"`
	BadgeText      string          `json:"badgeText,omitempty" ct:"string,maxlen=24,sec=content,label=角标文字" l10n:"plain"`
	DemoImages     []DemoImageItem `json:"demoImages,omitempty"`

	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=主图圆角" l10n:"-"`
	Gap         string             `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=style,label=画廊间距" l10n:"-"`
	ThumbSize   string             `json:"thumbSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=缩略图尺寸" l10n:"-"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中高亮色" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "demoImages",
		Field:    "alt",
		Noun:     "图片",
		Label:    "说明",
		AddText:  "+ 添加画廊图片",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "url", Label: "图片", Kind: "media"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商品画廊",
		Hint:            "主图切换、缩略图条、悬停放大与灯箱（支持绑定当前商品图库与规格切图）",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":       ModeStatic,
			"thumbPos":       ThumbBottom,
			"mainRatio":      "1:1",
			"enableZoom":     true,
			"enableLightbox": true,
			"badgeText":      "新品",
			"demoImages": []any{
				map[string]any{"url": "/static/img/placeholder-card.svg", "alt": "商品主视图"},
				map[string]any{"url": "/static/img/compare-before.svg", "alt": "细节展示图"},
				map[string]any{"url": "/static/img/compare-after.svg", "alt": "场景实拍图"},
			},
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectiveThumbPos(p) {
	case ThumbBottom, ThumbLeft, ThumbNone, ThumbGrid2, ThumbCombined:
	default:
		return fmt.Errorf("无效的缩略图位置 %q", p.ThumbPos)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveThumbPos(p *Props) string {
	if p == nil || strings.TrimSpace(p.ThumbPos) == "" {
		return ThumbBottom
	}
	return strings.TrimSpace(p.ThumbPos)
}

func effectiveAspectRatio(p *Props) string {
	if p == nil {
		return "1 / 1"
	}
	switch strings.TrimSpace(p.MainRatio) {
	case "", "1:1":
		return "1 / 1"
	case "4:5":
		return "4 / 5"
	case "4:3":
		return "4 / 3"
	case "16:9":
		return "16 / 9"
	case "auto":
		return "auto"
	default:
		return "1 / 1"
	}
}

//go:embed productgallery.css
var galleryCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	radius := "var(--sky-radius-xl, 12px)"
	gap := "12px"
	thumbSize := "72px"
	accent := "var(--sky-c-primary, #2563eb)"
	if p != nil {
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
		if v := strings.TrimSpace(p.Gap); v != "" {
			gap = v
		}
		if v := strings.TrimSpace(p.ThumbSize); v != "" {
			thumbSize = v
		}
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
	}
	vars := map[string]string{
		"radius":      radius,
		"gap":         gap,
		"thumbSize":   thumbSize,
		"accentColor": accent,
		"ratio":       effectiveAspectRatio(p),
		"thumbLeft":   core.BoolVar(effectiveThumbPos(p) == ThumbLeft),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, galleryCSS, vars); err != nil {
		core.ReportCSSCompileFailure("productgallery", err)
	}
}

//go:embed product_gallery.html
var galleryTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"badge": "sky-pg-badge"})
	core.RegisterTemplate("product_gallery", galleryTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initProductGalleries"},
		Feats:         []string{"data-product-gallery"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}
