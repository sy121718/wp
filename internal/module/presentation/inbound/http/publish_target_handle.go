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

func (h *PublishTargetHandle) Set(c *web.Ctx) (any, error) {
	req, err := binding.JSON[presentationdto.SetPublishTargetReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, serr := h.svc.SetTarget(ctx, req.ProjectID, req.SiteID, req.EntityType, req.EntityID, req.Enabled, req.SEOOverride)
	if serr != nil {
		return nil, facing.WithStatus(serr, http.StatusBadRequest)
	}

	return res, nil
}

func (h *PublishTargetHandle) Replace(c *web.Ctx) (any, error) {
	req, err := binding.JSON[presentationdto.ReplacePublishTargetsReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	disabled, serr := h.svc.ReplaceTargets(ctx, req.ProjectID, req.EntityType, req.EntityID, req.TargetSiteIDs)
	if serr != nil {
		return nil, facing.WithStatus(serr, http.StatusBadRequest)
	}

	return presentationdto.ReplacePublishTargetsResp{
		TargetSiteIDs:   req.TargetSiteIDs,
		DisabledSiteIDs: disabled,
	}, nil
}

func (h *PublishTargetHandle) ListByEntity(c *web.Ctx) (any, error) {
	req, err := binding.Query[presentationdto.ListPublishTargetsReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	rows, serr := h.svc.ListByEntity(ctx, req.ProjectID, req.EntityType, req.EntityID)
	if serr != nil {
		return nil, facing.WithStatus(serr, http.StatusBadRequest)
	}

	return rows, nil
}
