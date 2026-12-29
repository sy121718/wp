package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *aiWorkbenchHandle) Manager(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.ManagerQuery](c)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.WorkbenchManager(c.Context(), userID(c), q)
	if err != nil {
		return nil, err
	}
	if err := h.tasks.AttachScheduleReports(c.Context(), userID(c), out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *aiWorkbenchHandle) WriteMemory(c *web.Ctx) error {
	req, err := binding.Form[aidto.MemoryWriteReq](c)
	if err != nil {
		return err
	}
	return h.svc.WriteMemory(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) RemoveMemory(c *web.Ctx) error {
	req, err := binding.Form[aidto.ManagerRecord](c)
	if err != nil {
		return err
	}
	return h.svc.RemoveMemory(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) WriteSchedule(c *web.Ctx) error {
	req, err := binding.Form[aidto.ScheduleWriteReq](c)
	if err != nil {
		return err
	}
	return h.svc.WriteSchedule(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) ControlSchedule(c *web.Ctx) error {
	req, err := binding.Form[aidto.ScheduleActionReq](c)
	if err != nil {
		return err
	}
	return h.daily.Control(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) Capabilities(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.CapabilityQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.WorkbenchCapabilities(c.Context(), userID(c), q, h.tools)
}

func (h *aiWorkbenchHandle) SwitchMemory(c *web.Ctx) error {
	req, err := binding.Form[aidto.MemorySwitchReq](c)
	if err != nil {
		return err
	}
	return h.svc.SwitchMemory(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) ToolManager(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.ManagerScope](c)
	if err != nil {
		return nil, err
	}
	return h.tools.ToolManager(c.Context(), userID(c), *q)
}
func (h *aiWorkbenchHandle) ToolSuggestions(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.ManagerScope](c)
	if err != nil {
		return nil, err
	}
	return h.tools.ToolSuggestions(c.Context(), userID(c), *q)
}
func (h *aiWorkbenchHandle) DecideTool(c *web.Ctx) error {
	req, err := binding.Form[aidto.ToolDecisionReq](c)
	if err != nil {
		return err
	}
	return h.tools.DecideTool(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) ReviewTool(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.ReviewToolReq](c)
	if err != nil {
		return nil, err
	}
	return h.tools.ReviewTool(c.Context(), userID(c), req)
}

func (h *aiWorkbenchHandle) Operations(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.ManagerScope](c)
	if err != nil {
		return nil, err
	}
	return h.tools.Operations(c.Context(), userID(c), q, false)
}
func (h *aiWorkbenchHandle) OperationCount(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.ManagerScope](c)
	if err != nil {
		return nil, err
	}
	return h.tools.Operations(c.Context(), userID(c), q, true)
}
func (h *aiWorkbenchHandle) WriteOperation(c *web.Ctx) error {
	req, err := binding.Form[aidto.OperationWriteReq](c)
	if err != nil {
		return err
	}
	return h.tools.WriteOperation(c.Context(), userID(c), req)
}
