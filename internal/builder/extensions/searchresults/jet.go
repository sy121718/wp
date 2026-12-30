package searchresults

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	IsModal         bool
	Placeholder     string
	BaseFragmentURL string
	Notice          bool

	TriggerText string
	SubmitIcon  bool
	TriggerIcon bool
	SearchIcon  string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props, projectID, lang string) View {
	trigger := ""
	if p != nil {
		trigger = strings.TrimSpace(p.TriggerLabel)
	}
	icon, _ := core.IconSVGClass("search", "sky-search-icon")
	view := View{
		IsModal:     effectiveMode(p) == ModeModal,
		Placeholder: effectivePlaceholder(p),
		TriggerText: trigger,
		SubmitIcon:  p != nil && p.SubmitStyle == "icon",
		TriggerIcon: p != nil && p.TriggerStyle == "icon",
		SearchIcon:  icon,
	}
	if strings.TrimSpace(projectID) == "" {
		view.Notice = true
		return view
	}
	q := url.Values{}
	q.Set("projectId", strings.TrimSpace(projectID))
	q.Set("limit", strconv.Itoa(effectiveLimit(p)))
	if l := strings.TrimSpace(lang); l != "" {
		q.Set("lang", l)
	}
	view.BaseFragmentURL = searchResultsPath + "?" + q.Encode()
	return view
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Notice {
		return nil, nil
	}
	attrs = []string{"data-site-read", "data-site-view", "data-site-search"}
	if v.IsModal {
		attrs = append(attrs, "data-search-modal")
	}
	classes = []string{"btn", "btn-primary", "form-input"}
	if v.IsModal {
		classes = append(classes, "btn-secondary", "btn-ghost", "btn-icon")
	}
	return attrs, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)

	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "search_widget",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
