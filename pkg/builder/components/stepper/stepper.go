// Package stepper 实现步骤指示器：展示流程进行到哪一步。
//
// 语料来源 Motion Prompt #1-046（Step indicator）的运动规格：
// 已完成步骤显示对勾、当前步骤高亮、未到达步骤白底灰边，连线按进度增长。
// 这里是静态展示组件：当前步由作者配置，交互（点下一步）归宿主页面。
package stepper

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.stepper"

const (
	defaultCurrent = 1
	maxSteps       = 12
	maxLabelLen    = 60
	maxDescLen     = 160
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("stepper", stepperTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) Translatable() []string { return []string{"label", "desc"} }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"current": 2,
			"steps": []any{
				map[string]any{"label": "填写资料"},
				map[string]any{"label": "确认信息"},
				map[string]any{"label": "支付"},
				map[string]any{"label": "完成"},
			},
		},
		DisplayName: "步骤指示器",
		Hint:        "多步骤流程进度",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "steps", Field: "label", Noun: "步骤", Label: "步骤名",
		AddText: "+ 添加步骤",
		Extra: []core.RepeaterExtra{
			{Key: "desc", Label: "步骤说明", Kind: "text"},
		},
		Plain: true,
	}
}

type Step struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`
	Desc  string `json:"desc,omitempty" l10n:"plain"`
}

type Props struct {
	Steps []Step `json:"steps,omitempty"`

	// Current 是当前进行到第几步（从 1 起）。小于它的是已完成、等于它是当前、大于它是未到达。
	Current int `json:"current,omitempty" ct:"int,min=1,max=12,sec=content,label=当前步骤"`

	Orientation string `json:"orientation,omitempty" ct:"select,horizontal=横向,vertical=竖向,default=horizontal,sec=style,label=方向" l10n:"-"`

	ShowNumbers bool `json:"showNumbers,omitempty" ct:"bool,sec=style,label=未完成显示序号"`

	LabelPosition string `json:"labelPosition,omitempty" ct:"select,below=下方,right=右侧,hidden=隐藏,default=below,sec=style,label=文字位置" l10n:"-"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=进行中颜色" l10n:"-"`

	DoneColor string `json:"doneColor,omitempty" ct:"color,maxlen=200,sec=style,label=已完成颜色" l10n:"-"`

	LineColor string `json:"lineColor,omitempty" ct:"color,maxlen=200,sec=style,label=连接线颜色" l10n:"-"`

	DotSize int `json:"dotSize,omitempty" ct:"int,min=16,max=64,sec=style,label=圆点尺寸(px)"`

	// Animate 让连线按进度增长（语料里的 0.3s 增长），减弱动效时降级为直接到位。
	Animate bool `json:"animate,omitempty" ct:"bool,sec=motion,label=进度线动画"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return nil
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	// 非法配置先于“缺内容”判定。
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if len(p.Steps) == 0 {
		return fmt.Errorf("%w: 节点 %s: 步骤指示器至少需要一个步骤", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Steps) > maxSteps {
		return fmt.Errorf("节点 %s: 步骤最多 %d 个（当前 %d）", node.ID, maxSteps, len(p.Steps))
	}
	for i, s := range p.Steps {
		if strings.TrimSpace(s.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个步骤缺少名称", node.ID, i+1)
		}
		if len([]rune(s.Label)) > maxLabelLen {
			return fmt.Errorf("节点 %s: 第 %d 个步骤名过长（上限 %d 字）", node.ID, i+1, maxLabelLen)
		}
		if len([]rune(s.Desc)) > maxDescLen {
			return fmt.Errorf("节点 %s: 第 %d 个步骤说明过长（上限 %d 字）", node.ID, i+1, maxDescLen)
		}
	}
	if p.Current < 1 || p.Current > len(p.Steps) {
		return fmt.Errorf("节点 %s: 当前步骤 %d 超出范围（1~%d）", node.ID, p.Current, len(p.Steps))
	}
	return nil
}

func effectiveCurrent(p *Props) int {
	c := p.Current
	if c <= 0 {
		c = defaultCurrent
	}
	if c > len(p.Steps) {
		c = len(p.Steps)
	}
	return c
}

func effectiveDotSize(p *Props) int {
	if p.DotSize <= 0 {
		return 28
	}
	return p.DotSize
}

//go:embed stepper.css
var stepperCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	// 状态（done / current / todo）由模板的 is-done / is-current 类表达，
	// 这里只给全局变量，避免为每个步骤各生成一条几乎相同的规则。
	hasDesc := false
	for _, s := range p.Steps {
		if strings.TrimSpace(s.Desc) != "" {
			hasDesc = true
			break
		}
	}
	vars := map[string]string{
		"vertical":     core.BoolVar(p.Orientation == "vertical"),
		"labels_right": core.BoolVar(p.LabelPosition == "right"),
		"labels_hide":  core.BoolVar(p.LabelPosition == "hidden"),
		"animate":      core.BoolVar(p.Animate),
		"has_desc":     core.BoolVar(hasDesc),
		"dot_size":     strconv.Itoa(effectiveDotSize(p)) + "px",
		"done_color":   colorOr(p.DoneColor, "var(--sky-c-primary, #2563eb)"),
		"active_color": colorOr(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"line_color":   colorOr(p.LineColor, "var(--sky-c-border, #e5e7eb)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, stepperCSS, vars); err != nil {
		panic(fmt.Sprintf("stepper 组件样式解析失败: %v", err))
	}
}

// colorOr 空值给兜底令牌，保证无主题页面（纯静态产物）不丢色。
func colorOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed stepper.jet
var stepperTemplate string
