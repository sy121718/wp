package producthttp

import (
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *ProductHandle) PurchaseRules(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PurchaseRuleQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PurchaseRuleEditor(c.Context(), &productdto.PurchaseOptionsReq{ProjectID: req.ProjectID, ProductID: req.ProductID})
}
func (h *ProductHandle) SavePurchaseRule(c *web.Ctx) error {
	req, err := binding.Form[productdto.PurchaseRuleSaveReq](c)
	if err != nil {
		return err
	}
	return h.svc.SavePurchaseRule(c.Context(), req)
}
func (h *ProductHandle) SaveBundleItemRule(c *web.Ctx) error {
	req, err := binding.Form[productdto.BundleItemRuleReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveBundleItemRule(c.Context(), req)
}
func (h *ProductPublicHandle) PurchaseOptions(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PurchaseOptionsReq](c)
	if err != nil {
		return nil, err
	}
	req.ProjectID, req.SiteID, err = publicProductScope(c)
	if err != nil {
		return nil, err
	}
	return h.options.PurchaseOptions(c.Context(), req)
}

func (h *ProductHandle) PurchaseOptions(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PurchaseAdminOptionsReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.AdminPurchaseOptions(c.Context(), &productdto.PurchaseOptionsReq{ProjectID: req.ProjectID, ProductID: req.ProductID, VariantID: req.VariantID})
}
