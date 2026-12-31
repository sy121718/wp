package stepmeter

import (
	"go_wp/pkg/builder/core"
	"strconv"
)

type Row struct {
	Index                          int
	Label, Desc, Value, Unit, Fill string
}
type View struct {
	Steps           []Row
	Cup, Sync, Bars bool
}

func BuildView(p *Props) View {
	v := View{Cup: p.Shape == "cup", Sync: p.SyncTabs, Bars: p.SyncBars}
	for i, s := range p.Steps {
		v.Steps = append(v.Steps, Row{i + 1, s.Label, s.Desc, strconv.FormatFloat(s.Value, 'f', -1, 64), p.Unit, s.Fill})
	}
	return v
}
func (View) DeclareFeatures() ([]string, []string) {
	return []string{"data-stepmeter"}, []string{"btn"}
}
func nodeViewOf(n *core.Node, top bool, c *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(n, top, c, Type, "stepmeter", CompileCSS, BuildView)
}
