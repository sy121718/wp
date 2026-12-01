package stepper

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

// StepView 是单个步骤的渲染数据：状态决定圆点配色与内容（对勾 / 序号）。
type StepView struct {
	Label   string
	Desc    string
	HasDesc bool
	Index   int
	Number  int
	Done    bool
	Current bool
	IsLast  bool
}

type View struct {
	Steps       []StepView
	Vertical    bool
	ShowNumbers bool
	LabelsRight bool
	LabelsHide  bool

	// Progress 是已完成连线占比（当前步之前的连接数 / 总连接数），用于进度线宽度。
	Progress int
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props) View {
	current := effectiveCurrent(p)
	steps := make([]StepView, 0, len(p.Steps))
	for i, s := range p.Steps {
		desc := strings.TrimSpace(s.Desc)
		steps = append(steps, StepView{
			Label:   strings.TrimSpace(s.Label),
			Desc:    desc,
			HasDesc: desc != "",
			Index:   i,
			Number:  i + 1,
			Done:    i+1 < current,
			Current: i+1 == current,
			IsLast:  i == len(p.Steps)-1,
		})
	}
	// 连线进度：当前步之前的连接全部点亮。只有一条时给 0，避免除零。
	progress := 0
	if len(p.Steps) > 1 {
		progress = (current - 1) * 100 / (len(p.Steps) - 1)
	}
	return View{
		Steps:       steps,
		Vertical:    p.Orientation == "vertical",
		ShowNumbers: p.ShowNumbers,
		LabelsRight: p.LabelPosition == "right",
		LabelsHide:  p.LabelPosition == "hidden",
		Progress:    progress,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)

	core.ApplyI18n(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "stepper",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
