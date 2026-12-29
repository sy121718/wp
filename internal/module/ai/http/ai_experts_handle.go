package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *aiWorkbenchHandle) Experts(c *web.Ctx) (any, error) {
	req, err := binding.Query[aidto.ManagerScope](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ExpertManager(c.Context(), userID(c), *req)
}

func (h *aiWorkbenchHandle) SaveExpert(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.ExpertWriteReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.SaveExpert(c.Context(), userID(c), *req)
}

func (h *aiWorkbenchHandle) ChangeExpert(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.ExpertActionReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ChangeExpert(c.Context(), userID(c), *req)
}

func (h *aiWorkbenchHandle) PreviewExpert(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.ExpertImportReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewExpert(c.Context(), userID(c), *req)
}

func (h *aiWorkbenchHandle) MatchRole(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.WorkbenchStreamReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.MatchRole(c.Context(), userID(c), req)
}
