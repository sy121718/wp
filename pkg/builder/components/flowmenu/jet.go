package flowmenu

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

// CompileCSS 把本实例的样式写进构建期样式桶。
func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// ItemView 是一条菜单行的展示事实。Href 已经过站点链接解析；
// Blank 表示需要 target=_blank（作者开了新窗口，或链接本身是外链）。
type ItemView struct {
	Label      string
	Href       string
	PreviewImg string
	Blank      bool

	// Copies 是跑马灯轨道里的同名副本序号（0 起）。第 0 份参与可访问名称，
	// 其余副本在模板里标 aria-hidden，读屏不会把同一行读多遍。
	Copies []int
}

// View 是流动菜单的渲染数据。
type View struct {
	Items []ItemView
}

func copyIndexes() []int {
	out := make([]int, copyCount)
	for i := range out {
		out[i] = i
	}
	return out
}

// BuildView 组织菜单行事实：链接过站点解析器，外链与新窗口开关合并为 Blank。
func BuildView(p *Props, siteLink func(string) string) View {
	copies := copyIndexes()
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		url := strings.TrimSpace(it.URL)
		items = append(items, ItemView{
			Label:      strings.TrimSpace(it.Label),
			Href:       core.SiteLinkOrSame(siteLink, url),
			PreviewImg: strings.TrimSpace(it.PreviewImage),
			Blank: p.OpenInNewTab ||
				strings.HasPrefix(url, "http://") ||
				strings.HasPrefix(url, "https://"),
			Copies: copies,
		})
	}
	return View{Items: items}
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

	return &core.NodeView{
		Type:     Type,
		Template: "flowmenu",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
