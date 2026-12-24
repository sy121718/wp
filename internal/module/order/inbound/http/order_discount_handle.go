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
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.BuildDiscountRulesPage(ctx, projects, q)
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DiscountRuleDrawer 渲染新建/编辑折扣规则抽屉片段。
func (h *Handle) DiscountRuleDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.DiscountDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	view, err := h.svc.BuildDiscountRuleDrawer(ctx, q.Project, q.ID)
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DiscountRuleSave 保存一条折扣规则（新建或更新）。
func (h *Handle) DiscountRuleSave(c *web.Ctx) error {
	form, err := binding.Form[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.SaveDiscountRuleFromForm(ctx, form)
	if err != nil {
		return err
	}

	return nil
}

// DiscountRuleDelete 删除一条折扣规则。
func (h *Handle) DiscountRuleDelete(c *web.Ctx) error {
	form, err := binding.Form[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.DeleteDiscountRule(ctx, strings.TrimSpace(form.ProjectID), strings.TrimSpace(form.ID))
	if err != nil {
		return err
	}

	return nil
}
