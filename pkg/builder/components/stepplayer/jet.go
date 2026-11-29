package stepplayer

import (
	"strconv"

	"go_wp/pkg/builder/core"
)

// CompileCSS 是 core.AtomViewOf 要求的样式编译出口。
func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// StepView 是单个步骤在模板中的展示形状。
type StepView struct {
	Label string

	Number string

	State string

	Current bool

	Done bool

	ShowNumber bool
}

// View 是分段步骤条的模板数据。
type View struct {
	Steps []StepView

	Vertical bool

	Visible bool

	Count string

	Now string
}

// BuildView 按当前步派生每一步的完成 / 播放中 / 待办状态。
func BuildView(p *Props) View {
	labels := parseSteps(p.Steps)
	now := effectiveCurrent(p, len(labels))
	v := View{
		Vertical: effectiveOrientation(p) == OrientationVertical,
		Visible:  len(labels) > 0,
		Count:    strconv.Itoa(len(labels)),
		Now:      strconv.Itoa(now),
		Steps:    make([]StepView, 0, len(labels)),
	}
	for i, label := range labels {
		n := i + 1
		state := StepTodo
		if now > 0 && n < now {
			state = StepDone
		}
		if now > 0 && n == now {
			state = StepCurrent
		}
		v.Steps = append(v.Steps, StepView{
			Label:      label,
			Number:     strconv.Itoa(n),
			State:      state,
			Current:    state == StepCurrent,
			Done:       state == StepDone,
			ShowNumber: p.ShowNumbers,
		})
	}
	return v
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "stepplayer", CompileCSS, BuildView)
}
