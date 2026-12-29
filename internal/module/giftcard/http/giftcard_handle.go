package giftcardhttp

import (
	"go_wp/internal/middleware/builtin"
	giftcarddto "go_wp/internal/module/giftcard/dto"
	giftcardenums "go_wp/internal/module/giftcard/enums"
	giftcardservice "go_wp/internal/module/giftcard/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

type Handle struct{ svc *giftcardservice.Service }

func (h *Handle) Admin(c *web.Ctx) (any, error) {
	q, err := binding.Query[giftcarddto.Query](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Admin(c.Context(), q)
}
func (h *Handle) Issue(c *web.Ctx) error {
	q, err := binding.Form[giftcarddto.IssueReq](c)
	if err != nil {
		return err
	}
	return h.svc.Issue(c.Context(), q, builtin.CurrentUserID(c))
}
func (h *Handle) Change(c *web.Ctx) error {
	q, err := binding.Form[giftcarddto.ChangeReq](c)
	if err != nil {
		return err
	}
	return h.svc.Change(c.Context(), q, builtin.CurrentUserID(c))
}
func (h *Handle) Card(c *web.Ctx) (any, error) {
	p, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return nil, giftcardenums.Err(giftcardenums.Invalid)
	}
	return h.svc.Account(c.Context(), p, site, actor.VisitorID(c.Context()))
}
