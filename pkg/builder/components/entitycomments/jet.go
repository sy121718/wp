package entitycomments

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type DemoComment struct {
	Author  string
	Time    string
	Body    string
	Replies []DemoComment
}

type RatingTier struct {
	Stars int
	Pct   int
	Count int
}

type View struct {
	Static            bool
	Heading           string
	Placeholder       string
	ProjectID         string
	EntityType        string
	EntityID          string
	PageSize          int
	ShowRatingSummary bool
	DemoScore         string
	DemoReviewTotal   int
	RatingTiers       []RatingTier
	ListURL           string
	SubmitURL         string
	SessionURL        string
	LoginURL          string
	DemoItems         []DemoComment
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		Heading:           strings.TrimSpace(p.Heading),
		Placeholder:       strings.TrimSpace(p.Placeholder),
		PageSize:          effectivePageSize(p),
		ShowRatingSummary: p.ShowRatingSummary,
		LoginURL:          safeLoginURL(p.LoginURL),
	}
	if view.ShowRatingSummary {
		view.DemoScore = "4.8"
		view.DemoReviewTotal = 36
		view.RatingTiers = []RatingTier{
			{Stars: 5, Pct: 78, Count: 28},
			{Stars: 4, Pct: 14, Count: 5},
			{Stars: 3, Pct: 5, Count: 2},
			{Stars: 2, Pct: 3, Count: 1},
			{Stars: 1, Pct: 0, Count: 0},
		}
	}
	if effectiveMode(p) == ModeStatic {
		view.Static = true
		view.DemoItems = []DemoComment{
			{
				Author: "陈先生",
				Time:   "2 天前",
				Body:   "实操细节拆解得很透彻，特别是动态边界和缓存隔离那一段很有启发。",
				Replies: []DemoComment{
					{Author: "官方编辑部", Time: "1 天前", Body: "感谢认可，后续会补充更多线上压测对比数据。"},
				},
			},
			{
				Author: "林女士",
				Time:   "5 天前",
				Body:   "已经按照这套结构改造详情页，移动端阅读体验提升明显。",
			},
		}
		return view, nil
	}

	if ctx == nil || strings.TrimSpace(ctx.ProjectID) == "" {
		return View{}, fmt.Errorf("%w: 当前缺少工程上下文，请放入详情模板或切换为静态示例模式", core.ErrIncompleteNode)
	}
	entType := strings.TrimSpace(p.EntityType)
	entID := strings.TrimSpace(p.EntityID)
	if ctxType, ctxID := ctx.ArchiveEntity(); entType == "" || entID == "" {
		if entType == "" {
			entType = strings.TrimSpace(ctxType)
		}
		if entID == "" {
			entID = strings.TrimSpace(ctxID)
		}
	}
	if entType == "" || entID == "" {
		return View{}, fmt.Errorf("%w: 请将评论区放在文章或商品详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
	}

	projID := strings.TrimSpace(ctx.ProjectID)
	q := url.Values{
		"projectId":  {projID},
		"entityType": {entType},
		"entityId":   {entID},
		"pageSize":   {strconv.Itoa(view.PageSize)},
	}
	sq := url.Values{"projectId": {projID}}

	view.ProjectID = projID
	view.EntityType = entType
	view.EntityID = entID
	view.ListURL = "/api/site/comments?" + q.Encode()
	view.SubmitURL = "/api/site/comments"
	view.SessionURL = "/api/site/user/session?" + sq.Encode()
	return view, nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	classes = []string{"form-textarea", "btn", "btn-primary"}
	if v.Static {
		return nil, classes
	}
	return []string{"data-entity-comments"}, append(classes, "btn-ghost", "btn-sm")
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view, err := BuildView(&p, ctx)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "entity_comments",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
