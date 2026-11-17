package commenthttp

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// CommentsPageTemplate 是评论管理整页模板。
const CommentsPageTemplate = "admin/comment/comments.html"

type commentProjectLister interface {
	List(ctx context.Context) ([]projectdto.ProjectResp, error)
}

type commentPageHandle struct {
	svc      commentcontract.CommentService
	projects commentProjectLister
}

func NewCommentPageHandle(svc commentcontract.CommentService,
	projects commentProjectLister) *commentPageHandle {
	return &commentPageHandle{svc: svc, projects: projects}
}

type commentsPageData struct {
	Menu            string
	Projects        []projectdto.ProjectResp
	SelectedProject string
	Rows            []commentRow
	StatusOptions   []commentOptionResp
	EntityOptions   []commentOptionResp

	FilterStatus string

	FilterEntity  string
	FilterKeyword string
	FilterValues  commentFilterValues

	Total int64
	Page  int

	NoProject bool

	LoadErr string

	HasRows bool

	Pagination pagination.Page
}

// commentOptionResp 只交枚举值与选中事实；
// 选项文案由模板用 t/key 取词，后端不预取。
type commentOptionResp struct {
	Value      string
	LabelKey   string
	LabelFallb string
	Selected   bool
}

func (h *commentPageHandle) render(c *gin.Context, d *commentsPageData) {
	d.Pagination = paginationFacts(d.Total, d.Page, d.FilterValues)
	pageview.RenderPage(c, CommentsPageTemplate, d)
}

func (h *commentPageHandle) CommentsPage(c *gin.Context) {
	ctx := c.Request.Context()
	req, err := binding.ParseQuery[commentdto.CommentsPageQueryReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	// 页面标题由模板 block 取词，后端不再预取。
	data := &commentsPageData{
		Menu:          "comment",
		StatusOptions: commentStatusOptions(""),
		FilterStatus:  strings.TrimSpace(req.Status),
		FilterEntity:  strings.TrimSpace(req.EntityType),
		FilterKeyword: strings.TrimSpace(req.Keyword),
		Page:          req.Page,
	}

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

	data.FilterValues = commentFilterValues{
		Project:    data.SelectedProject,
		Status:     data.FilterStatus,
		EntityType: data.FilterEntity,
		Keyword:    data.FilterKeyword,
	}
	h.fillCommentPageOptions(data)
	h.fillCommentPageRows(c, data)
	h.render(c, data)
}

// fillCommentPageOptions 交枚举选项事实；文案仍由模板取词。
func (h *commentPageHandle) fillCommentPageOptions(d *commentsPageData) {
	d.StatusOptions = commentStatusOptions(d.FilterStatus)
	d.EntityOptions = commentEntityOptions(h.svc, d.FilterEntity)
}

// fillCommentPageRows 取本页评论行；失败只记 LoadErr 与空行，由页面降级渲染。
func (h *commentPageHandle) fillCommentPageRows(c *gin.Context, d *commentsPageData) {
	res, listErr := h.svc.AdminList(c.Request.Context(), &commentdto.AdminListReq{
		ProjectID:  d.SelectedProject,
		Status:     d.FilterStatus,
		EntityType: d.FilterEntity,
		Keyword:    d.FilterKeyword,
		Page:       d.Page,
		PageSize:   commentsPageSize,
	})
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

func (h *commentPageHandle) listProjects(ctx context.Context) ([]projectdto.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
}

const (
	commentsPath     = "/admin/comments"
	commentsPageSize = 20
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

func commentStatusOptions(selected string) []commentOptionResp {
	out := make([]commentOptionResp, 0, len(commentenums.Statuses())+1)
	out = append(out, commentOptionResp{
		Value:      "",
		LabelKey:   commentenums.LabelKeyFilterAll,
		LabelFallb: commentenums.LabelFilterAll,
		Selected:   selected == "",
	})
	for _, status := range commentenums.Statuses() {
		pair := commentenums.StatusLabel(status)
		out = append(out, commentOptionResp{
			Value:      status,
			LabelKey:   pair.Key,
			LabelFallb: pair.Fallback,
			Selected:   status == selected,
		})
	}
	return out
}

func commentEntityOptions(svc commentcontract.CommentService, selected string) []commentOptionResp {
	out := []commentOptionResp{{
		Value:      "",
		LabelKey:   commentenums.LabelKeyFilterAll,
		LabelFallb: commentenums.LabelFilterAll,
		Selected:   selected == "",
	}}
	if svc == nil {
		return out
	}
	for _, et := range svc.EntityTypeLabels(nil) {
		out = append(out, commentOptionResp{
			Value:      et.Type,
			LabelKey:   et.Key,
			LabelFallb: et.Label,
			Selected:   et.Type == selected,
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

type commentFilterValues struct {
	Project    string
	Status     string
	EntityType string
	Keyword    string
}

func paginationFacts(total int64, page int, f commentFilterValues) pagination.Page {
	q := url.Values{}
	q.Set("project", f.Project)
	if f.Status != "" {
		q.Set("status", f.Status)
	}
	if f.EntityType != "" {
		q.Set("entityType", f.EntityType)
	}
	if f.Keyword != "" {
		q.Set("keyword", f.Keyword)
	}
	return pagination.Page{
		Total: total, Page: page, Limit: commentsPageSize,
		Base: commentsPath + "?" + q.Encode(),
	}
}
