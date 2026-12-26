package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *aiWorkbenchHandle) Manager(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "private, no-store")
	q, err := binding.Query[aidto.ManagerQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.WorkbenchManager(c.Context(), userID(c), q)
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
	c.SetHeader("Cache-Control", "private, no-store")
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
