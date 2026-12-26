package purchasehttp

import (
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type purchaseOpenAPIHandle struct{ svc *purchaseservice.Service }

func (h *purchaseOpenAPIHandle) SourceCatalog(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseCatalogQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.SourceCatalog(c.Request().Context(), q)
}

func (h *purchaseOpenAPIHandle) OrderCatalog(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseCatalogQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.OrderCatalog(c.Request().Context(), q)
}

func (h *purchaseOpenAPIHandle) PurchaseDraft(c *web.Ctx) (any, error) {
	q, err := binding.JSON[purchasedto.PurchaseDraftReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.PurchaseDraft(c.Request().Context(), q, mw.IsDryRun(c))
}

func (h *purchaseOpenAPIHandle) RevisePurchaseDraft(c *web.Ctx) (any, error) {
	q, err := binding.JSON[purchasedto.PurchaseRemarkReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.RevisePurchaseDraft(c.Request().Context(), q, mw.IsDryRun(c))
}
