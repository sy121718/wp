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
	pageview "go_wp/pkg/view"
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

func failBuild(c *web.Ctx, err error) {
	if status, ok := facing.StatusOf(err); ok {
		pageview.FailStatus(c, status, "build", err)
		return
	}
	switch err.Error() {
	case buildenums.ErrJobNotFound:
		pageview.FailStatus(c, http.StatusNotFound, "build", err)
	case buildenums.ErrJobPending:
		pageview.FailStatus(c, http.StatusConflict, "build", err)
	case buildenums.ErrInvalidParam, buildenums.ErrInvalidSource, buildenums.ErrInvalidMenuKind:
		pageview.FailStatus(c, http.StatusBadRequest, "build", err)
	default:
		logger.Scene("build").Error(err, "build 接口内部错误")
		pageview.FailStatus(c, http.StatusInternalServerError, "build", facing.New(response.InternalKey))
	}
}

func (h *Handle) Queue(c *web.Ctx) {
	req, err := binding.ParseQuery[builddto.StatsReq](c)
	if err != nil {
		pageview.FailParam(c, "build")
		return
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok {
		pageview.FailStatus(c, http.StatusBadRequest, "build", buildenums.Err(buildenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.Stats(c.Request().Context(), projectID)
	if err != nil {
		failBuild(c, err)
		return
	}
	response.SuccessWithMessage(c, buildenums.MsgQueueFound, res)
}

func (h *Handle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[builddto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "build")
		return
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok {
		pageview.FailStatus(c, http.StatusBadRequest, "build", buildenums.Err(buildenums.ErrInvalidParam))
		return
	}
	req.ProjectID = projectID
	list, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		failBuild(c, err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) Retry(c *web.Ctx) {
	req, err := binding.ParseJSON[builddto.RetryReq](c)
	if err != nil {
		pageview.FailParam(c, "build")
		return
	}
	projectID, ok := requireProjectUUID(req.ProjectID)
	if !ok || strings.TrimSpace(req.ID) == "" {
		pageview.FailStatus(c, http.StatusBadRequest, "build", buildenums.Err(buildenums.ErrInvalidParam))
		return
	}

	if err := h.svc.Retry(c.Request().Context(), projectID, req.ID); err != nil {
		failBuild(c, err)
		return
	}
	response.SuccessWithMessage(c, buildenums.MsgJobRetried, nil)
}
