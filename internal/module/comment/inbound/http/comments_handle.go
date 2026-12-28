package commenthttp

import (
	"context"
	"strings"

	commentdto "go_wp/internal/module/comment/dto"
	commentservice "go_wp/internal/module/comment/service"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web"
)

type commentProjectLister interface {
	List(ctx context.Context) ([]projectdto.ProjectResp, error)
}

type commentsPageData struct {
	Projects        []projectdto.ProjectResp
	SelectedProject string
	Rows            []commentdto.ReviewRow
	StatusOptions   []commentdto.CommentOptionResp
	EntityOptions   []commentdto.EntityType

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
		StatusOptions:  commentservice.ReviewStatuses(),
		FilterStatuses: filter.Statuses, FilterEntityTypes: filter.EntityTypes,
		FilterEntityID: filter.EntityID, FilterKeyword: filter.Keyword, HasFilter: hasFilter,
	}
	if h.svc != nil {
		data.EntityOptions = h.svc.EntityTypeLabels()
	}
	if data.SelectedProject == "" {
		data.NoProject = true
		data.Rows = []commentdto.ReviewRow{}
		return data, nil
	}

	res, err := h.svc.AdminList(ctx, filter)
	if err != nil {
		return nil, err
	}
	data.Rows = commentservice.ReviewRows(data.EntityOptions, res.Items)
	data.Pagination = res.Paging()
	return data, nil
}

func (h *Handle) listProjects(ctx context.Context) ([]projectdto.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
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
