package productselector

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"go_wp/internal/builder/productbinding"
	"go_wp/pkg/builder/core"
)

const Type = "core.productSelector"

const (
	defaultOptionsField  = "product.options"
	defaultVariantsField = "product.variants"
	defaultCurrency      = "¥"
)

const (
	SwatchPill  = "pill"
	SwatchColor = "color"
	SwatchImage = "image"
)

type Props struct {
	ProductSource string `json:"productSource,omitempty" ct:"select,current=当前商品,specific=指定商品,hidden,sec=content,label=商品来源" l10n:"-"`
	ProductID     string `json:"productId,omitempty" ct:"string,maxlen=36,hidden,sec=content,label=商品" l10n:"-"`

	OptionsField  string `json:"optionsField,omitempty" ct:"string,maxlen=60,hidden,sec=content,label=规格维度字段" l10n:"-"`
	VariantsField string `json:"variantsField,omitempty" ct:"string,maxlen=60,hidden,sec=content,label=规格组合字段" l10n:"-"`
	Currency      string `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=价格展示符号" l10n:"-"`
	Stock         string `json:"stock,omitempty" ct:"select,=开启,off=关闭,default=,sec=content,label=实时可用量" l10n:"-"`
	EmptyText     string `json:"emptyText,omitempty" ct:"text,maxlen=50,sec=content,label=空态文案" l10n:"-"`

	SwatchStyle  string             `json:"swatchStyle,omitempty" ct:"select,pill=胶囊文字,color=色块圆点,image=规格缩略图,default=pill,sec=style,label=色板形态" l10n:"-"`
	ColorMap     string             `json:"colorMap,omitempty" ct:"textarea,maxlen=1000,showif=swatchStyle:color,sec=style,label=色值映射(key:#hex 每行一项)" l10n:"-"`
	ActiveColor  string             `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中主色" l10n:"-"`
	SwatchRadius string             `json:"swatchRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=色板圆角" l10n:"-"`
	Advanced     core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		ValidateExtra:   validateExtra,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "规格选择器",
		Hint:            "选规格切组合（可放详情页任意位置）",
		DefaultProps: map[string]any{
			"optionsField":  "product.options",
			"variantsField": "product.variants",
			"currency":      "¥",
			"emptyText":     "该商品暂无可选规格",
		},
	},
}}

func validateExtra(p *Props, _ string) (err error) {
	bindingErr := productbinding.Validate(p.ProductSource, p.ProductID)
	if bindingErr != nil && !errors.Is(bindingErr, core.ErrIncompleteNode) {
		return bindingErr
	}
	for _, field := range []string{EffectiveOptionsField(p), EffectiveVariantsField(p)} {
		parts := strings.SplitN(field, ".", 2)
		if len(parts) != 2 || parts[1] == "" {
			return fmt.Errorf("无效的字段路径 %q（期望 数据源.字段名，如 product.options）", field)
		}
		if parts[0] != "product" {
			return fmt.Errorf("字段 %q 不属于数据源 product（规格选择器只吃商品数据）", field)
		}
	}
	switch p.Stock {
	case "", "off":
	default:
		return fmt.Errorf("无效的实时可用量开关 %q（空 = 开启 / off = 关闭）", p.Stock)
	}
	switch effectiveSwatchStyle(p) {
	case SwatchPill, SwatchColor, SwatchImage:
	default:
		return fmt.Errorf("无效的色板形态 %q", p.SwatchStyle)
	}
	return bindingErr
}

func (c *Component) FieldBindings(node *core.Node) (refs []core.FieldRef, err error) {
	if node == nil {
		return nil, nil
	}
	p, uerr := core.DecodeProps[Props](node.Props)
	if uerr != nil {
		return nil, fmt.Errorf("props 反序列化失败: %w", uerr)
	}
	var id string
	if p.ProductSource == productbinding.Specific {
		id = p.ProductID
		if id == "" {
			// 未完成选品由 Validate 报告，不回退到当前实体取数。
			return nil, nil
		}
	}
	for _, field := range []string{EffectiveOptionsField(&p), EffectiveVariantsField(&p)} {
		parts := strings.SplitN(field, ".", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("无效的字段路径 %q", field)
		}
		refs = append(refs, core.FieldRef{EntityType: parts[0], EntityID: id, Field: parts[1]})
	}
	return refs, nil
}

func EffectiveOptionsField(p *Props) string {
	if p == nil || strings.TrimSpace(p.OptionsField) == "" {
		return defaultOptionsField
	}
	return strings.TrimSpace(p.OptionsField)
}

func EffectiveVariantsField(p *Props) string {
	if p == nil || strings.TrimSpace(p.VariantsField) == "" {
		return defaultVariantsField
	}
	return strings.TrimSpace(p.VariantsField)
}

func EffectiveCurrency(p *Props) string {
	if p == nil || strings.TrimSpace(p.Currency) == "" {
		return defaultCurrency
	}
	return p.Currency
}

func ShowStock(p *Props) bool {
	return p == nil || p.Stock != "off"
}

func EffectiveEmptyText(p *Props) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.EmptyText)
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

//go:embed productselector.css
var productselectorCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	activeColor := "var(--sky-c-primary, #2563eb)"
	if p != nil && strings.TrimSpace(p.ActiveColor) != "" {
		activeColor = strings.TrimSpace(p.ActiveColor)
	}
	swatchRadius := "var(--sky-radius-pill, 999px)"
	if p != nil && strings.TrimSpace(p.SwatchRadius) != "" {
		swatchRadius = strings.TrimSpace(p.SwatchRadius)
	}
	vars := map[string]string{
		"activeColor":  activeColor,
		"swatchRadius": swatchRadius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, productselectorCSS, vars); err != nil {
		core.ReportCSSCompileFailure("productselector", err)
	}
}

func effectiveSwatchStyle(p *Props) string {
	if p == nil || strings.TrimSpace(p.SwatchStyle) == "" {
		return SwatchPill
	}
	return strings.TrimSpace(p.SwatchStyle)
}

func parseColorMap(raw string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sep := strings.IndexAny(line, ":=")
		if sep <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:sep])
		val := strings.TrimSpace(line[sep+1:])
		if key == "" || !safeSwatchColor(val) {
			continue
		}
		out[key] = val
	}
	return out
}

func safeSwatchColor(v string) bool {
	if v == "" || len(v) > 64 || strings.Contains(strings.ToLower(v), "url(") {
		return false
	}
	return core.IsSafeCSSValue(v)
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"label": "sky-selector-legend"})
	core.RegisterTemplate("product_selector", productselectorTemplate)
}

//go:embed product_selector.html
var productselectorTemplate string
