package loyaltyhttp

import (
	"go_wp/internal/middleware/builtin"
	loyaltydto "go_wp/internal/module/loyalty/dto"
	loyaltyenums "go_wp/internal/module/loyalty/enums"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

type Handle struct{ svc *loyaltyservice.Service }

func NewHandle(svc *loyaltyservice.Service) *Handle { return &Handle{svc: svc} }
func (h *Handle) Workspace(c *web.Ctx) (any, error) {
	req, err := binding.Query[loyaltydto.ScopeReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Workspace(c.Context(), req, 0, true)
}
func (h *Handle) Save(c *web.Ctx) error {
	req, err := binding.Form[loyaltydto.PolicyReq](c)
	if err != nil {
		return err
	}
	return h.svc.SavePolicy(c.Context(), req)
}
func (h *Handle) Card(c *web.Ctx) (any, error) {
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return nil, loyaltyenums.Err(loyaltyenums.Invalid)
	}
	return h.svc.Workspace(c.Context(), &loyaltydto.ScopeReq{ProjectID: project, SiteID: site}, actor.VisitorID(c.Context()), false)
}
func (h *Handle) Redeem(c *web.Ctx) error {
	req, err := binding.Form[loyaltydto.RedeemReq](c)
	if err != nil {
		return err
	}
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return loyaltyenums.Err(loyaltyenums.Invalid)
	}
	return h.svc.Redeem(c.Context(), project, site, actor.VisitorID(c.Context()), req)
}
