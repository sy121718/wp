package stepplayer

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

// Type 是组件在文档 AST 与组件注册表中的唯一类型名。
const Type = "core.stepplayer"

const (
	// maxStepsLen 与 steps 控件的 maxlen 一致，防止通过程序调用绕过界面限制。
	maxStepsLen = 200

	OrientationHorizontal = "horizontal"
	OrientationVertical   = "vertical"

	StepDone    = "done"
	StepCurrent = "current"
	StepTodo    = "todo"
)

// Props 是分段步骤条的静态展示属性。
type Props struct {
	// Steps 用逗号分隔的步骤标题；全角逗号同样识别，空段忽略。
	Steps string `json:"steps,omitempty" ct:"text,maxlen=200,sec=content,label=步骤标题（逗号分隔）"`

	// Current 从 1 起数，需在步骤数范围内（无步骤时不校验）。
	Current int `json:"current,omitempty" ct:"int,min=1,sec=content,label=当前步"`

	Orientation string `json:"orientation,omitempty" ct:"select,horizontal=横向,vertical=纵向,default=horizontal,sec=style,label=排列方向"`

	ShowNumbers bool `json:"showNumbers,omitempty" ct:"bool,sec=content,label=显示序号"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

// Widget 声明组件在编辑器侧的基础信息与默认值。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "分段步骤条",
		Hint:            "多步骤静态进度展示",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"steps":       "设计,开发,上线",
			"current":     1,
			"orientation": OrientationHorizontal,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,

		Translatable: []string{"steps"},
	},
}

// parseSteps 把逗号分隔的标题转成标题列表，兼容全角逗号并忽略空段。
func parseSteps(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	normalized := strings.NewReplacer("，", ",").Replace(raw)
	var out []string
	for _, part := range strings.Split(normalized, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// effectiveOrientation 把未知方向兜底为横向。
func effectiveOrientation(p *Props) string {
	if p.Orientation == OrientationVertical {
		return OrientationVertical
	}
	return OrientationHorizontal
}

// effectiveCurrent 在无步骤时返回 0，在步骤存在时把越界值夹到合法区间。
func effectiveCurrent(p *Props, total int) int {
	if total == 0 {
		return 0
	}
	if p.Current < 1 {
		return 1
	}
	if p.Current > total {
		return total
	}
	return p.Current
}

// validateExtra 校验标题长度与当前步是否落在步骤范围内。
func validateExtra(p *Props, _ string) error {
	if len([]rune(p.Steps)) > maxStepsLen {
		return fmt.Errorf("步骤标题过长（上限 %d 字符）", maxStepsLen)
	}
	total := len(parseSteps(p.Steps))
	if total == 0 {
		return nil
	}
	if p.Current < 1 {
		return fmt.Errorf("当前步必须不小于 1: %d", p.Current)
	}
	if p.Current > total {
		return fmt.Errorf("当前步 %d 超过步骤数 %d", p.Current, total)
	}
	return nil
}

//go:embed stepplayer.css
var stepplayerCSS string

// compileCSS 按实例作用域落地样式，纵向布局由 @if vertical 单独切换。
func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"vertical": core.BoolVar(effectiveOrientation(p) == OrientationVertical),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, stepplayerCSS, vars); err != nil {
		panic(fmt.Sprintf("stepplayer 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("stepplayer", stepplayerTemplate)
}

//go:embed stepplayer.jet
var stepplayerTemplate string
