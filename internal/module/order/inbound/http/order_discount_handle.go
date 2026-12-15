package orderhttp

import (
	"net/http"
	"strconv"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type discountPageQuery struct {
	Project string `form:"project"`
	Edit    string `form:"edit"`
}

type discountCondRow struct {
	Kind   string
	Values string
}

type discountActRow struct {
	Kind    string
	Value   string
	BuyQty  string
	GetQty  string
	GetPct  string
}

type discountPageView struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Rules           []*orderdto.DiscountRuleResp
	Editing         *orderdto.DiscountRuleResp
	CondRows        []discountCondRow
	ActRows         []discountActRow
	CondKinds       []string
	ActKinds        []string
}

// DiscountRulesPage 渲染折扣规则列表与编辑表单。
func (h *Handle) DiscountRulesPage(c *web.Ctx) {
	q, err := binding.ParseQuery[discountPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	ctx := c.Request().Context()
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		pageview.FailScene(c, orderErrScene, lerr)
		return
	}
	selected := projectcontract.PickSelected(q.Project, list)
	view := &discountPageView{Projects: list, SelectedProject: selected, CondKinds: discountCondKindList(), ActKinds: discountActKindList()}
	if selected != "" {
		rules, rerr := h.svc.ListDiscountRules(ctx, selected)
		if rerr != nil {
			pageview.FailScene(c, orderErrScene, rerr)
			return
		}
		view.Rules = rules
		for _, r := range rules {
			if r.ID == strings.TrimSpace(q.Edit) {
				view.Editing = r
				break
			}
		}
		if view.Editing != nil {
			for _, cn := range view.Editing.Conditions {
				view.CondRows = append(view.CondRows, discountCondRow{Kind: cn.Kind, Values: strings.Join(cn.Values, ",")})
			}
			for _, a := range view.Editing.Actions {
				row := discountActRow{Kind: a.Kind, Value: strconv.FormatInt(a.Value, 10)}
				if a.Kind == "bogo" {
					row.BuyQty = strconv.FormatInt(a.BuyQty, 10)
					row.GetQty = strconv.FormatInt(a.GetQty, 10)
					row.GetPct = strconv.FormatInt(a.GetPct, 10)
				}
				view.ActRows = append(view.ActRows, row)
			}
		}
		// 空行：方便直接新增条件 / 动作。
		for i := 0; i < 3; i++ {
			view.CondRows = append(view.CondRows, discountCondRow{})
		}
		for i := 0; i < 2; i++ {
			view.ActRows = append(view.ActRows, discountActRow{})
		}
	}
	pageview.RenderPage(c, "admin/order/discounts.html", view)
}

// DiscountRuleSave 保存一条折扣规则（新建或更新）。
func (h *Handle) DiscountRuleSave(c *web.Ctx) {
	form, err := binding.ParseForm[orderdto.DiscountRuleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, err)
		return
	}
	conds := make([]orderdto.DiscountRuleConditionReq, 0, len(form.CondKind))
	for i, kind := range form.CondKind {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		var vals []string
		if i < len(form.CondValues) {
			for _, v := range strings.Split(form.CondValues[i], ",") {
				if t := strings.TrimSpace(v); t != "" {
					vals = append(vals, t)
				}
			}
		}
		conds = append(conds, orderdto.DiscountRuleConditionReq{Kind: kind, Values: vals})
	}
	acts := make([]orderdto.DiscountRuleActionReq, 0, len(form.ActKind))
	for i, kind := range form.ActKind {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		act := orderdto.DiscountRuleActionReq{Kind: kind}
		if i < len(form.ActValue) {
			act.Value, _ = strconv.ParseInt(strings.TrimSpace(form.ActValue[i]), 10, 64)
		}
		if i < len(form.ActBuy) {
			act.BuyQty, _ = strconv.ParseInt(strings.TrimSpace(form.ActBuy[i]), 10, 64)
		}
		if i < len(form.ActGet) {
			act.GetQty, _ = strconv.ParseInt(strings.TrimSpace(form.ActGet[i]), 10, 64)
		}
		if i < len(form.ActGetPct) {
			act.GetPct, _ = strconv.ParseInt(strings.TrimSpace(form.ActGetPct[i]), 10, 64)
		}
		acts = append(acts, act)
	}
	status := 0
	if strings.TrimSpace(form.Status) == "1" {
		status = 1
	}
	priority, perr := strconv.Atoi(strings.TrimSpace(form.Priority))
	if perr != nil || priority <= 0 {
		priority = 100
	}
	in := &orderdto.DiscountRuleResp{
		ID: strings.TrimSpace(form.ID), ProjectID: strings.TrimSpace(form.ProjectID),
		Name: strings.TrimSpace(form.Name), Status: status, Priority: priority,
		Stackable: form.Stackable == "1", StopFurther: form.StopFurther == "1",
		StartsAt: strings.TrimSpace(form.StartsAt), EndsAt: strings.TrimSpace(form.EndsAt),
		Conditions: conds, Actions: acts,
	}
	if serr := h.svc.SaveDiscountRule(c.Request().Context(), in); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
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
	if serr := h.svc.DeleteDiscountRule(c.Request().Context(), strings.TrimSpace(form.ProjectID), strings.TrimSpace(form.ID)); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}

func discountCondKindList() []string {
	return []string{"products", "categories", "skus", "user_roles", "logged_in", "first_order",
		"min_orders", "min_spent", "min_subtotal", "min_items", "payment_method",
		"shipping_country", "shipping_province", "weekday", "date_range", "time_range"}
}

func discountActKindList() []string {
	return []string{"percent", "fixed", "free_shipping", "bogo", "cheapest", "set_price"}
}
