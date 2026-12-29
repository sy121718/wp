package mediahttp

import (
	"go_wp/internal/middleware/builtin"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) OptimizationBoard(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.OptimizationQuery](c)
	if err != nil {
		return nil, err
	}
	return h.service.OptimizationBoard(c.Context(), req)
}
func (h *Handle) OptimizationStatus(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.OptimizationQuery](c)
	if err != nil {
		return nil, err
	}
	return h.service.OptimizationStatus(c.Context(), req)
}
func (h *Handle) OptimizationStart(c *web.Ctx) error {
	req, err := binding.Form[mediadto.OptimizationStartReq](c)
	if err != nil {
		return err
	}
	req.OperatorID = uint64(builtin.CurrentUserID(c))
	return h.service.StartOptimization(c.Context(), req)
}
func (h *Handle) OptimizationPause(c *web.Ctx) error {
	req, err := binding.Form[mediadto.OptimizationControlReq](c)
	if err != nil {
		return err
	}
	return h.service.ControlOptimization(c.Context(), req, "pause")
}
func (h *Handle) OptimizationResume(c *web.Ctx) error {
	req, err := binding.Form[mediadto.OptimizationControlReq](c)
	if err != nil {
		return err
	}
	return h.service.ControlOptimization(c.Context(), req, "resume")
}
func (h *Handle) OptimizationCancel(c *web.Ctx) error {
	req, err := binding.Form[mediadto.OptimizationControlReq](c)
	if err != nil {
		return err
	}
	return h.service.ControlOptimization(c.Context(), req, "cancel")
}
