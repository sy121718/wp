package orderhttp

import (
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// DiscountRulesPage 渲染折扣规则列表页。
func (h *Handle) DiscountRulesPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.DiscountPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	return h.svc.BuildDiscountRulesPage(ctx, projects, q)
}

// DiscountRuleDrawer 渲染新建/编辑折扣规则抽屉片段。
func (h *Handle) DiscountRuleDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.DiscountDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.BuildDiscountRuleDrawer(c.Context(), q.Project, q.ID)
}

// DiscountRuleSave 保存一条折扣规则（新建或更新）。
func (h *Handle) DiscountRuleSave(c *web.Ctx) error {
	form, err := binding.Form[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		return err
	}

	return h.svc.SaveDiscountRuleFromForm(c.Context(), form)
}

// DiscountRuleDelete 删除一条折扣规则。
func (h *Handle) DiscountRuleDelete(c *web.Ctx) error {
	form, err := binding.Form[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		return err
	}

	return h.svc.DeleteDiscountRule(c.Context(), strings.TrimSpace(form.ProjectID), strings.TrimSpace(form.ID))
}
