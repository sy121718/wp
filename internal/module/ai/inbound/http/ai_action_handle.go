package aihttp

import (
	"go_wp/internal/middleware/builtin"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type aiActionHandle struct {
	pending *aiservice.PendingActionService
}

func (h *aiActionHandle) ConfirmAction(c *web.Ctx) {
	res, err := h.pending.Confirm(c.Request().Context(), int64(builtin.CurrentUserID(c)), c.Param("actionId"))
	if err != nil {
		response.OpenAPIErrorAuto(c, "ai", err)
		return
	}
	response.Success(c, res)
}

func (h *aiActionHandle) CancelAction(c *web.Ctx) {
	res, err := h.pending.Cancel(c.Request().Context(), int64(builtin.CurrentUserID(c)), c.Param("actionId"))
	if err != nil {
		response.OpenAPIErrorAuto(c, "ai", err)
		return
	}
	response.Success(c, res)
}
