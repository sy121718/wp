package orderhttp

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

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

func routeAllowed(c *gin.Context, path, method string) bool {
	status, _ := mw.CasbinDecide(c, path, method)
	return status == 0
}

func (h *orderWorkbenchHandle) PendingWorkbench(c *gin.Context) {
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

func (h *orderWorkbenchHandle) pendingWorkbenchData(c *gin.Context, q *orderdto.PendingWorkbenchQuery) (*orderdto.PendingWorkbenchView, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.PendingWorkbench(ctx, projectcontract.PickSelected(q.Project, projects), q.Status, q.Page)
	if err != nil {
		return nil, err
	}
	data.Projects = projects
	data.Pagination = pagination.Page{Base: c.Request.URL.RequestURI(), Total: data.Total, Page: data.Page, Limit: data.Limit}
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

func (h *orderWorkbenchHandle) CompletedWorkbench(c *gin.Context) {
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

func (h *orderWorkbenchHandle) completedWorkbenchData(c *gin.Context, q *orderdto.OverviewQuery) (*orderdto.CompletedWorkbenchView, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.CompletedWorkbench(ctx, projectcontract.PickSelected(q.Project, projects), q)
	if err != nil {
		return nil, err
	}
	data.Projects = projects
	data.Pagination = pagination.Page{Base: c.Request.URL.RequestURI(), Total: data.Total, Page: data.Page, Limit: data.Limit}
	data.CanAftersale = routeAllowed(c, "/admin/returns/new", http.MethodGet) && routeAllowed(c, "/admin/returns/create", http.MethodPost)
	data.CanCorrect = routeAllowed(c, "/admin/orders/profit", http.MethodGet) && routeAllowed(c, "/admin/corrections/apply", http.MethodPost)
	return data, nil
}

func (h *orderWorkbenchHandle) BulkFinish(c *gin.Context) {
	pageview.OnScene(orderErrScene).RunForm[orderdto.BulkFinishForm, *orderdto.BulkFinishResult](c,
		func(ctx context.Context, req *orderdto.BulkFinishForm) (*orderdto.BulkFinishResult, error) {
			req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
			return h.svc.BulkFinishOrders(ctx, req)
		}, func(c *gin.Context, data *orderdto.BulkFinishResult) {
			pageview.RenderFragment(c, bulkFinishResultTemplate, data)
		})
}

func (h *orderWorkbenchHandle) WorkbenchOrderLookup(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.WorkbenchLookupQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	rows, err := h.svc.LookupWorkbenchOrders(c.Request.Context(), q.Project, q.Keyword)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	response.Success(c, rows)
}

func (h *orderWorkbenchHandle) AftersaleWorkbench(c *gin.Context) {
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

func (h *orderWorkbenchHandle) aftersaleWorkbenchData(c *gin.Context, q *orderdto.AftersaleWorkbenchQuery) (*orderdto.AftersaleWorkbenchView, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.AftersaleWorkbench(ctx, projectcontract.PickSelected(q.Project, projects), q)
	if err != nil {
		return nil, err
	}
	data.Projects = projects
	data.Page.Base = c.Request.URL.RequestURI()
	return data, nil
}

func (h *orderWorkbenchHandle) AftersaleDrawer(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.AftersaleDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.svc.AftersaleDrawerData(c.Request.Context(), q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderFragment(c, aftersaleDrawerTemplate, data)
}

func (h *orderWorkbenchHandle) CreateAftersale(c *gin.Context) {
	pageview.OnScene(orderErrScene).RunForm[orderdto.AftersaleCreateForm, uint64](c,
		func(ctx context.Context, req *orderdto.AftersaleCreateForm) (uint64, error) {
			req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
			return h.svc.CreateAftersale(ctx, req)
		}, func(c *gin.Context, _ uint64) { pageview.Success(c) })
}

func (h *orderWorkbenchHandle) ConfirmAftersaleRefund(c *gin.Context) {
	pageview.OnScene(orderErrScene).RunFormErr[orderdto.AftersaleActionForm](c,
		func(ctx context.Context, req *orderdto.AftersaleActionForm) error {
			req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
			return h.svc.ConfirmAftersaleRefund(ctx, req)
		}, pageview.Success)
}

func (h *orderWorkbenchHandle) CancelAftersale(c *gin.Context) {
	pageview.OnScene(orderErrScene).RunFormErr[orderdto.AftersaleActionForm](c, h.svc.CancelAftersale, pageview.Success)
}

func (h *orderPageHandle) workbenchCards(c *gin.Context, projectID string) *orderdto.OrderWorkbenchCards {
	reader, ok := h.orders.(interface {
		WorkbenchCards(context.Context, string, orderdto.OrderWorkbenchCards) (*orderdto.OrderWorkbenchCards, error)
	})
	if !ok || projectID == "" {
		return nil
	}
	cards, err := reader.WorkbenchCards(c.Request.Context(), projectID, orderdto.OrderWorkbenchCards{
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
func (h *orderEPageHandle) OrderSettingsSave(c *gin.Context) {
	pageview.OnScene(orderErrScene).RunFormErr[orderdto.OrderSettingsFormReq](c,
		func(ctx context.Context, form *orderdto.OrderSettingsFormReq) error {
			return h.svc.SaveOrderSettingsPage(ctx, form, strconv.FormatUint(builtin.CurrentUserID(c), 10), builtin.OperatorName(c))
		}, pageview.Success)
}

// QuickOrderAction 渲染当前状态允许的订单操作抽屉。
func (h *orderPageHandle) QuickOrderAction(c *gin.Context) {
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

func (h *orderPageHandle) quickOrderActionData(c *gin.Context, q *orderdto.OrderActionPageQuery) (*orderdto.OrderQuickActionView, error) {
	path, ok := quickOrderActionRoutes[q.Action]
	if !ok || orderQueryID(q.OrderID) == 0 || q.Project == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if !routeAllowed(c, path, http.MethodPost) {
		return nil, facing.WithStatus(facing.New("owActionDenied"), http.StatusForbidden)
	}
	order, err := h.orders.GetOrder(c.Request.Context(), &orderdto.GetOrderReq{ProjectID: q.Project, OrderID: orderQueryID(q.OrderID)})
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

func (h *orderWorkbenchHandle) SaveShippingAddress(c *gin.Context) {
	pageview.OnScene(orderErrScene).RunFormErr[orderdto.OrderShippingAddressForm](c,
		func(ctx context.Context, req *orderdto.OrderShippingAddressForm) error {
			req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
			return h.svc.SaveShippingAddress(ctx, req)
		}, pageview.Success)
}
