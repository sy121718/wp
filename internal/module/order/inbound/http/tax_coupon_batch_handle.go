package orderhttp

import (
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) TaxRulesPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.TaxScopeReq](c)
	if err != nil {
		return nil, err
	}
	rules, err := h.svc.TaxRules(c.Context(), req)
	if err != nil {
		return nil, err
	}
	projects, err := h.projects.List(c.Context())
	if err != nil {
		return nil, err
	}
	return &orderdto.TaxAdminResp{Taxes: rules, Projects: projects}, nil
}
func (h *Handle) TaxRuleForm(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.TaxRuleQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.TaxRule(c.Context(), req)
}
func (h *Handle) SaveTaxRule(c *web.Ctx) error {
	req, err := binding.Form[orderdto.TaxRuleSaveReq](c)
	if err != nil {
		return err
	}
	req.OperatorID, _ = operatorFromContext(c)
	return h.svc.SaveTaxRule(c.Context(), req)
}
func (h *Handle) DeleteTaxRule(c *web.Ctx) error {
	req, err := binding.Form[orderdto.TaxRuleDeleteReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteTaxRule(c.Context(), req)
}
func (h *Handle) CouponBatchesPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.CouponBatchQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListCouponBatches(c.Context(), req)
}
func (h *Handle) CreateCouponBatch(c *web.Ctx) (any, error) {
	req, err := binding.Form[orderdto.CouponBatchCreateReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, _ = operatorFromContext(c)
	return h.svc.CreateCouponBatch(c.Context(), req)
}
func (h *Handle) CouponBatchDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.CouponBatchQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetCouponBatch(c.Context(), req)
}
func (h *Handle) ExportCouponBatch(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.CouponBatchQueryReq](c)
	if err != nil {
		return nil, err
	}
	body, err := h.svc.ExportCouponBatch(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return web.Attachment("coupons.csv", "text/csv; charset=utf-8", body), nil
}
