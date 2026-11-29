package compareimage

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	BeforeSrc, AfterSrc   string
	BeforeAlt, AfterAlt   string
	Pos                   string
	Label                 string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-compare-image"}, nil
}

func BuildView(p *Props) View {
	beforeAlt := strings.TrimSpace(p.BeforeAlt)
	if beforeAlt == "" {
		beforeAlt = "处理前"
	}
	afterAlt := strings.TrimSpace(p.AfterAlt)
	if afterAlt == "" {
		afterAlt = "处理后"
	}
	return View{
		BeforeSrc: strings.TrimSpace(p.BeforeSrc),
		AfterSrc:  strings.TrimSpace(p.AfterSrc),
		BeforeAlt: beforeAlt,
		AfterAlt:  afterAlt,
		Pos:       strconv.Itoa(initialPos(p)) + "%",
		Label:     "对比位置",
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
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "compareimage", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
