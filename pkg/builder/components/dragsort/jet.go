package dragsort

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label string

	Value string

	Index int

	// Pos 是 1 起的位置序号：aria-posinset 从 1 开始，模板直接用它。
	Pos int

	// HasLink 时整项文字是链接；拖动依旧以项为单位。
	HasLink bool

	Href string

	// ShowHandle 在每项上重复一份：Jet 的 range 里取不到父作用域。
	ShowHandle bool
}

type View struct {
	Items []ItemView

	Name string

	Handle bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-dragsort"}, nil
}

// BuildView 归一渲染数据：value 留空回落 label，链接补站点语言前缀。
func BuildView(p *Props, siteLink func(string) string) View {
	handle := handleOf(p)
	items := make([]ItemView, 0, len(p.Items))
	for i, it := range p.Items {
		val := strings.TrimSpace(it.Value)
		if val == "" {
			val = strings.TrimSpace(it.Label)
		}
		iv := ItemView{Label: strings.TrimSpace(it.Label), Value: val, Index: i, Pos: i + 1, ShowHandle: handle}
		if link := strings.TrimSpace(it.Link); link != "" && core.IsSafeURL(link) {
			iv.HasLink = true
			iv.Href = core.SiteLinkOrSame(siteLink, link)
		}
		items = append(items, iv)
	}
	return View{Items: items, Name: strings.TrimSpace(p.Name), Handle: handle}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ResolveSiteLink)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "dragsort", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
