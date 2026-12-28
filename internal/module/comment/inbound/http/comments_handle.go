package commenthttp

import (
	"context"
	"strings"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	commentservice "go_wp/internal/module/comment/service"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"

	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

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

func (h *Handle) CommentsPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[commentdto.CommentsPageQueryReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()
	projects, loadErr := h.listProjects(ctx)
	if loadErr != nil {
		return nil, loadErr
	}
	projectID := pickCommentProject(req.ProjectID, projects)
	filter, hasFilter := commentservice.ReviewFilter(projectID, req)
	data := &commentsPageData{
		Projects: projects, SelectedProject: projectID,
		EntityOptions: commentEntityOptions(h.svc), StatusOptions: commentStatusOptions(),
		FilterStatuses: filter.Statuses, FilterEntityTypes: filter.EntityTypes,
		FilterEntityID: filter.EntityID, FilterKeyword: filter.Keyword, HasFilter: hasFilter,
	}
	if data.SelectedProject == "" {
		data.NoProject = true
		data.Rows = []commentRow{}
		return data, nil
	}

	err = h.fillCommentPageRows(ctx, data, filter)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) fillCommentPageRows(ctx context.Context, d *commentsPageData, req *commentdto.AdminListReq) error {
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
	commentdto.AdminItem
	EntityKey, EntityLabel string
	StatusKey, StatusFallb string
}

func commentRowOf(entityLabels map[string]commentEntityLabel, item commentdto.AdminItem) commentRow {
	entity := entityLabels[item.EntityType]
	pair := commentenums.StatusLabel(item.Status)
	return commentRow{AdminItem: item, EntityKey: entity.Key, EntityLabel: utils.FirstNonEmpty(entity.Label, item.EntityType), StatusKey: pair.Key, StatusFallb: pair.Fallback}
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

func commentStatusOptions() []commentdto.CommentOptionResp {
	statuses := commentenums.Statuses()
	out := make([]commentdto.CommentOptionResp, 0, len(statuses))
	for _, status := range statuses {
		pair := commentenums.StatusLabel(status)
		out = append(out, commentdto.CommentOptionResp{Value: status, LabelKey: pair.Key, LabelFallb: pair.Fallback})
	}
	return out
}

func commentEntityOptions(svc commentcontract.CommentService) []commentdto.CommentOptionResp {
	if svc == nil {
		return nil
	}
	types := svc.EntityTypeLabels()
	out := make([]commentdto.CommentOptionResp, 0, len(types))
	for _, et := range types {
		out = append(out, commentdto.CommentOptionResp{Value: et.Type, LabelKey: et.Key, LabelFallb: et.Label})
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
