package rating

import (
	_ "embed"
	"fmt"
	"math"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.rating"

const defaultMax = 5

const maxLimit = 10

const starPoints = "12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"

type Props struct {
	Value float64 `json:"value,omitempty" ct:"number,sec=content,label=评分值"`

	Max int `json:"max,omitempty" ct:"int,min=1,max=10,sec=content,label=满分"`

	Caption string `json:"caption,omitempty" ct:"text,maxlen=80,sec=content,label=伴随文案(如 4.9 · 2000+评价)" l10n:"text"`

	StarColor string `json:"starColor,omitempty" ct:"color,maxlen=200,sec=style,label=星星颜色" l10n:"-"`

	EmptyColor string `json:"emptyColor,omitempty" ct:"color,maxlen=200,sec=style,label=未点亮底星色" l10n:"-"`

	Size string `json:"size,omitempty" ct:"dimension,maxlen=20,sec=style,label=星星大小" l10n:"-"`

	Style string `json:"style,omitempty" ct:"select,stars=经典星标,pebble=卵石弹亮,satisfaction=五级笑脸,default=stars,sec=style,label=展示形态" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "评分",
		Hint:            "星形评分",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"value": 4.5,
			"max":   5,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.Max < 0 {
		return fmt.Errorf("评分星数不能为负: %d", p.Max)
	}
	if p.Value < 0 {
		return fmt.Errorf("评分值不能为负: %v", p.Value)
	}
	max := effectiveMax(p)
	if max > maxLimit {
		return fmt.Errorf("评分星数不能超过 %d: %d", maxLimit, max)
	}
	if p.Value > float64(max) {
		return fmt.Errorf("评分值 %v 超过上限 %d", p.Value, max)
	}
	switch strings.TrimSpace(p.Style) {
	case "", "stars", "pebble", "satisfaction":
	default:
		return fmt.Errorf("无效的评分形态: %q", p.Style)
	}
	return nil
}

func effectiveMax(p *Props) int {
	if p.Max <= 0 {
		return defaultMax
	}
	return p.Max
}

func fullCount(p *Props) int {
	n := int(math.Floor(p.Value))
	if n < 0 {
		n = 0
	}
	if m := effectiveMax(p); n > m {
		n = m
	}
	return n
}

// halfThreshold 是半星的门槛：不足半星按空星画，4.2 不再被画成 4.5。
const halfThreshold = 0.5

func hasHalf(p *Props) bool {
	v := p.Value
	if v < 0 {
		v = 0
	}
	frac := v - math.Floor(v)
	return frac >= halfThreshold && fullCount(p) < effectiveMax(p)
}

//go:embed rating.css
var ratingCSS string

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	style := strings.TrimSpace(p.Style)
	vars := map[string]string{
		"star":        orDefault(p.StarColor, "var(--sky-c-warning, #f59e0b)"),
		"empty_color": strings.TrimSpace(p.EmptyColor),
		"size":        orDefault(p.Size, "1rem"),
		"has_caption": core.BoolVar(strings.TrimSpace(p.Caption) != ""),
		"is_pebble":   core.BoolVar(style == "pebble"),
		"is_face":     core.BoolVar(style == "satisfaction"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, ratingCSS, vars); err != nil {

		core.ReportCSSCompileFailure("rating", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"icon": "sky-star"})
	core.RegisterTemplate("rating", ratingTemplate)
}

//go:embed rating.html
var ratingTemplate string
