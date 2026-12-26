package orderhttp

import (
	orderdto "go_wp/internal/module/order/dto"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type discountOpenAPIHandle struct{ svc *orderservice.Service }

func (h *discountOpenAPIHandle) ListDiscountRules(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.DiscountListQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListDiscountRules(c.Request().Context(), q.ProjectID)
}

func (h *discountOpenAPIHandle) DiscountDraft(c *web.Ctx) (any, error) {
	q, err := binding.JSON[orderdto.DiscountDraftReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.DiscountDraft(c.Request().Context(), q, mw.IsDryRun(c))
}

func (h *discountOpenAPIHandle) RenameDiscountDraft(c *web.Ctx) (any, error) {
	q, err := binding.JSON[orderdto.DiscountRenameReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.RenameDiscountDraft(c.Request().Context(), q, mw.IsDryRun(c))
}
