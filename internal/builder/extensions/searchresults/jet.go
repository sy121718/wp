package searchresults

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	IsModal         bool
	Placeholder     string
	BaseFragmentURL string
	EmptyQuery      string
	NoResults       string
	Notice          string

	LabelSR     string
	SubmitText  string
	TriggerText string
	CloseText   string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props, projectID, lang string) View {
	trigger := ""
	if p != nil {
		trigger = strings.TrimSpace(p.TriggerLabel)
	}
	view := View{
		IsModal:     effectiveMode(p) == ModeModal,
		Placeholder: effectivePlaceholder(p),
		LabelSR:     fallbackLabel,
		SubmitText:  fallbackSubmit,
		TriggerText: trigger,
		CloseText:   "关闭",
	}
	if strings.TrimSpace(projectID) == "" {
		view.Notice = "站内搜索暂不可用（未取到站点工程）"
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
	if v.Notice != "" {
		return nil, nil
	}
	attrs = []string{"data-site-read", "data-site-view", "data-site-search"}
	if v.IsModal {
		attrs = append(attrs, "data-search-modal")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)

	core.ApplyI18n(&view, ctx)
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
