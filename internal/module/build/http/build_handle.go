package buildhttp

import (
	"context"
	buildservice "go_wp/internal/module/build/service"
	"strings"

	"github.com/google/uuid"

	builddto "go_wp/internal/module/build/dto"
	buildenums "go_wp/internal/module/build/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	stats func(ctx context.Context, projectID string) (res *builddto.QueueStatsResp, err error)
	list  func(ctx context.Context, req *builddto.ListReq) (list []*builddto.Job, err error)
	retry func(ctx context.Context, projectID, id string) error
}

func NewHandle(svc *buildservice.Service) *Handle {
	return &Handle{stats: svc.Stats, list: svc.List, retry: svc.Retry}
}

func requireProjectUUID(raw string) (string, bool) {
	pid := strings.TrimSpace(raw)
	if pid == "" {
		return "", false
	}
	if _, err := uuid.Parse(pid); err != nil {
		return "", false
	}
	return pid, true
}

func (h *Handle) Queue(c *web.Ctx) (any, error) {
	req, err := binding.Query[builddto.StatsReq](c)
	if err != nil {
		return nil, err
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok {
		return nil, buildenums.Err(buildenums.ErrInvalidParam)
	}
	return h.stats(c.Context(), projectID)
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[builddto.ListReq](c)
	if err != nil {
		return nil, err
	}

	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok {
		return nil, buildenums.Err(buildenums.ErrInvalidParam)
	}
	req.ProjectID = projectID
	return h.list(c.Context(), req)
}

func (h *Handle) Retry(c *web.Ctx) (any, error) {
	req, err := binding.JSON[builddto.RetryReq](c)
	if err != nil {
		return nil, err
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok || strings.TrimSpace(req.ID) == "" {
		return nil, buildenums.Err(buildenums.ErrInvalidParam)
	}

	return nil, h.retry(c.Context(), projectID, req.ID)
}
