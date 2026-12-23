package orderhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// 阶段 E：订单设置页、订单概览页、商品概览页（只读报表 + 设置表单）。

const (
	orderSettingsPageTemplate      = "admin/order/order_settings.html"
	orderOverviewPageTemplate      = "admin/order/order_overview.html"
	orderOverviewWaterfallTemplate = "admin/order/components/order_overview_waterfall.html"
	orderOverviewRiskTemplate      = "admin/order/components/order_overview_risk.html"
	orderOverviewSlowTemplate      = "admin/order/components/order_overview_slow.html"
	productOverviewTemplate        = "admin/product/product_overview.html"
	productOverviewSplitTmpl       = "admin/product/components/product_overview_split.html"
)

// orderEPageService 是本 handle 需要的报表 / 设置页读口与设置写口（依赖在构造时一次给齐）。
type orderEPageService interface {
	OrderSettingsPageData(ctx context.Context, projectID string) (*orderdto.OrderSettingsPageResp, error)
	SaveOrderSettingsPage(ctx context.Context, form *orderdto.OrderSettingsFormReq, operatorID, operatorName string) error
	ListDiscountRules(ctx context.Context, projectID string) ([]*orderdto.DiscountRuleResp, error)
	SaveDiscountRule(ctx context.Context, in *orderdto.DiscountRuleResp) error
	DeleteDiscountRule(ctx context.Context, projectID, id string) error
	GetOrderNotifySettings(ctx context.Context, projectID string) (*orderdto.OrderNotifySettingsResp, error)
	SaveOrderNotifySettings(ctx context.Context, projectID string, in *orderdto.OrderNotifySettingsResp, operatorID, operatorName string) error
	OrderNotifyTemplateOptions(ctx context.Context) []*orderdto.OrderNotifyTemplateOption
	OrderOverview(ctx context.Context, projectID, from, to, grain, paymentMethod, utmSource string) (*orderdto.OrderOverviewPageResp, error)
	OrderOverviewTab(ctx context.Context, tab, projectID, from, to, grain, paymentMethod, utmSource string) (*orderdto.OrderOverviewPageResp, error)
	ProductOverview(ctx context.Context, projectID, from, to, dim string, newOnly bool) (*orderdto.ProductOverviewPageResp, error)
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
	if view.SelectedProject != "" {
		view.WorkbenchCards = h.workbenchCards(c, view.SelectedProject)
	}
	pageview.RenderPage(c, orderOverviewPageTemplate, view)
}

// OrderOverviewWaterfallFragment 按需渲染订单概览「瀑布与来源」Tab 片段。
func (h *Handle) OrderOverviewWaterfallFragment(c *web.Ctx) {
	h.renderOrderOverviewTab(c, "waterfall", orderOverviewWaterfallTemplate)
}

// OrderOverviewRiskFragment 按需渲染订单概览「预估与异常」Tab 片段。
func (h *Handle) OrderOverviewRiskFragment(c *web.Ctx) {
	h.renderOrderOverviewTab(c, "risk", orderOverviewRiskTemplate)
}

// OrderOverviewSlowFragment 按需渲染订单概览「滞销商品」Tab 片段。
func (h *Handle) OrderOverviewSlowFragment(c *web.Ctx) {
	h.renderOrderOverviewTab(c, "slow", orderOverviewSlowTemplate)
}

func (h *Handle) renderOrderOverviewTab(c *web.Ctx, tab, tpl string) {
	q, err := binding.ParseQuery[orderdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	view, verr := h.overviewTabData(c.Request().Context(), tab, q)
	if verr != nil {
		pageview.FailScene(c, orderErrScene, verr)
		return
	}
	pageview.RenderFragment(c, tpl, view)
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

// ProductOverviewSplit 只渲染「商品排行 + 维度表现」两块，供页内排序 / 维度切换的局部刷新用。
func (h *Handle) ProductOverviewSplit(c *web.Ctx) {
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
	pageview.RenderFragment(c, productOverviewSplitTmpl, view)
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
			Title:    orderenums.OrderSettingsTitle,
			Projects: list,
			Settings: &orderdto.OrderSettingsReq{},
		}, nil
	}
	view, serr := h.svc.OrderSettingsPageData(ctx, selected)
	if serr != nil {
		return nil, serr
	}
	view.Title, view.Projects = orderenums.OrderSettingsTitle, list
	if ns, nerr := h.svc.GetOrderNotifySettings(ctx, selected); nerr == nil {
		view.NotifySettings = ns
	}
	view.TemplateOptions = h.svc.OrderNotifyTemplateOptions(ctx)
	return view, nil
}

// defaultWeekRange 返回本周（周一至今天）的 YYYY-MM-DD 区间，供订单概览默认展示。
func defaultWeekRange(now time.Time) (from, to string) {
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	monday := now.AddDate(0, 0, -(wd - 1))
	return monday.Format("2006-01-02"), now.Format("2006-01-02")
}

// overviewData 装配订单概览页。
func (h *Handle) overviewData(ctx context.Context, q *orderdto.OverviewQuery) (*orderdto.OrderOverviewPageResp, error) {
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		return nil, lerr
	}
	from, to := strings.TrimSpace(q.From), strings.TrimSpace(q.To)
	if from == "" && to == "" {
		from, to = defaultWeekRange(time.Now())
	}
	grain := strings.TrimSpace(q.Grain)
	if grain == "" {
		grain = "day"
	}
	selected := projectcontract.PickSelected(q.Project, list)
	if selected == "" {
		return &orderdto.OrderOverviewPageResp{
			Title:    orderenums.OrderOverviewTitle,
			Projects: list,
			From:     from,
			To:       to,
			Settlement: &orderdto.SettlementSummary{
				From:  from,
				To:    to,
				Grain: grain,
			},
		}, nil
	}
	view, verr := h.svc.OrderOverview(ctx, selected, from, to, grain, q.PaymentMethod, q.UTMSource)
	if verr != nil {
		return nil, verr
	}
	if view.Settlement == nil {
		view.Settlement = &orderdto.SettlementSummary{From: from, To: to, Grain: grain}
	}
	view.Title, view.Projects = orderenums.OrderOverviewTitle, list
	return view, nil
}

func (h *Handle) overviewTabData(ctx context.Context, tab string, q *orderdto.OverviewQuery) (*orderdto.OrderOverviewPageResp, error) {
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		return nil, lerr
	}
	from, to := strings.TrimSpace(q.From), strings.TrimSpace(q.To)
	if from == "" && to == "" {
		from, to = defaultWeekRange(time.Now())
	}
	grain := strings.TrimSpace(q.Grain)
	if grain == "" {
		grain = "day"
	}
	selected := projectcontract.PickSelected(q.Project, list)
	if selected == "" {
		return &orderdto.OrderOverviewPageResp{From: from, To: to}, nil
	}
	return h.svc.OrderOverviewTab(ctx, tab, selected, from, to, grain, q.PaymentMethod, q.UTMSource)
}

// productOverviewData 装配商品概览页。
func (h *Handle) productOverviewData(ctx context.Context, q *orderdto.OverviewQuery) (*orderdto.ProductOverviewPageResp, error) {
	list, lerr := h.projects.List(ctx)
	if lerr != nil {
		return nil, lerr
	}
	selected := projectcontract.PickSelected(q.Project, list)
	// 未给区间时默认本周（周一到今天），与日期控件里的「本周」快捷一致。
	from, to := strings.TrimSpace(q.From), strings.TrimSpace(q.To)
	if from == "" && to == "" {
		from, to = defaultWeekRange(time.Now())
	}
	if selected == "" {
		return &orderdto.ProductOverviewPageResp{
			Title:    orderenums.ProductOverviewTitle,
			Projects: list,
			From:     from,
			To:       to,
			Dim:      q.Dim,
		}, nil
	}
	view, verr := h.svc.ProductOverview(ctx, selected, from, to, q.Dim, strings.TrimSpace(q.New) == "1")
	if verr != nil {
		return nil, verr
	}
	view.Title, view.Projects = orderenums.ProductOverviewTitle, list
	return view, nil
}

// OrderNotifySettingsSave 保存「订单通知模板」设置（每个状态选一个邮件模板，空 = 不发）。
func (h *Handle) OrderNotifySettingsSave(c *web.Ctx) {
	form, err := binding.ParseForm[orderdto.OrderNotifySettingsFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, orderenums.Err(orderenums.ErrInvalidParam))
		return
	}
	in := &orderdto.OrderNotifySettingsResp{
		PendingTemplate: form.PendingTemplate, PaidTemplate: form.PaidTemplate,
		ProcessingTemplate: form.ProcessingTemplate, ShippedTemplate: form.ShippedTemplate,
		CompletedTemplate: form.CompletedTemplate, CancelledTemplate: form.CancelledTemplate,
		RefundedTemplate: form.RefundedTemplate, NoteTemplate: form.NoteTemplate,
	}
	if serr := h.svc.SaveOrderNotifySettings(c.Request().Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}
