package buildhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	buildcontract "go_wp/internal/module/build/contract"
	builddto "go_wp/internal/module/build/dto"
	buildenums "go_wp/internal/module/build/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

type Handle struct {
	svc buildcontract.BuildService
}

func NewHandle(svc buildcontract.BuildService) *Handle { return &Handle{svc: svc} }

func (h *Handle) Queue(c *gin.Context) {
	req, err := binding.ParseQuery[builddto.StatsReq](c)
	if err != nil {
		pageview.FailParam(c, "build")
		return
	}
	res, err := h.svc.Stats(c.Request.Context(), strings.TrimSpace(req.ProjectID))
	if err != nil {
		pageview.FailStatus(c, 500, "build", err)
		return
	}
	response.SuccessWithMessage(c, buildenums.MsgQueueFound, res)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[builddto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "build")
		return
	}
	list, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, 500, "build", err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) Retry(c *gin.Context) {
	req, err := binding.ParseJSON[builddto.RetryReq](c)
	if err != nil {
		pageview.FailParam(c, "build")
		return
	}
	if strings.TrimSpace(req.ID) == "" {
		pageview.FailMessage(c, "build", buildenums.ErrInvalidParam, "")
		return
	}

	if err := h.svc.Retry(c.Request.Context(), strings.TrimSpace(req.ProjectID), req.ID); err != nil {
		if err.Error() == buildenums.ErrJobNotFound || err.Error() == buildenums.ErrInvalidParam {
			pageview.FailStatus(c, http.StatusBadRequest, "build", err)
			return
		}
		pageview.FailStatus(c, 500, "build", err)
		return
	}
	response.SuccessWithMessage(c, buildenums.MsgJobRetried, nil)
}
