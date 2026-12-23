package commenthttp

import (
	"context"
	"strconv"
	"strings"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	commentservice "go_wp/internal/module/comment/service"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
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

	FilterStatuses    []string
	FilterEntityTypes []string
	FilterEntityID    string
	FilterKeyword     string
	HasFilter         bool

	NoProject bool

	Pagination pagination.Page
}

func (h *Handle) CommentsPage(c *web.Ctx) {
	ctx := c.Request().Context()
	req, err := binding.Query[commentdto.CommentsPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "comment")
		return
	}
	data := newCommentsPageData(req)

	projects, loadErr := h.listProjects(ctx)
	if loadErr != nil {
		pageview.FailScene(c, "comment", loadErr)
		return
	}
	data.Projects = projects
	data.SelectedProject = pickCommentProject(req.ProjectID, projects)
	if data.SelectedProject == "" {
		data.NoProject = true
		data.Rows = []commentRow{}
		h.fillCommentPageOptions(data)
		pageview.RenderPage(c, CommentsPageTemplate, data)
		return
	}

	h.fillCommentPageOptions(data)
	if err := h.fillCommentPageRows(ctx, data, req); err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	pageview.RenderPage(c, CommentsPageTemplate, data)
}

func newCommentsPageData(req *commentdto.CommentsPageQueryReq) *commentsPageData {
	statuses := utils.MergeTrimmed(req.Status, req.Statuses)
	entityTypes := utils.MergeTrimmed(req.EntityType, req.EntityTypes)
	entityID := strings.TrimSpace(req.EntityID)
	entityKw := strings.TrimSpace(req.EntityKeyword)
	keyword := strings.TrimSpace(req.Keyword)
	return &commentsPageData{
		StatusOptions:     commentStatusOptions(nil),
		FilterStatuses:    statuses,
		FilterEntityTypes: entityTypes,
		FilterEntityID:    entityID,
		FilterKeyword:     keyword,
		HasFilter:         len(statuses) > 0 || len(entityTypes) > 0 || entityID != "" || entityKw != "" || keyword != "",
	}
}

// fillCommentPageOptions 交枚举选项事实；文案仍由模板取词。
func (h *Handle) fillCommentPageOptions(d *commentsPageData) {
	d.StatusOptions = commentStatusOptions(d.FilterStatuses)
	d.EntityOptions = commentEntityOptions(h.svc, d.FilterEntityTypes)
}

func (h *Handle) fillCommentPageRows(ctx context.Context, d *commentsPageData, query *commentdto.CommentsPageQueryReq) error {
	req, err := commentservice.ReviewFilter(ctx, h.lookup, d.SelectedProject, query)
	if err != nil || req == nil {
		return err
	}
	res, err := h.svc.AdminList(ctx, req)
	if err != nil {
		return err
	}
	labels := commentEntityLabelMap(h.svc)
	rows := make([]commentRow, 0, len(res.Items))
	for _, item := range res.Items {
		rows = append(rows, commentRowOf(labels, item))
	}
	d.Rows = rows
	d.Pagination = res.Paging()
	return nil
}

func (h *Handle) listProjects(ctx context.Context) ([]projectdto.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
}

type commentRow struct {
	ID               int64
	Body             string
	EntityType       string
	EntityKey        string
	EntityLabel      string
	EntityID         string
	UserID           uint64
	AuthorName       string
	Rating           int
	VerifiedPurchase bool
	Locale           string
	Status           string
	StatusKey        string
	StatusFallb      string
	CreateTime       string

	Reviewed string
	IsReply  bool
}

func commentRowOf(entityLabels map[string]commentEntityLabel,
	item commentdto.AdminItem) commentRow {
	entity := entityLabels[item.EntityType]
	pair := commentenums.StatusLabel(item.Status)
	rating := 0
	if item.Rating != nil && *item.Rating >= 1 && *item.Rating <= 5 {
		rating = *item.Rating
	}
	row := commentRow{
		ID:               item.ID,
		Body:             item.Body,
		EntityType:       item.EntityType,
		EntityKey:        entity.Key,
		EntityLabel:      firstNonEmpty(entity.Label, item.EntityType),
		EntityID:         item.EntityID,
		UserID:           item.UserID,
		AuthorName:       item.AuthorName,
		Rating:           rating,
		VerifiedPurchase: item.VerifiedPurchase,
		Locale:           item.Locale,
		Status:           item.Status,
		StatusKey:        pair.Key,
		StatusFallb:      pair.Fallback,
		CreateTime:       item.CreateTime.Time().Format("2006-01-02 15:04"),
		IsReply:          item.IsReply,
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
	for _, et := range svc.EntityTypeLabels() {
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
	for _, et := range svc.EntityTypeLabels() {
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

func commentSelectedSet(vals []string) map[string]struct{} {
	out := make(map[string]struct{}, len(vals))
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			out[trimmed] = struct{}{}
		}
	}
	return out
}
