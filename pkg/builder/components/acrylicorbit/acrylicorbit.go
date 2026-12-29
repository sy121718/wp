// Package acrylicorbit 实现亚克力环形卡片组件：半透明磨砂卡片按 3D 椭圆轨道聚焦轮转。
package acrylicorbit

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.acrylicorbit"

const maxItems = 6

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ao-title", "badge": "sky-ao-tag", "text": "sky-ao-desc", "value": "sky-ao-metric"})
	core.RegisterTemplate("acrylicorbit", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initAcrylicOrbit"},
		Feats:         []string{"data-acrylicorbit"},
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
		Noun:     "卡片",
		Label:    "标题",
		AddText:  "+ 添加卡片",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "tag", Label: "角标标签", Kind: "text"},
			{Key: "metric", Label: "突出指标", Kind: "text"},
			{Key: "desc", Label: "简介说明", Kind: "text"},
		},
	}
}

// Widget 是亚克力环形卡片组件契约。
var Widget = component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			TypeName:        Type,
			DisplayName:     "亚克力环形卡",
			Hint:            "半透明 3D 环形轨道聚焦卡",
			PaletteCategory: core.PaletteCategoryMarketing,
			PaletteIcon:     "component",
			PaletteKeywords: []string{"亚克力", "环形", "轨道", "3D", "卡片", "acrylic", "orbit"},
			DefaultProps: map[string]any{
				"items": []any{
					map[string]any{"title": "全链路实时状态", "tag": "01", "metric": "0ms", "desc": "本地状态即时响应，后台失败自动带弹簧回弹重试。"},
					map[string]any{"title": "亚克力景深层级", "tag": "02", "metric": "3D Orbit", "desc": "磨砂折射与景深层次自动排列，点击侧卡平滑旋入正前焦点。"},
					map[string]any{"title": "无主题安全兜底", "tag": "03", "metric": "100%", "desc": "全令牌化变量叠加双重渐变描边，静态发布亦维持高对比可读。"},
					map[string]any{"title": "完整无障碍焦点", "tag": "04", "metric": "Keyboard", "desc": "支持方向键漫游切换及减弱动效直达切换，键盘路径全程可感。"},
				},
				"blur": 14,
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

	Tag string `json:"tag,omitempty" ct:"safe,maxlen=24,sec=content,label=角标标签" l10n:"plain"`

	Metric string `json:"metric,omitempty" ct:"safe,maxlen=24,sec=content,label=突出指标" l10n:"-"`

	Desc string `json:"desc,omitempty" ct:"text,maxlen=200,sec=content,label=简介说明" l10n:"plain"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Blur int `json:"blur,omitempty" ct:"int,min=0,max=32,sec=style,label=亚克力模糊(px)"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=焦点边框主色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) < 2 {
		return fmt.Errorf("%w: 亚克力环形卡至少需要 2 张卡片", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("亚克力环形卡最多 %d 张卡片", maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Title) == "" {
			return fmt.Errorf("第 %d 张卡片缺少标题", i+1)
		}
	}
	return nil
}

//go:embed acrylicorbit.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	blur := p.Blur
	if blur < 0 {
		blur = 0
	} else if blur > 32 {
		blur = 32
	}
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}
	initPct := "25%"
	if len(p.Items) > 0 {
		initPct = fmt.Sprintf("%.2f%%", 100.0/float64(len(p.Items)))
	}
	vars := map[string]string{
		"blur":    strconv.Itoa(blur) + "px",
		"accent":  accent,
		"initPct": initPct,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("acrylicorbit", err)
	}
}

//go:embed acrylicorbit.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
