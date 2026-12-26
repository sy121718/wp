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

func (h *Handle) Queue(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[builddto.StatsReq](c)
	if err != nil {
		return nil, err
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok {
		return nil, buildenums.Err(buildenums.ErrInvalidParam)
	}
	res, err := h.svc.Stats(c.Request().Context(), projectID)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(buildenums.MsgQueueFound, res), nil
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
	ctx := c.Request().Context()

	return h.svc.List(ctx, req)
}

func (h *Handle) Retry(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[builddto.RetryReq](c)
	if err != nil {
		return nil, err
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok || strings.TrimSpace(req.ID) == "" {
		return nil, buildenums.Err(buildenums.ErrInvalidParam)
	}

	if err := h.svc.Retry(c.Request().Context(), projectID, req.ID); err != nil {
		return nil, err
	}
	return web.OKMsg(buildenums.MsgJobRetried, nil), nil
}
