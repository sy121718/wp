package orderhttp

import (
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// DiscountRulesPage 渲染折扣规则列表页。
func (h *Handle) DiscountRulesPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[orderdto.DiscountPageQuery](c)
	if err != nil {
		return nil, err
	}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		return nil, err
	}
	view, err := h.svc.BuildDiscountRulesPage(c.Request().Context(), projects, q)
	if err != nil {
		return nil, err
	}
	return c.View("admin/order/discounts.html", view), nil
}

// DiscountRuleDrawer 渲染新建/编辑折扣规则抽屉片段。
func (h *Handle) DiscountRuleDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[orderdto.DiscountDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.BuildDiscountRuleDrawer(c.Request().Context(), q.Project, q.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/order/drawers/discount_rule_form.html", view), nil
}

// DiscountRuleSave 保存一条折扣规则（新建或更新）。
func (h *Handle) DiscountRuleSave(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveDiscountRuleFromForm(c.Request().Context(), form); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// DiscountRuleDelete 删除一条折扣规则。
func (h *Handle) DiscountRuleDelete(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteDiscountRule(c.Request().Context(), strings.TrimSpace(form.ProjectID), strings.TrimSpace(form.ID)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
