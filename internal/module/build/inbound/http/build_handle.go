package buildhttp

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	buildcontract "go_wp/internal/module/build/contract"
	builddto "go_wp/internal/module/build/dto"
	buildenums "go_wp/internal/module/build/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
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

func buildErr(err error) error {
	if _, ok := facing.StatusOf(err); ok {
		return err
	}
	switch err.Error() {
	case buildenums.ErrJobNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case buildenums.ErrJobPending:
		return facing.WithStatus(err, http.StatusConflict)
	case buildenums.ErrInvalidParam, buildenums.ErrInvalidSource, buildenums.ErrInvalidMenuKind:
		return facing.WithStatus(err, http.StatusBadRequest)
	default:
		logger.Scene("build").Error(err, "build 接口内部错误")
		return facing.WithStatus(facing.New(response.InternalKey), http.StatusInternalServerError)
	}
}

func (h *Handle) Queue(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[builddto.StatsReq](c)
	if err != nil {
		return nil, err
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok {
		return nil, facing.WithStatus(buildenums.Err(buildenums.ErrInvalidParam), http.StatusBadRequest)
	}
	res, err := h.svc.Stats(c.Request().Context(), projectID)
	if err != nil {
		return nil, buildErr(err)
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
		return nil, facing.WithStatus(buildenums.Err(buildenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req.ProjectID = projectID
	ctx := c.Request().Context()

	list, err := h.svc.List(ctx, req)
	if err != nil {
		return nil, buildErr(err)
	}

	return list, nil
}

func (h *Handle) Retry(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[builddto.RetryReq](c)
	if err != nil {
		return nil, err
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok || strings.TrimSpace(req.ID) == "" {
		return nil, facing.WithStatus(buildenums.Err(buildenums.ErrInvalidParam), http.StatusBadRequest)
	}

	if err := h.svc.Retry(c.Request().Context(), projectID, req.ID); err != nil {
		return nil, buildErr(err)
	}
	return web.OKMsg(buildenums.MsgJobRetried, nil), nil
}
