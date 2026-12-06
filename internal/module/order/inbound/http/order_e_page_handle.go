package orderhttp

import (
	"context"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// 阶段 E：订单设置页、订单概览页、商品概览页（只读报表 + 设置表单）。

const (
	orderSettingsPageTemplate = "admin/order/order_settings.html"
	orderOverviewPageTemplate = "admin/order/order_overview.html"
	productOverviewTemplate   = "admin/product/product_overview.html"
)

// orderEPageService 是本 handle 需要的报表 / 设置页读口与设置写口（依赖在构造时一次给齐）。
type orderEPageService interface {
	OrderSettingsPageData(ctx context.Context, projectID string) (*orderdto.OrderSettingsPageResp, error)
	SaveOrderSettingsPage(ctx context.Context, form *orderdto.OrderSettingsFormReq, operatorID, operatorName string) error
	OrderOverview(ctx context.Context, projectID, from, to, grain string) (*orderdto.OrderOverviewPageResp, error)
	ProductOverview(ctx context.Context, projectID, from, to string) (*orderdto.ProductOverviewPageResp, error)
}

// OrderSettingsPage 渲染订单设置页。
func (h *Handle) OrderSettingsPage(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	view, verr := h.settingsData(c.Request().Context(), q.Project)
	if verr != nil {
		pageview.FailScene(c, orderErrScene, verr)
		return
	}
	pageview.RenderPage(c, orderSettingsPageTemplate, view)
}

// OrderOverviewPage 渲染订单概览页。
func (h *Handle) OrderOverviewPage(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	view, verr := h.overviewData(c.Request().Context(), q)
	if verr != nil {
		pageview.FailScene(c, orderErrScene, verr)
		return
	}
	pageview.RenderPage(c, orderOverviewPageTemplate, view)
}

// ProductOverviewPage 渲染商品概览页。
func (h *Handle) ProductOverviewPage(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	view, verr := h.productOverviewData(c.Request().Context(), q)
	if verr != nil {
		pageview.FailScene(c, orderErrScene, verr)
		return
	}
	pageview.RenderPage(c, productOverviewTemplate, view)
}

// settingsData 装配设置页（工程列表 + 设置现值）。
func (h *Handle) settingsData(ctx context.Context, project string) (*orderdto.OrderSettingsPageResp, error) {
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		return nil, lerr
	}
	selected := projectcontract.PickSelected(project, list)
	if selected == "" {
		return &orderdto.OrderSettingsPageResp{
			Title:       orderenums.OrderSettingsTitle,
			Projects:    list,
			Settings:    &orderdto.OrderSettingsReq{},
			CarrierHref: "/admin/carriers",
			CouponHref:  "/admin/coupons",
		}, nil
	}
	view, serr := h.svc.OrderSettingsPageData(ctx, selected)
	if serr != nil {
		return nil, serr
	}
	view.Title, view.Projects = orderenums.OrderSettingsTitle, list
	return view, nil
}

// overviewData 装配订单概览页。
func (h *Handle) overviewData(ctx context.Context, q *orderdto.OverviewQuery) (*orderdto.OrderOverviewPageResp, error) {
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		return nil, lerr
	}
	selected := projectcontract.PickSelected(q.Project, list)
	if selected == "" {
		return &orderdto.OrderOverviewPageResp{
			Title:      orderenums.OrderOverviewTitle,
			Projects:   list,
			From:       q.From,
			To:         q.To,
			Settlement: &orderdto.SettlementSummary{},
		}, nil
	}
	view, verr := h.svc.OrderOverview(ctx, selected, q.From, q.To, q.Grain)
	if verr != nil {
		return nil, verr
	}
	view.Title, view.Projects = orderenums.OrderOverviewTitle, list
	return view, nil
}

// productOverviewData 装配商品概览页。
func (h *Handle) productOverviewData(ctx context.Context, q *orderdto.OverviewQuery) (*orderdto.ProductOverviewPageResp, error) {
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		return nil, lerr
	}
	selected := projectcontract.PickSelected(q.Project, list)
	if selected == "" {
		return &orderdto.ProductOverviewPageResp{
			Title:    orderenums.ProductOverviewTitle,
			Projects: list,
			From:     q.From,
			To:       q.To,
		}, nil
	}
	view, verr := h.svc.ProductOverview(ctx, selected, q.From, q.To)
	if verr != nil {
		return nil, verr
	}
	view.Title, view.Projects = orderenums.ProductOverviewTitle, list
	return view, nil
}
