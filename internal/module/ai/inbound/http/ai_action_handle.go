package aihttp

import (
	"go_wp/internal/middleware/builtin"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/web"
)

type aiActionHandle struct {
	pending *aiservice.PendingActionService
}

func (h *aiActionHandle) ConfirmAction(c *web.Ctx) (any, error) {
	return h.pending.Confirm(c.Context(), int64(builtin.CurrentUserID(c)), c.Param("actionId"))
}

func (h *aiActionHandle) CancelAction(c *web.Ctx) (any, error) {
	return h.pending.Cancel(c.Context(), int64(builtin.CurrentUserID(c)), c.Param("actionId"))
}
