package presentationhttp

import (
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type PublishTargetHandle struct {
	svc *presentationservice.PublishTargetService
}

func NewPublishTargetHandle(svc *presentationservice.PublishTargetService) *PublishTargetHandle {
	return &PublishTargetHandle{svc: svc}
}

func (h *PublishTargetHandle) Set(c *web.Ctx) {
	req, err := binding.ParseJSON[presentationdto.SetPublishTargetReq](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	res, serr := h.svc.SetTarget(c.Request().Context(), req.ProjectID, req.SiteID, req.EntityType, req.EntityID, req.Enabled, req.SEOOverride)
	if serr != nil {
		pageview.FailStatus(c, 400, "presentation", serr)
		return
	}
	response.Success(c, res)
}

func (h *PublishTargetHandle) Replace(c *web.Ctx) {
	req, err := binding.ParseJSON[presentationdto.ReplacePublishTargetsReq](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	disabled, serr := h.svc.ReplaceTargets(c.Request().Context(), req.ProjectID, req.EntityType, req.EntityID, req.TargetSiteIDs)
	if serr != nil {
		pageview.FailStatus(c, 400, "presentation", serr)
		return
	}
	response.Success(c, presentationdto.ReplacePublishTargetsResp{
		TargetSiteIDs:   req.TargetSiteIDs,
		DisabledSiteIDs: disabled,
	})
}

func (h *PublishTargetHandle) ListByEntity(c *web.Ctx) {
	req, err := binding.ParseQuery[presentationdto.ListPublishTargetsReq](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	rows, serr := h.svc.ListByEntity(c.Request().Context(), req.ProjectID, req.EntityType, req.EntityID)
	if serr != nil {
		pageview.FailStatus(c, 400, "presentation", serr)
		return
	}
	response.Success(c, rows)
}
