package affiliatehttp

import (
	"go_wp/internal/middleware/builtin"
	affiliatedto "go_wp/internal/module/affiliate/dto"
	affiliateenums "go_wp/internal/module/affiliate/enums"
	affiliateservice "go_wp/internal/module/affiliate/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/pkg/web/sitehttps"
	"net/http"
)

type Handle struct{ svc *affiliateservice.Service }

func NewHandle(svc *affiliateservice.Service) *Handle { return &Handle{svc: svc} }
func (h *Handle) Workspace(c *web.Ctx) (any, error) {
	req, err := binding.Query[affiliatedto.ScopeReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Workspace(c.Context(), req, 0, true)
}
func (h *Handle) Save(c *web.Ctx) error {
	req, err := binding.Form[affiliatedto.ProgramReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveProgram(c.Context(), req)
}
func (h *Handle) Card(c *web.Ctx) (any, error) {
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return nil, affiliateenums.Err(affiliateenums.Invalid)
	}
	return h.svc.Workspace(c.Context(), &affiliatedto.ScopeReq{ProjectID: project, SiteID: site}, actor.VisitorID(c.Context()), false)
}
func (h *Handle) Member(c *web.Ctx) error {
	req, err := binding.Form[affiliatedto.MemberReq](c)
	if err != nil {
		return err
	}
	return h.svc.SetMember(c.Context(), req)
}
func (h *Handle) Settle(c *web.Ctx) error {
	req, err := binding.Form[affiliatedto.SettlementReq](c)
	if err != nil {
		return err
	}
	return h.svc.Settle(c.Context(), req)
}
func (h *Handle) Join(c *web.Ctx) error {
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return affiliateenums.Err(affiliateenums.Invalid)
	}
	return h.svc.Join(c.Context(), project, site, actor.VisitorID(c.Context()))
}
func (h *Handle) Invite(c *web.Ctx) (any, error) {
	req, err := binding.Query[affiliatedto.InviteReq](c)
	if err != nil {
		return nil, err
	}
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return nil, affiliateenums.Err(affiliateenums.Invalid)
	}
	result, err := h.svc.Track(c.Context(), project, site, c.GetString(usercontract.VisitorAcquisitionContextKey), req.Code, actor.VisitorID(c.Context()))
	if err != nil {
		return nil, err
	}
	c.WriteCookie(&http.Cookie{Name: "gw_aff", Value: result.ID, Path: "/", Expires: result.ExpiresAt, HttpOnly: true, Secure: sitehttps.Enabled(), SameSite: http.SameSiteLaxMode})
	return result, nil
}
