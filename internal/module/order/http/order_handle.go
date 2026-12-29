package orderhttp

import (
	"context"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type orderActions interface {
	ListOrders(ctx context.Context, req *orderdto.ListOrderReq) (res *orderdto.OrderListResp, err error)
	GetOrder(ctx context.Context, req *orderdto.GetOrderReq) (res *orderdto.OrderDetailResp, err error)
	CreateAPIOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error)
	CancelOrder(ctx context.Context, req *orderdto.CancelOrderReq) (res *orderdto.CancelOrderResp, err error)
}

const orderOperatorTypeAdmin = "admin"

const orderErrScene = "order"

// Handle 是订单后台 API 的控制器集合。
type Handle struct {
	svc                *orderservice.Service
	orders             orderActions
	coupons            couponActions
	shipping           shippingActions
	returns            returnActions
	setRate            func(ctx context.Context, req *orderdto.SetRateReq) (res *orderdto.RateResp, err error)
	deleteDiscountRule func(ctx context.Context, projectID, id string) error

	// 后台页面用：工程筛选、站点筛选、商品/库存读口、字典、可售性、计划分配与退货仓库来源。
	projects       projectcontract.ProjectLister
	sites          projectcontract.SiteReader
	couponProjects CouponProjectPort

	createPage  orderservice.OrderCreateSources
	dict        sysconfigcontract.DictReader
	assignments *assignment.Store
	assignables assignment.Directory
	inventory   inventorycontract.InventoryService
}

// OrderPagePorts 是订单后台页面所需的读口；只在装配页面路由时传。
type OrderPagePorts struct {
	Projects       projectcontract.ProjectLister
	Sites          projectcontract.SiteReader
	CouponProjects CouponProjectPort

	Catalog      productcontract.ProductService
	Availability productcontract.VariantAvailabilityLookupPort
	Dict         sysconfigcontract.DictReader
	Assignments  *assignment.Store
	Assignables  assignment.Directory
	Inventory    inventorycontract.InventoryService
}

// NewHandle 构造订单后台 API 控制器。
func NewHandle(svc *orderservice.Service, pages ...OrderPagePorts) *Handle {
	h := &Handle{
		svc:                svc,
		orders:             svc,
		coupons:            svc,
		shipping:           svc,
		returns:            svc,
		setRate:            svc.SetRate,
		deleteDiscountRule: svc.DeleteDiscountRule,
	}
	if len(pages) > 0 {
		d := pages[0]
		h.projects, h.sites, h.couponProjects = d.Projects, d.Sites, d.CouponProjects

		h.dict = d.Dict
		h.createPage = orderservice.OrderCreateSources{Projects: d.Projects, Catalog: d.Catalog, Availability: d.Availability, Dict: d.Dict}
		h.assignments, h.assignables = d.Assignments, d.Assignables
		h.inventory = d.Inventory
	}
	return h
}

func operatorFromContext(c *web.Ctx) (id uint64, name string) {
	return builtin.CurrentUserID(c), strings.TrimSpace(mw.GetUsername(c))
}

// CreateOrder 创建订单（JSON 数据出口）。
func (h *Handle) CreateOrder(c *web.Ctx) (any, error) {
	req, err := binding.JSON[orderdto.CreateOrderReq](c)
	if err != nil {
		return nil, err
	}

	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
	if id, name := operatorFromContext(c); id != 0 || name != "" {
		req.CreateBy = id
	}

	return h.orders.CreateAPIOrder(c.Context(), req)
}

// GetOrder 取一条订单（JSON 数据出口）。
func (h *Handle) GetOrder(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.GetOrderReq](c)
	if err != nil {
		return nil, err
	}
	if req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return h.orders.GetOrder(c.Context(), req)
}

// ListOrders 列出订单（JSON 数据出口）。
func (h *Handle) ListOrders(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.ListOrderReq](c)
	if err != nil {
		return nil, err
	}
	return h.orders.ListOrders(c.Context(), req)
}

// ChangeStatus 流转订单状态（HTML 片段出口）。
func (h *Handle) ChangeStatus(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.OrderStatusForm](c)
	if err != nil {
		return nil, err
	}
	if form.OrderIDs != nil {
		return web.Done(h.changeStatusBatch(c, form))
	}
	if form.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := &orderdto.ChangeStatusReq{
		OrderID:  form.OrderID,
		ToStatus: form.ToStatus,
		Remark:   form.Remark,
	}
	req.OperatorID, req.OperatorName = operatorFromContext(c)
	req.OperatorType = "admin"
	if err := h.svc.ChangeStatus(c.Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkStatusChanged, "订单状态已流转。"), nil
}

func (h *Handle) CancelOrder(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.OrderCancelForm](c)
	if err != nil {
		return nil, err
	}
	if form.OrderIDs != nil {
		return web.Done(h.cancelOrderBatch(c, form))
	}
	if form.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := &orderdto.CancelOrderReq{OrderID: form.OrderID, Reason: form.Reason}
	req.OperatorID, req.OperatorName = operatorFromContext(c)
	req.OperatorType = "admin"
	if _, err := h.orders.CancelOrder(c.Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCancelled, "订单已取消，未发货部分库存已归还。"), nil
}

func (h *Handle) RefundOrder(c *web.Ctx) error {
	form, err := binding.Form[orderdto.OrderRefundForm](c)
	if err != nil {
		return err
	}
	id, name := operatorFromContext(c)
	return h.svc.RefundOrder(c.Context(), &orderdto.RefundOrderReq{OrderID: form.OrderID, Reason: form.Reason, TransactionID: form.TransactionID, Original: form.Original, OperatorID: id, OperatorName: name, OperatorType: "admin"})
}

func (h *Handle) ListItems(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.GetOrderReq](c)
	if err != nil {
		return nil, err
	}
	if req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	res, err := h.orders.GetOrder(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// ListLogs 列出订单日志（JSON 数据出口）。
func (h *Handle) ListLogs(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.GetOrderReq](c)
	if err != nil {
		return nil, err
	}
	if req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	res, err := h.orders.GetOrder(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return res.Logs, nil
}

// UpdateOrderNote 保存后台备注（HTML 片段出口）。
func (h *Handle) UpdateOrderNote(c *web.Ctx) error {
	form, err := binding.Form[orderdto.OrderNoteForm](c)
	if err != nil {
		return err
	}
	if form.OrderID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := &orderdto.UpdateOrderNoteReq{OrderID: form.OrderID, AdminNote: form.AdminNote}
	id, name := operatorFromContext(c)
	req.OperatorType = "admin"
	req.OperatorID = id
	req.OperatorName = name
	_, err = h.svc.UpdateOrderNote(c.Context(), req)
	return err
}

// ---------------------------------------------------------------- 订单列表页

// OrdersPage 渲染订单列表页。
func (h *Handle) OrdersPage(c *web.Ctx) (any, error) {
	return h.ordersPage(c, false)
}

// MyOrdersPage 渲染分配给我的订单。
func (h *Handle) MyOrdersPage(c *web.Ctx) (any, error) {
	return h.ordersPage(c, true)
}

func (h *Handle) ordersPage(c *web.Ctx, mineOnly bool) (*orderdto.OrderListResult, error) {
	query, err := binding.Query[orderdto.OrderListPageQuery](c)
	if err != nil {
		return nil, err
	}
	projects, err := h.projects.List(c.Context())
	if err != nil {
		return nil, err
	}
	// 普通列表已通过 /admin/orders 读取守卫。我的订单仅有分配可见性，另查详情权限。
	access := orderservice.OrderDetailAccess{All: true}
	if mineOnly {
		access = orderDetailAccess(c)
	}
	result, err := orderservice.QueryOrderList(c.Context(), query, orderservice.OrderListScope{
		Orders: h.orders, Projects: projects, Sites: h.sites, Assignments: h.assignments, UserID: builtin.CurrentUserID(c),
		MineOnly: mineOnly, DetailAccess: access,
	})
	if err != nil {
		return nil, err
	}
	result.Title = orderenums.OrdersHeading
	return result, nil
}

func countryLabelFunc(c *web.Ctx, dict sysconfigcontract.DictReader) func(string) string {
	label := countryLabelFn(c, dict)
	if label == nil {
		return func(code string) string { return strings.TrimSpace(code) }
	}
	return label
}

// ------------------------------------------------------------ 共享事实与出口

func countryLabelFn(c *web.Ctx, dict sysconfigcontract.DictReader) func(string) string {
	if c == nil || dict == nil {
		return nil
	}
	ctx := c.Context()
	lang := response.RequestLanguage(c)
	return func(code string) string {
		code = strings.TrimSpace(code)
		if code == "" {
			return ""
		}
		if label := strings.TrimSpace(dict.CountryLabel(ctx, lang, code)); label != "" {
			return label
		}
		return code
	}
}

func orderQueryID(raw string) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func orderFailureKey(err error) string {
	msg := facing.KeyOf(err)
	if msg == "" {
		return ""
	}
	for _, allowed := range orderenums.UserFacingMessages {
		if msg == allowed {
			return msg
		}
	}
	return ""
}

// orderBulkRejected 记录内部原因，并把批量失败收敛成 409 整批拒绝事实。
// 统一失败出口按错误状态码渲染首条拒绝明细。
func orderBulkRejected(c *web.Ctx, err error, message, firstID string) error {
	orderLogWriteError(c, err, message)
	reasonKey := orderenums.ErrInternal
	if key := orderFailureKey(err); key != "" {
		reasonKey = key
	}
	return facing.WithBlockedItems(orderenums.Err(orderenums.ErrBulkRejected), []facing.BlockedItem{{
		ID:        firstID,
		ReasonKey: reasonKey,
	}})
}

// orderLogWriteError 记录写失败的内部原因，对外只给声明词条。
func orderLogWriteError(c *web.Ctx, err error, message string) {
	logger.Scene(orderErrScene).With("user_id", builtin.CurrentUserID(c)).Error(err, message)
}

// ------------------------------------------------------------ 批量写

func (h *Handle) changeStatusBatch(c *web.Ctx, form *orderdto.OrderStatusForm) error {
	ids, err := orderservice.NormalizeBatchIDs(form.OrderIDs)
	if err != nil {
		return err
	}
	reqs, err := orderStatusBulkReqs(c, form, ids)
	if err != nil {
		return err
	}
	if err := h.svc.ChangeStatusBatch(c.Context(), reqs); err != nil {
		return orderBulkRejected(c, err, "批量流转订单失败", ids[0])
	}
	return nil
}

func orderStatusBulkReqs(c *web.Ctx, form *orderdto.OrderStatusForm,
	ids []string) ([]*orderdto.ChangeStatusReq, error) {
	to := strings.TrimSpace(form.ToStatus)
	if to == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	operatorID, operatorName := operatorFromContext(c)
	return orderChangeStatusReqs(ids, to, form.Remark, operatorID, operatorName), nil
}

func orderChangeStatusReqs(ids []string, to, remark string, operatorID uint64,
	operatorName string) []*orderdto.ChangeStatusReq {
	reqs := make([]*orderdto.ChangeStatusReq, 0, len(ids))
	for _, rawID := range ids {
		id, _ := strconv.ParseUint(rawID, 10, 64)
		reqs = append(reqs, &orderdto.ChangeStatusReq{
			OrderID:  id,
			ToStatus: to,
			Remark:   remark,

			OperatorType: orderOperatorTypeAdmin,
			OperatorID:   operatorID,
			OperatorName: operatorName,
		})
	}
	return reqs
}

func (h *Handle) cancelOrderBatch(c *web.Ctx, form *orderdto.OrderCancelForm) error {
	ids, err := orderservice.NormalizeBatchIDs(form.OrderIDs)
	if err != nil {
		return err
	}
	reqs, err := orderCancelBulkReqs(c, form, ids)
	if err != nil {
		return err
	}
	if err := h.svc.CancelOrderBatch(c.Context(), reqs); err != nil {
		return orderBulkRejected(c, err, "批量取消订单失败", ids[0])
	}
	return nil
}

func orderCancelBulkReqs(c *web.Ctx, form *orderdto.OrderCancelForm,
	ids []string) ([]*orderdto.CancelOrderReq, error) {
	// 批量取消的备注框就叫 remark；单条取消叫 reason。两者都接受，优先 remark。
	reason := strings.TrimSpace(form.Remark)
	if reason == "" {
		reason = strings.TrimSpace(form.Reason)
	}
	if reason == "" {
		return nil, orderenums.Err(orderenums.BulkCancelReasonRequired)
	}
	operatorID, operatorName := operatorFromContext(c)
	reqs := make([]*orderdto.CancelOrderReq, 0, len(ids))
	for _, rawID := range ids {
		id, _ := strconv.ParseUint(rawID, 10, 64)
		reqs = append(reqs, &orderdto.CancelOrderReq{
			OrderID:      id,
			Reason:       reason,
			OperatorType: orderOperatorTypeAdmin,
			OperatorID:   operatorID,
			OperatorName: operatorName,
		})
	}
	return reqs, nil
}
