package buildhttp

import (
	"strings"

	"github.com/google/uuid"

	buildcontract "go_wp/internal/module/build/contract"
	builddto "go_wp/internal/module/build/dto"
	buildenums "go_wp/internal/module/build/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	svc buildcontract.BuildService
}

func NewHandle(svc buildcontract.BuildService) *Handle { return &Handle{svc: svc} }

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
	return h.svc.Stats(c.Context(), projectID)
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
	return h.svc.List(c.Context(), req)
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

	return nil, h.svc.Retry(c.Context(), projectID, req.ID)
}
