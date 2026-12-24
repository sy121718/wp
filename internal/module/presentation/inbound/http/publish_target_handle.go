package presentationhttp

import (
	"net/http"

	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

type PublishTargetHandle struct {
	svc *presentationservice.PublishTargetService
}

func NewPublishTargetHandle(svc *presentationservice.PublishTargetService) *PublishTargetHandle {
	return &PublishTargetHandle{svc: svc}
}

func (h *PublishTargetHandle) Set(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[presentationdto.SetPublishTargetReq](c)
	if err != nil {
		return nil, err
	}
	res, serr := h.svc.SetTarget(c.Request().Context(), req.ProjectID, req.SiteID, req.EntityType, req.EntityID, req.Enabled, req.SEOOverride)
	if serr != nil {
		return nil, facing.WithStatus(serr, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

func (h *PublishTargetHandle) Replace(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[presentationdto.ReplacePublishTargetsReq](c)
	if err != nil {
		return nil, err
	}
	disabled, serr := h.svc.ReplaceTargets(c.Request().Context(), req.ProjectID, req.EntityType, req.EntityID, req.TargetSiteIDs)
	if serr != nil {
		return nil, facing.WithStatus(serr, http.StatusBadRequest)
	}
	return web.OK(presentationdto.ReplacePublishTargetsResp{
		TargetSiteIDs:   req.TargetSiteIDs,
		DisabledSiteIDs: disabled,
	}), nil
}

func (h *PublishTargetHandle) ListByEntity(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[presentationdto.ListPublishTargetsReq](c)
	if err != nil {
		return nil, err
	}
	rows, serr := h.svc.ListByEntity(c.Request().Context(), req.ProjectID, req.EntityType, req.EntityID)
	if serr != nil {
		return nil, facing.WithStatus(serr, http.StatusBadRequest)
	}
	return web.OK(rows), nil
}
