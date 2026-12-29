// Package balancepoll 实现双选项天平投票组件：两侧投票后横梁按阻尼弹簧物理动态倾斜，托盘反向旋转保持水平。
package balancepoll

import (
	_ "embed"
	"fmt"
	"math"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.balancepoll"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-bp-question"})
	core.RegisterTemplate("balancepoll", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initBalancePoll"},
		Feats:         []string{"data-balancepoll"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是天平投票组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "天平投票",
		Hint:            "双选项动态天平投票",
		PaletteCategory: core.PaletteCategoryMarketing,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"天平", "投票", "PK", "对比", "balance", "poll", "vote"},
		DefaultProps: map[string]any{
			"question":   "你更偏爱哪一种交互节奏？",
			"leftLabel":  "极简克制",
			"rightLabel": "灵动弹性",
			"leftVotes":  58,
			"rightVotes": 42,
		},
		ContentKeys:   []string{"question", "leftLabel", "rightLabel"},
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(n *core.Node, ids map[string]bool) error {
	return Widget.Validate(n, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Question string `json:"question,omitempty" ct:"text,maxlen=120,sec=content,label=投票问题" l10n:"plain"`

	LeftLabel string `json:"leftLabel,omitempty" ct:"text,maxlen=40,sec=content,label=左方选项" l10n:"plain"`

	RightLabel string `json:"rightLabel,omitempty" ct:"text,maxlen=40,sec=content,label=右方选项" l10n:"plain"`

	LeftVotes int `json:"leftVotes,omitempty" ct:"int,min=0,max=999999,sec=content,label=左方初始票数"`

	RightVotes int `json:"rightVotes,omitempty" ct:"int,min=0,max=999999,sec=content,label=右方初始票数"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=左方主色" l10n:"-"`

	SecondaryColor string `json:"secondaryColor,omitempty" ct:"color,maxlen=200,sec=style,label=右方强调色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if strings.TrimSpace(p.LeftLabel) == "" || strings.TrimSpace(p.RightLabel) == "" {
		return fmt.Errorf("%w: 天平投票必须同时填写左方与右方选项", core.ErrIncompleteNode)
	}
	if p.LeftVotes < 0 || p.RightVotes < 0 {
		return fmt.Errorf("票数不能为负数")
	}
	return nil
}

//go:embed balancepoll.css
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
	secondary := strings.TrimSpace(p.SecondaryColor)
	if secondary == "" {
		secondary = "var(--sky-c-accent, #7c3aed)"
	}

	left, right := max(0, p.LeftVotes), max(0, p.RightVotes)
	total := left + right
	leftPct := 50
	angle := 0.0
	if total > 0 {
		leftPct = int(math.Round(float64(left) * 100 / float64(total)))
		angle = float64(right-left) / float64(total) * 16.0
		if angle > 14 {
			angle = 14
		} else if angle < -14 {
			angle = -14
		}
	}

	vars := map[string]string{
		"accent":    accent,
		"secondary": secondary,
		"initAngle": fmt.Sprintf("%.2fdeg", angle),
		"leftPct":   fmt.Sprintf("%d%%", leftPct),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("balancepoll", err)
	}
}

//go:embed balancepoll.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
