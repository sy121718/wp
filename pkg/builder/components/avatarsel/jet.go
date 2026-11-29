package avatarsel

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type PersonView struct {
	Label   string
	Value   string
	Avatar  string
	HasImg  bool
	Initial string
	// Name 每人重复一份：Jet 不支持在 range 内取父作用域。
	Name string
}

type View struct {
	People []PersonView
	Label  string
	Name   string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	people := make([]PersonView, 0, len(p.People))
	for _, pp := range p.People {
		label := strings.TrimSpace(pp.Label)
		val := strings.TrimSpace(pp.Value)
		if val == "" {
			val = label
		}
		avatar := strings.TrimSpace(pp.Avatar)
		initial := ""
		if runes := []rune(label); len(runes) > 0 {
			initial = string(runes[0])
		}
		people = append(people, PersonView{
			Label: label, Value: val, Avatar: avatar, HasImg: avatar != "", Initial: initial,
		})
	}
	name := strings.TrimSpace(p.Name)
	for i := range people {
		people[i].Name = name
	}
	return View{People: people, Label: strings.TrimSpace(p.Label), Name: name}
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
	return &core.NodeView{Type: Type, Template: "avatarsel", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
