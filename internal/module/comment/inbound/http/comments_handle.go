package commenthttp

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// CommentsPageTemplate 是评论管理整页模板。
const CommentsPageTemplate = "admin/comment/comments.html"

type commentProjectLister interface {
	List(ctx context.Context) ([]projectdto.ProjectResp, error)
}

type commentsPageData struct {
	Projects        []projectdto.ProjectResp
	SelectedProject string
	Rows            []commentRow
	StatusOptions   []commentdto.CommentOptionResp
	EntityOptions   []commentdto.CommentOptionResp

	FilterStatus      string
	FilterStatuses    []string
	FilterEntity      string
	FilterEntityTypes []string
	FilterEntityID    string
	FilterEntityKw    string
	FilterKeyword     string
	HasFilter         bool
	FilterValues      commentdto.CommentFilterValues

	Total int64
	Page  int

	NoProject bool

	LoadErr string

	HasRows bool

	Pagination pagination.Page
}

func (h *Handle) render(c *web.Ctx, d *commentsPageData) {
	d.Pagination = paginationFacts(d.Total, d.Page, d.FilterValues)
	pageview.RenderPage(c, CommentsPageTemplate, d)
}

func (h *Handle) CommentsPage(c *web.Ctx) {
	ctx := c.Request().Context()
	req, err := binding.ParseQuery[commentdto.CommentsPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "comment")
		return
	}
	data := newCommentsPageData(req)

	projects, loadErr := h.listProjects(ctx)
	if loadErr != nil {
		data.Rows = []commentRow{}
		data.LoadErr = response.MessageOf(c, "comment", loadErr)
		h.render(c, data)
		return
	}
	data.Projects = projects
	data.SelectedProject = pickCommentProject(req.ProjectID, projects)
	if data.SelectedProject == "" {
		data.NoProject = true
		data.Rows = []commentRow{}
		h.fillCommentPageOptions(data)
		h.render(c, data)
		return
	}

	data.FilterValues = buildCommentFilterValues(data)
	h.fillCommentPageOptions(data)
	h.fillCommentPageRows(c, data)
	h.render(c, data)
}

func newCommentsPageData(req *commentdto.CommentsPageQueryReq) *commentsPageData {
	statuses := mergeCommentStrings(req.Status, req.Statuses)
	entityTypes := mergeCommentStrings(req.EntityType, req.EntityTypes)
	entityID := strings.TrimSpace(req.EntityID)
	entityKw := strings.TrimSpace(req.EntityKeyword)
	keyword := strings.TrimSpace(req.Keyword)
	return &commentsPageData{
		StatusOptions:     commentStatusOptions(nil),
		FilterStatus:      firstCommentString(statuses),
		FilterStatuses:    statuses,
		FilterEntity:      firstCommentString(entityTypes),
		FilterEntityTypes: entityTypes,
		FilterEntityID:    entityID,
		FilterEntityKw:    entityKw,
		FilterKeyword:     keyword,
		HasFilter:         len(statuses) > 0 || len(entityTypes) > 0 || entityID != "" || entityKw != "" || keyword != "",
		Page:              req.Page,
	}
}

func buildCommentFilterValues(d *commentsPageData) commentdto.CommentFilterValues {
	return commentdto.CommentFilterValues{
		Project:       d.SelectedProject,
		Status:        d.FilterStatus,
		Statuses:      d.FilterStatuses,
		EntityType:    d.FilterEntity,
		EntityTypes:   d.FilterEntityTypes,
		EntityID:      d.FilterEntityID,
		EntityKeyword: d.FilterEntityKw,
		Keyword:       d.FilterKeyword,
	}
}

// fillCommentPageOptions 交枚举选项事实；文案仍由模板取词。
func (h *Handle) fillCommentPageOptions(d *commentsPageData) {
	d.StatusOptions = commentStatusOptions(d.FilterStatuses)
	d.EntityOptions = commentEntityOptions(h.svc, d.FilterEntityTypes)
}

// fillCommentPageRows 取本页评论行；失败只记 LoadErr 与空行，由页面降级渲染。
func (h *Handle) fillCommentPageRows(c *web.Ctx, d *commentsPageData) {
	ctx := c.Request().Context()
	req := &commentdto.AdminListReq{
		ProjectID:   d.SelectedProject,
		Status:      d.FilterStatus,
		Statuses:    d.FilterStatuses,
		EntityType:  d.FilterEntity,
		EntityTypes: d.FilterEntityTypes,
		EntityID:    d.FilterEntityID,
		Keyword:     d.FilterKeyword,
		Page:        d.Page,
		PageSize:    commentsPageSize,
	}
	// 手输的对象关键词先由业务模块的只读检索解析成 id 集合；解析不出就是「没有匹配的评论」，
	// 而不是退化成不过滤 —— 那会让筛选看起来生效却返回全量。
	if req.EntityID == "" && d.FilterEntityKw != "" {
		lookupType := ""
		if len(d.FilterEntityTypes) == 1 {
			lookupType = d.FilterEntityTypes[0]
		}
		req.EntityIDs = h.matchEntityIDs(ctx, d.SelectedProject, lookupType, d.FilterEntityKw)
		if len(req.EntityIDs) == 0 {
			d.Rows = []commentRow{}
			d.Total = 0
			return
		}
	}
	res, listErr := h.svc.AdminList(ctx, req)
	if listErr != nil {
		if d.LoadErr == "" {
			d.LoadErr = response.MessageOf(c, "comment", listErr)
		}
		d.Rows = []commentRow{}
		return
	}
	labels := commentEntityLabelMap(h.svc)
	rows := make([]commentRow, 0, len(res.Items))
	for _, item := range res.Items {
		rows = append(rows, commentRowOf(labels, item))
	}
	d.Rows = rows
	d.Total = res.Total
	d.Page = res.Page
}

// matchEntityIDs 用装配进来的只读检索把关键词翻成实体 id；未装配时只按 id 片段匹配。
func (h *Handle) matchEntityIDs(ctx context.Context, projectID, entityType, keyword string) []string {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil
	}
	if h.lookup != nil {
		if ids, err := h.lookup.MatchEntityIDs(ctx, projectID, entityType, keyword, commentEntityMatchLimit); err == nil {
			return ids
		}
	}
	return nil
}

func (h *Handle) listProjects(ctx context.Context) ([]projectdto.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
}

const (
	commentsPath     = "/admin/comments"
	commentsPageSize = 20

	// commentEntityMatchLimit 是一次对象关键词最多解析出的实体数：
	// 解析结果会变成 SQL 的 IN 清单，不能无上界。
	commentEntityMatchLimit = 50
)

type commentRow struct {
	ID          int64
	Body        string
	EntityType  string
	EntityKey   string
	EntityLabel string
	EntityID    string
	UserID      uint64
	Status      string
	StatusKey   string
	StatusFallb string

	StatusClass string
	CreateTime  string

	Reviewed string
	IsReply  bool
}

func commentRowOf(entityLabels map[string]commentEntityLabel,
	item commentdto.AdminItem) commentRow {
	entity := entityLabels[item.EntityType]
	pair := commentenums.StatusLabel(item.Status)
	row := commentRow{
		ID:          item.ID,
		Body:        item.Body,
		EntityType:  item.EntityType,
		EntityKey:   entity.Key,
		EntityLabel: firstNonEmpty(entity.Label, item.EntityType),
		EntityID:    item.EntityID,
		UserID:      item.UserID,
		Status:      item.Status,
		StatusKey:   pair.Key,
		StatusFallb: pair.Fallback,
		StatusClass: commentStatusClass(item.Status),
		CreateTime:  item.CreateTime.Time().Format("2006-01-02 15:04"),
		IsReply:     item.IsReply,
	}
	if item.ReviewedAt != nil {
		when := item.ReviewedAt.Time().Format("2006-01-02 15:04")
		if item.ReviewerID != nil {

			row.Reviewed = when + " · #" + strconv.FormatUint(*item.ReviewerID, 10)
		} else {
			row.Reviewed = when
		}
	}
	return row
}

func commentStatusClass(status string) string {
	switch status {
	case commentenums.StatusApproved:
		return "badge-success"
	case commentenums.StatusRejected:
		return "badge-warning"
	case commentenums.StatusSpam:
		return "badge-danger"
	default:
		return "badge"
	}
}

func pickCommentProject(requested string, projects []projectdto.ProjectResp) string {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		for _, p := range projects {
			if p.ID == requested {
				return requested
			}
		}
	}
	if len(projects) > 0 {
		return projects[0].ID
	}
	return ""
}

func commentStatusOptions(selected []string) []commentdto.CommentOptionResp {
	selectedSet := commentSelectedSet(selected)
	out := make([]commentdto.CommentOptionResp, 0, len(commentenums.Statuses())+1)
	out = append(out, commentdto.CommentOptionResp{
		Value:      "",
		LabelKey:   commentenums.LabelKeyFilterAll,
		LabelFallb: commentenums.LabelFilterAll,
		Selected:   len(selectedSet) == 0,
	})
	for _, status := range commentenums.Statuses() {
		pair := commentenums.StatusLabel(status)
		_, ok := selectedSet[status]
		out = append(out, commentdto.CommentOptionResp{
			Value:      status,
			LabelKey:   pair.Key,
			LabelFallb: pair.Fallback,
			Selected:   ok,
		})
	}
	return out
}

func commentEntityOptions(svc commentcontract.CommentService, selected []string) []commentdto.CommentOptionResp {
	selectedSet := commentSelectedSet(selected)
	out := []commentdto.CommentOptionResp{{
		Value:      "",
		LabelKey:   commentenums.LabelKeyFilterAll,
		LabelFallb: commentenums.LabelFilterAll,
		Selected:   len(selectedSet) == 0,
	}}
	if svc == nil {
		return out
	}
	for _, et := range svc.EntityTypeLabels(nil) {
		_, ok := selectedSet[et.Type]
		out = append(out, commentdto.CommentOptionResp{
			Value:      et.Type,
			LabelKey:   et.Key,
			LabelFallb: et.Label,
			Selected:   ok,
		})
	}
	return out
}

type commentEntityLabel struct {
	Key   string
	Label string
}

func commentEntityLabelMap(svc commentcontract.CommentService) map[string]commentEntityLabel {
	out := map[string]commentEntityLabel{}
	if svc == nil {
		return out
	}
	for _, et := range svc.EntityTypeLabels(nil) {
		out[et.Type] = commentEntityLabel{Key: et.Key, Label: et.Label}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func paginationFacts(total int64, page int, f commentdto.CommentFilterValues) pagination.Page {
	q := url.Values{}
	q.Set("project", f.Project)
	for _, s := range mergeCommentStrings(f.Status, f.Statuses) {
		q.Add("status", s)
	}
	for _, et := range mergeCommentStrings(f.EntityType, f.EntityTypes) {
		q.Add("entityType", et)
	}
	if f.EntityID != "" {
		q.Set("entityId", f.EntityID)
	}
	if f.EntityKeyword != "" {
		q.Set("entityKw", f.EntityKeyword)
	}
	if f.Keyword != "" {
		q.Set("keyword", f.Keyword)
	}
	return pagination.Page{
		Total: total, Page: page, Limit: commentsPageSize,
		Base: commentsPath + "?" + q.Encode(),
	}
}

func mergeCommentStrings(single string, many []string) []string {
	seen := make(map[string]struct{}, len(many)+1)
	out := make([]string, 0, len(many)+1)
	appendVal := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	appendVal(single)
	for _, v := range many {
		appendVal(v)
	}
	return out
}

func firstCommentString(vals []string) string {
	if len(vals) > 0 {
		return vals[0]
	}
	return ""
}

func commentSelectedSet(vals []string) map[string]struct{} {
	out := make(map[string]struct{}, len(vals))
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			out[trimmed] = struct{}{}
		}
	}
	return out
}
