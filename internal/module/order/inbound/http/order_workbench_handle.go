package orderhttp

import (
	"context"
	"net/http"
	"strconv"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	pendingWorkbenchTemplate   = "admin/order/order_pending.html"
	completedWorkbenchTemplate = "admin/order/order_completed.html"
	aftersaleWorkbenchTemplate = "admin/order/aftersales.html"
	aftersaleDrawerTemplate    = "admin/order/drawers/aftersale_form.html"
	bulkFinishResultTemplate   = "admin/order/components/order_bulk_finish_result.html"
)

type orderWorkbenchHandle struct {
	svc      *orderservice.Service
	projects projectcontract.ProjectLister
}

func routeAllowed(c *web.Ctx, path, method string) bool {
	status, _ := mw.CasbinDecide(c, path, method)
	return status == 0
}

func (h *orderWorkbenchHandle) PendingWorkbench(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.PendingWorkbenchQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.pendingWorkbenchData(c, q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderPage(c, pendingWorkbenchTemplate, data)
}

func (h *orderWorkbenchHandle) pendingWorkbenchData(c *web.Ctx, q *orderdto.PendingWorkbenchQuery) (*orderdto.PendingWorkbenchView, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(q.Project, projects)
	var data *orderdto.PendingWorkbenchView
	if selected == "" {
		data = &orderdto.PendingWorkbenchView{Status: q.Status, Page: 1, Limit: 20}
	} else {
		data, err = h.svc.PendingWorkbench(ctx, selected, q.Status, q.Page)
		if err != nil {
			return nil, err
		}
	}
	data.Projects = projects
	data.Pagination = pagination.Page{Base: c.Request().URL.RequestURI(), Total: data.Total, Page: data.Page, Limit: data.Limit}
	data.StatusLabels = statusLabelFacts([]string{"pending", "paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping"}, orderenums.OrderStatusLabel)
	data.CanFinish = routeAllowed(c, "/api/order/update", http.MethodPost)
	data.CanDispatch, data.CanReplace = data.CanFinish, data.CanFinish
	data.CanBulkFinish = routeAllowed(c, "/admin/orders/bulk-finish", http.MethodPost)
	data.CanAftersale = routeAllowed(c, "/admin/returns", http.MethodGet)
	data.CanPay = routeAllowed(c, "/api/order/status", http.MethodPost)
	data.CanCancel = routeAllowed(c, "/api/order/cancel", http.MethodPost)
	data.CanAddress = routeAllowed(c, "/admin/orders/shipping-address", http.MethodPost)
	return data, nil
}

func (h *orderWorkbenchHandle) CompletedWorkbench(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.completedWorkbenchData(c, q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderPage(c, completedWorkbenchTemplate, data)
}

func (h *orderWorkbenchHandle) completedWorkbenchData(c *web.Ctx, q *orderdto.OverviewQuery) (*orderdto.CompletedWorkbenchView, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(q.Project, projects)
	var data *orderdto.CompletedWorkbenchView
	if selected == "" {
		data = &orderdto.CompletedWorkbenchView{Settlement: &orderdto.SettlementSummary{}, Page: 1, Limit: 20}
	} else {
		data, err = h.svc.CompletedWorkbench(ctx, selected, q)
		if err != nil {
			return nil, err
		}
	}
	data.Projects = projects
	data.Pagination = pagination.Page{Base: c.Request().URL.RequestURI(), Total: data.Total, Page: data.Page, Limit: data.Limit}
	data.CanAftersale = routeAllowed(c, "/admin/returns/new", http.MethodGet) && routeAllowed(c, "/admin/returns/create", http.MethodPost)
	data.CanCorrect = routeAllowed(c, "/admin/orders/profit", http.MethodGet) && routeAllowed(c, "/admin/corrections/apply", http.MethodPost)
	return data, nil
}

func (h *orderWorkbenchHandle) BulkFinish(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.BulkFinishForm](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	res, err := h.svc.BulkFinishOrders(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(bulkFinishResultTemplate, res), nil
}

func (h *orderWorkbenchHandle) WorkbenchOrderLookup(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.WorkbenchLookupQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	rows, err := h.svc.LookupWorkbenchOrders(c.Request().Context(), q.Project, q.Keyword)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	response.Success(c, rows)
}

func (h *orderWorkbenchHandle) AftersaleWorkbench(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.AftersaleWorkbenchQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.aftersaleWorkbenchData(c, q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderPage(c, aftersaleWorkbenchTemplate, data)
}

func (h *orderWorkbenchHandle) aftersaleWorkbenchData(c *web.Ctx, q *orderdto.AftersaleWorkbenchQuery) (*orderdto.AftersaleWorkbenchView, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(q.Project, projects)
	var data *orderdto.AftersaleWorkbenchView
	if selected == "" {
		data = &orderdto.AftersaleWorkbenchView{Counts: map[string]int64{}, Query: *q}
	} else {
		data, err = h.svc.AftersaleWorkbench(ctx, selected, q)
		if err != nil {
			return nil, err
		}
	}
	data.Projects = projects
	data.HasFilter = data.Query.HasFilter()
	data.Page.Base = c.Request().URL.RequestURI()
	return data, nil
}

func (h *orderWorkbenchHandle) AftersaleDrawer(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.AftersaleDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.svc.AftersaleDrawerData(c.Request().Context(), q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderFragment(c, aftersaleDrawerTemplate, data)
}

func (h *orderWorkbenchHandle) CreateAftersale(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.AftersaleCreateForm](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	if _, err := h.svc.CreateAftersale(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *orderWorkbenchHandle) ConfirmAftersaleRefund(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.AftersaleActionForm](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	if err := h.svc.ConfirmAftersaleRefund(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *orderWorkbenchHandle) CancelAftersale(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.AftersaleActionForm](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.CancelAftersale(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) workbenchCards(c *web.Ctx, projectID string) *orderdto.OrderWorkbenchCards {
	reader, ok := h.svc.(interface {
		WorkbenchCards(context.Context, string, orderdto.OrderWorkbenchCards) (*orderdto.OrderWorkbenchCards, error)
	})
	if !ok || projectID == "" {
		return nil
	}
	cards, err := reader.WorkbenchCards(c.Request().Context(), projectID, orderdto.OrderWorkbenchCards{
		Pending:   routeAllowed(c, "/admin/orders/pending", http.MethodGet),
		Aftersale: routeAllowed(c, "/admin/returns", http.MethodGet),
		Completed: routeAllowed(c, "/admin/orders/completed", http.MethodGet),
	})
	if err != nil {
		orderLogWriteError(c, err, "加载工作台快捷卡失败")
	}
	return cards
}

// OrderSettingsSave 保存工程设置并记录操作人。
func (h *Handle) OrderSettingsSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.OrderSettingsFormReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveOrderSettingsPage(c.Request().Context(), req, strconv.FormatUint(builtin.CurrentUserID(c), 10), builtin.OperatorName(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// QuickOrderAction 渲染当前状态允许的订单操作抽屉。
func (h *Handle) QuickOrderAction(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.quickOrderActionData(c, q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderFragment(c, "admin/order/drawers/order_quick_action.html", data)
}

func (h *Handle) quickOrderActionData(c *web.Ctx, q *orderdto.OrderActionPageQuery) (*orderdto.OrderQuickActionView, error) {
	path, ok := quickOrderActionRoutes[q.Action]
	if !ok || orderQueryID(q.OrderID) == 0 || q.Project == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if !routeAllowed(c, path, http.MethodPost) {
		return nil, facing.WithStatus(facing.New("owActionDenied"), http.StatusForbidden)
	}
	order, err := h.svc.GetOrder(c.Request().Context(), &orderdto.GetOrderReq{ProjectID: q.Project, OrderID: orderQueryID(q.OrderID)})
	if err != nil {
		return nil, err
	}
	head := order.Head
	if head.FrozenAt != nil || (q.Action == "address" && head.Status != "paid") || (q.Action == "pay" && head.Status != "pending") || (q.Action == "cancel" && head.Status != "pending" && head.Status != "paid") {
		return nil, orderenums.Err(orderenums.ErrStatusTransition)
	}
	return &orderdto.OrderQuickActionView{
		Action: q.Action, OrderID: head.ID, OrderNo: head.OrderNo, AdminNote: head.AdminNote, ProjectID: q.Project,
		Shipping: orderdto.OrderAddress{Name: head.ShipName, Phone: head.ShipPhone, Country: head.ShipCountry, Province: head.ShipProvince,
			City: head.ShipCity, District: head.ShipDistrict, Address: head.ShipAddress, Zip: head.ShipZip},
	}, nil
}

var quickOrderActionRoutes = map[string]string{"pay": "/api/order/status", "cancel": "/api/order/cancel", "note": "/api/order/note", "address": "/admin/orders/shipping-address"}

func (h *orderWorkbenchHandle) SaveShippingAddress(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.OrderShippingAddressForm](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	if err := h.svc.SaveShippingAddress(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
