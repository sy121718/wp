package orderhttp

import (
	"net/http"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// DiscountRulesPage 渲染折扣规则列表页。
func (h *Handle) DiscountRulesPage(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.DiscountPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	view, err := h.svc.BuildDiscountRulesPage(c.Request().Context(), projects, q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderPage(c, "admin/order/discounts.html", view)
}

// DiscountRuleDrawer 渲染新建/编辑折扣规则抽屉片段。
func (h *Handle) DiscountRuleDrawer(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.DiscountDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	view, err := h.svc.BuildDiscountRuleDrawer(c.Request().Context(), q.Project, q.ID)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderFragment(c, "admin/order/drawers/discount_rule_form.html", view)
}

// DiscountRuleSave 保存一条折扣规则（新建或更新）。
func (h *Handle) DiscountRuleSave(c *web.Ctx) {
	form, err := binding.ParseForm[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, err)
		return
	}
	err = h.svc.SaveDiscountRuleFromForm(c.Request().Context(), form)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.Success(c)
}

// DiscountRuleDelete 删除一条折扣规则。
func (h *Handle) DiscountRuleDelete(c *web.Ctx) {
	form, err := binding.ParseForm[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, err)
		return
	}
	err = h.svc.DeleteDiscountRule(c.Request().Context(), strings.TrimSpace(form.ProjectID), strings.TrimSpace(form.ID))
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.Success(c)
}
