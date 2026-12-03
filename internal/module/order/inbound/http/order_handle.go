package orderhttp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const orderOperatorTypeAdmin = "admin"

// OrderListPageTemplate 是订单列表页模板。
const OrderListPageTemplate = "admin/order/orders.html"

const orderErrScene = "order"

// Handle 是订单后台 API 的控制器集合。
type Handle struct {
	svc ordercontract.OrderService
}

// NewHandle 构造订单后台 API 控制器。
func NewHandle(svc ordercontract.OrderService) *Handle { return &Handle{svc: svc} }

func operatorFromContext(c *gin.Context) (id uint64, name string) {
	name = strings.TrimSpace(builtin.GetUsername(c))
	if v, exists := c.Get("user_id"); exists {
		switch t := v.(type) {
		case uint64:
			id = t
		case int64:
			id = uint64(t)
		case int:
			id = uint64(t)
		case string:
			if n, perr := strconv.ParseUint(t, 10, 64); perr == nil {
				id = n
			}
		}
	}
	return id, name
}

// CreateOrder 创建订单（JSON 数据出口）。
func (h *Handle) CreateOrder(c *gin.Context) {
	req, err := binding.ParseJSON[orderdto.CreateOrderReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}

	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request.UserAgent()
	if id, name := operatorFromContext(c); id != 0 || name != "" {
		req.CreateBy = id
	}

	res, err := h.svc.CreateAPIOrder(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.SuccessWithMessage(c, orderenums.MsgCreateSuccess, res)
}

// GetOrder 取一条订单（JSON 数据出口）。
func (h *Handle) GetOrder(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.GetOrderReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	if req.OrderID == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, facing.New(orderenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.GetOrder(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// ListOrders 列出订单（JSON 数据出口）。
func (h *Handle) ListOrders(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.ListOrderReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	res, err := h.svc.ListOrders(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// ChangeStatus 流转订单状态（HTML 片段出口）。
func (h *Handle) ChangeStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		h.orderStatusBulk(c)
		return
	}
	form, err := binding.ParseForm[orderdto.OrderStatusForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.OrderID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.ChangeStatusReq{
		OrderID:  form.OrderID,
		ToStatus: form.ToStatus,
		Remark:   form.Remark,
	}
	req.OperatorID, req.OperatorName = operatorFromContext(c)
	req.OperatorType = "admin"
	if err := h.svc.ChangeStatus(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordStChanged")
}

// CancelOrder 取消订单（HTML 片段出口）。
func (h *Handle) CancelOrder(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		h.orderCancelBulk(c)
		return
	}
	form, err := binding.ParseForm[orderdto.OrderCancelForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.OrderID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.CancelOrderReq{OrderID: form.OrderID, Reason: form.Reason}
	req.OperatorID, req.OperatorName = operatorFromContext(c)
	req.OperatorType = "admin"
	if _, err := h.svc.CancelOrder(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordCancelled")
}

// RefundOrder 退款订单（HTML 片段出口）。
func (h *Handle) RefundOrder(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[orderdto.OrderRefundForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.OrderID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.RefundOrderReq{
		OrderID:       form.OrderID,
		Reason:        form.Reason,
		TransactionID: form.TransactionID,
	}
	req.OperatorID, req.OperatorName = operatorFromContext(c)
	req.OperatorType = "admin"
	if err := h.svc.RefundOrder(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordRefunded")
}

// ListItems 列出订单明细（JSON 数据出口）。
func (h *Handle) ListItems(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.GetOrderReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	if req.OrderID == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, facing.New(orderenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.GetOrder(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res.Items)
}

// ListLogs 列出订单日志（JSON 数据出口）。
func (h *Handle) ListLogs(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.GetOrderReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	if req.OrderID == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, facing.New(orderenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.GetOrder(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res.Logs)
}

// UpdateOrderNote 保存后台备注（HTML 片段出口）。
func (h *Handle) UpdateOrderNote(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[orderdto.OrderNoteForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.OrderID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.UpdateOrderNoteReq{OrderID: form.OrderID, AdminNote: form.AdminNote}
	id, name := operatorFromContext(c)
	req.OperatorType = "admin"
	req.OperatorID = id
	req.OperatorName = name
	if _, err := h.svc.UpdateOrderNote(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordNoteSaved")
}

// ---------------------------------------------------------------- 订单列表页

type orderPageHandle struct {
	orders   ordercontract.OrderService
	projects projectcontract.ProjectLister

	dict sysconfigcontract.DictReader

	assignments *assignment.Store
	assignables assignment.Directory
}

// NewOrderPageHandle 构造订单列表页控制器。
func NewOrderPageHandle(orders ordercontract.OrderService, projects projectcontract.ProjectLister,
	dict sysconfigcontract.DictReader) *orderPageHandle {
	return &orderPageHandle{orders: orders, projects: projects, dict: dict}
}

var orderStatusValues = []string{
	"", "pending", "paid", "shipped", "completed", "cancelled", "refunded",
}

// OrdersPage 渲染订单列表页。
func (h *orderPageHandle) OrdersPage(c *gin.Context) {
	h.ordersPage(c, false)
}

// MyOrdersPage 渲染分配给我的订单。
func (h *orderPageHandle) MyOrdersPage(c *gin.Context) {
	h.ordersPage(c, true)
}

func (h *orderPageHandle) ordersPage(c *gin.Context, mineOnly bool) {
	ctx := c.Request.Context()
	query, err := binding.ParseQuery[orderdto.OrderListPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	// 旧链接把 orderId 挂在列表上：引导到独立详情页，列表本身不再加载详情。
	if orderID := orderQueryID(query.OrderID); orderID != 0 {
		if projectID := strings.TrimSpace(query.Project); projectID != "" {
			c.Redirect(http.StatusFound, orderDetailHref(projectID, orderFilterOf(query), orderID))
			return
		}
		c.Redirect(http.StatusFound, "/admin/orders")
		return
	}

	projects, loadErr := h.projects.List(ctx)

	loadErrText := ""
	if loadErr != nil {
		projects = nil
		loadErrText = orderFacingError(c, loadErr)
	}

	selected := ""
	if loadErr == nil {
		selected = projectcontract.PickSelected(query.Project, projects)
	}

	page, limit := orderPageWindow(query.Page, query.Limit, query.Offset)
	filter := orderFilterOf(query)
	var ids []uint64
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myOrderIDs(c)
		if idsErr != nil {
			loadErrText = firstNonEmpty(loadErrText, orderFacingError(c, idsErr))
			ids = []uint64{}
		}
	}
	data := h.ordersPageData(c, selected, filter, page, limit, loadErrText, ids)
	// 用回执里的生效区间重建链接：起止只给一端时不把另一端补成空参数，
	// 分页 / 详情返回也不会丢失用户刚选的时间窗。
	filter.From, filter.To = data.FilterFrom, data.FilterTo
	if data.Page > 0 {
		page = data.Page
	}
	if data.Limit > 0 {
		limit = data.Limit
	}
	orders := data.Orders

	view := &orderdto.OrderListPageResp{
		Title:           orderenums.OrdersHeading,
		Projects:        projects,
		SelectedProject: selected,

		Orders: orders,
		Counts: data.Counts,
		Total:  data.Total,

		StatusTabs: orderStatusTabs(),

		CountsAll: countsAll(data.Counts),

		OrderStatusLabel: orderStatusLabelFunc(c),
		FilterStatus:     filter.Status,

		FulfillmentTabs:   fulfillmentTabs(),
		FulfillmentLabels: fulfillmentPageFacts(filter.Fulfillment, orders),
		FilterFulfillment: filter.Fulfillment,
		CreatedViaValues:  createdViaValues,
		FilterCreatedVia:  filter.CreatedVia,
		CreatedViaLabels:  statusLabelFacts(createdViaValues, orderenums.CreatedViaLabel),

		MineOnly: mineOnly,
		BasePath: orderBasePath(mineOnly),

		FilterKeyword:     filter.Keyword,
		FilterPayment:     filter.PaymentMethod,
		FilterFrom:        filter.From,
		FilterTo:          filter.To,
		FilterSales:       filter.Sales,
		SalesCount:        data.Counts["paid"] + data.Counts["shipped"] + data.Counts["completed"],
		FulfillmentCounts: data.FulfillmentCounts,

		LoadErr: data.LoadErr,

		ListQuery: orderListQuery(selected, filter, page, limit),

		CountryLabel: countryLabelFunc(c, h.dict),
		Page:         page,
		Limit:        limit,
	}

	view.Pagination = pagination.Page{
		Total: data.Total, Page: page, Limit: limit,
		Base: backpath.WithParams("/admin/orders", map[string]string{
			"project": selected, "status": filter.Status, "keyword": filter.Keyword,
			"paymentMethod": filter.PaymentMethod, "createdVia": filter.CreatedVia,
			"fulfillment": filter.Fulfillment, "from": filter.From, "to": filter.To,
			"sales": boolQuery(filter.Sales),
		}),
	}
	if !mineOnly {
		view.WorkbenchCards = h.workbenchCards(c, selected)
	}
	pageview.RenderPage(c, OrderListPageTemplate, view)
}

// myOrderIDs 返回分配给我或我的角色的订单 id；能力未装配时按空集合处理。
func (h *orderPageHandle) myOrderIDs(c *gin.Context) ([]uint64, error) {
	if h.assignments == nil {
		return []uint64{}, nil
	}
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return []uint64{}, nil
	}
	roles, err := casbin.GetRoleCodesByUserID(strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	keys, err := h.assignments.VisibleRecordIDs(c.Request.Context(), "order", uid, roles)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(keys))
	for _, key := range keys {
		if id, perr := strconv.ParseUint(key, 10, 64); perr == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func orderBasePath(mineOnly bool) string {
	if mineOnly {
		return "/admin/my/orders"
	}
	return "/admin/orders"
}

func orderFilterOf(query *orderdto.OrderListPageQuery) orderdto.OrderPageFilter {
	return orderdto.OrderPageFilter{
		Status:        strings.TrimSpace(query.Status),
		Keyword:       strings.TrimSpace(query.Keyword),
		PaymentMethod: strings.TrimSpace(query.PaymentMethod),
		CreatedVia:    strings.TrimSpace(query.CreatedVia),
		Fulfillment:   strings.TrimSpace(query.Fulfillment),
		From:          strings.TrimSpace(query.From),
		To:            strings.TrimSpace(query.To),
		Sales:         strings.TrimSpace(query.Sales) == "1",
	}
}

func (h *orderPageHandle) ordersPageData(c *gin.Context, selected string, filter orderdto.OrderPageFilter,
	page, limit int, loadErrText string, ids []uint64) *orderdto.OrderListPageResp {
	ctx := c.Request.Context()

	out := &orderdto.OrderListPageResp{
		LoadErr:           loadErrText,
		Counts:            countsFilled(nil, orderStatusValues),
		FulfillmentCounts: countsFilled(nil, orderenums.FulfillmentStatuses),
		FilterFrom:        filter.From,
		FilterTo:          filter.To,
		FilterSales:       filter.Sales,
	}
	if selected == "" {
		return out
	}
	list, lerr := h.orders.ListOrders(ctx, &orderdto.ListOrderReq{
		ProjectID:         selected,
		Status:            filter.Status,
		Keyword:           filter.Keyword,
		PaymentMethod:     filter.PaymentMethod,
		CreatedVia:        filter.CreatedVia,
		FulfillmentStatus: filter.Fulfillment,
		From:              filter.From,
		To:                filter.To,
		SalesOnly:         filter.Sales,
		IDs:               ids,
		Page:              page,
		Limit:             limit,
	})
	if lerr != nil {
		out.LoadErr = firstNonEmpty(out.LoadErr, orderFacingError(c, lerr))
		return out
	}

	// 用服务端收敛后的区间回填：模板与链接只展示生效值。
	out.FilterFrom, out.FilterTo = list.From, list.To
	out.Orders, out.Total = list.List, list.Total
	out.Page, out.Limit = list.Page, list.Limit
	out.Counts = countsFilled(list.Counts, orderStatusValues)
	out.FulfillmentCounts = countsFilled(list.FulfillmentCounts, orderenums.FulfillmentStatuses)
	return out
}

func orderListQuery(projectID string, filter orderdto.OrderPageFilter, page, limit int) string {
	q := url.Values{}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			q.Set(key, value)
		}
	}
	set("project", projectID)
	set("keyword", filter.Keyword)
	set("paymentMethod", filter.PaymentMethod)
	set("createdVia", filter.CreatedVia)
	set("from", filter.From)
	set("to", filter.To)
	if page > 0 {
		set("page", strconv.Itoa(page))
	}
	if limit > 0 {
		set("limit", strconv.Itoa(limit))
	}
	return q.Encode()
}

func boolQuery(v bool) string {
	if v {
		return "1"
	}
	return ""
}

func countryLabelFunc(c *gin.Context, dict sysconfigcontract.DictReader) func(string) string {
	label := countryLabelFn(c, dict)
	if label == nil {
		return func(code string) string { return strings.TrimSpace(code) }
	}
	return label
}

// ------------------------------------------------------------ 共享事实与出口

func countsFilled(counts map[string]int64, keys []string) map[string]int64 {
	out := make(map[string]int64, len(keys))
	for _, k := range keys {
		out[k] = counts[k]
	}
	return out
}

func orderStatusTabs() []orderdto.StatusTabResp {
	tabs := make([]orderdto.StatusTabResp, 0, len(orderStatusValues))
	for _, v := range orderStatusValues {
		tabs = append(tabs, orderdto.StatusTabResp{Value: v, Kind: orderenums.OrderStatusTone(v)})
	}
	return tabs
}

func returnStatusTabs() []orderdto.StatusTabResp {
	tabs := make([]orderdto.StatusTabResp, 0, len(returnStatusValues))
	for _, v := range returnStatusValues {
		tabs = append(tabs, orderdto.StatusTabResp{Value: v, Kind: orderenums.ReturnStatusTone(v)})
	}
	return tabs
}

var createdViaValues = []string{"", "checkout", "admin", "api"}

func fulfillmentTabs() []orderdto.StatusTabResp {
	tabs := make([]orderdto.StatusTabResp, 0, len(orderenums.FulfillmentStatuses))
	for _, v := range orderenums.FulfillmentStatuses {
		tabs = append(tabs, orderdto.StatusTabResp{Value: v, Kind: orderenums.FulfillmentTone(v)})
	}
	return tabs
}

func fulfillmentPageFacts(filterValue string, orders []*orderdto.OrderResp) map[string]orderdto.StatusLabelFact {
	list := append([]string(nil), orderenums.FulfillmentStatuses...)
	list = append(list, filterValue)
	for _, o := range orders {
		if o != nil {
			list = append(list, o.FulfillmentStatus)
		}
	}
	return statusLabelFacts(list, orderenums.FulfillmentLabel)
}

type translate = func(key, fallback string) string

func orderTr(c *gin.Context) translate {
	return func(key, fallback string) string {
		return response.ArgsText(c, key, fallback, nil)
	}
}

type orderLabel struct{ key, fallback string }

func orderLabelOf(tr translate, l orderLabel) string {
	if tr == nil {
		return l.fallback
	}
	return tr(l.key, l.fallback)
}

func countryLabelFn(c *gin.Context, dict sysconfigcontract.DictReader) func(string) string {
	if c == nil || dict == nil {
		return nil
	}
	ctx := c.Request.Context()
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

// orderPageWindow 解析页面分页事实：缺 page 时按 offset 回算页码。
func orderPageWindow(pageRaw, limitRaw, offsetRaw string) (page, limit int) {
	page, _ = strconv.Atoi(strings.TrimSpace(pageRaw))
	limit, _ = strconv.Atoi(strings.TrimSpace(limitRaw))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if strings.TrimSpace(pageRaw) != "" {
		return page, limit
	}
	if offset, err := strconv.Atoi(strings.TrimSpace(offsetRaw)); err == nil && offset > 0 {
		page = offset/limit + 1
	}
	return page, limit
}

func orderQueryID(raw string) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// orderFacingMsg 把错误收成一条消息事实，取词留给出口。
//
// 允许上屏的只有 orderenums.UserFacingMessages 里的 key；其余一律归口成内部错误文案。
func orderFacingMsg(c *gin.Context, err error) facing.Msg {
	if err == nil {
		return facing.Msg{}
	}
	if key := orderFacingText(err.Error()); key != "" {
		// Key 与 Fallback 同值是有意的：词库查得到就用译文，查不到时
		// response.ArgsText 会先看 fallback 是否等于 key，相等即整条归口
		// 成内部错误文案 —— 这正是我们要的「不许裸 key 上屏」。
		return facing.Msg{Key: key, Fallback: key}
	}
	// orderFacingText 白名单里有 ErrInternal 这个中文常量（不是 key），
	// 它上面已经命中过；走到这里说明是真实失败，记日志再归口。
	logger.Scene("order-page").With("path", c.Request.URL.Path).Error(err, "订单后台页处理失败")
	return pageview.InternalMsg()
}

// orderFacingError 保留原签名：调用点都在页面 View 里填 LoadErr 字符串。
//
// nil 必须在进 MsgText 之前短路：空 Msg{} 会被 ArgsText 当成「缺词」，
// 反过来产出一条内部错误文案 —— nil 不是错误，不该产出任何文案。
func orderFacingError(c *gin.Context, err error) string {
	if err == nil {
		return ""
	}
	return response.MsgText(c, orderFacingMsg(c, err))
}

func orderFacingText(raw string) string {
	msg := strings.TrimSpace(raw)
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

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ---------------------------------------------------------------- 写出口

var orderWriteFallback = map[string]string{
	"ordSaved":        "已保存。",
	"ordStChanged":    "订单状态已流转。",
	"ordCancelled":    "订单已取消，未发货部分库存已归还。",
	"ordRefunded":     "订单已退款。",
	"ordNoteSaved":    "后台备注已保存。",
	"ordCpDeleted":    "优惠码已删除。",
	"ordShipped":      "已发货，库存已按明细扣减。",
	"ordCarrierSaved": "承运商已保存。",
	"ordRetApproved":  "退货申请已通过。",
	"ordRetRejected":  "退货申请已拒绝。",
	"ordRetReceived":  "退货已收货，库存与退款已处理。",
}

// orderWriteOK 输出纯成功消息：只有一句结论，走共享成功出口。
func orderWriteOK(c *gin.Context, key string) {
	pageview.SuccessMessage(c, key, orderWriteFallback[key])
}

// orderWriteResultNav 渲染带实体链接的结论片段。
func orderWriteResultNav(c *gin.Context, key, href string) {
	pageview.RenderFragment(c, "admin/order/order_write_result.html", map[string]any{"Key": key, "Href": href})
}

// orderWriteBadInput 把原生 binder / 表单校验的失败交给统一失败出口。
func orderWriteBadInput(c *gin.Context, key string) {
	orderWriteFail(c, facing.WithStatus(facing.New(key), http.StatusBadRequest))
}

// orderWriteFail 是 order 写端点的 HTML 失败出口。
func orderWriteFail(c *gin.Context, err error) {
	pageview.FailStatus(c, response.ErrorStatus(err), orderErrScene, err)
}

// orderWriteFailure 记录内部原因后走公共失败出口。
func orderWriteFailure(c *gin.Context, err error, message string) {
	orderLogWriteError(c, err, message)
	orderWriteFail(c, err)
}

// orderBulkRejected 记录内部原因，并把批量失败收敛成 409 整批拒绝事实。
// 统一失败出口按错误状态码渲染，明细仍由 orderBulkRejectedError 携带。
func orderBulkRejected(c *gin.Context, err error, message, firstID string) error {
	orderLogWriteError(c, err, message)
	return facing.WithStatus(&orderBulkRejectedError{items: []facing.BlockedItem{{
		ID:        firstID,
		ReasonKey: orderenums.ErrBulkRejected,
		Fallback:  orderFacingFallback(c, err),
	}}}, http.StatusConflict)
}

type orderBulkRejectedError struct {
	items []facing.BlockedItem
}

func (e *orderBulkRejectedError) Error() string { return orderenums.ErrBulkRejected }

func (e *orderBulkRejectedError) Facing() (string, string) {
	return orderenums.ErrBulkRejected, ""
}

func (e *orderBulkRejectedError) BlockedItems() []facing.BlockedItem { return e.items }

// orderNormalizeBulkIDs 把归一交给 service（去重与上限属于业务规则），
// 这里只负责把失败事实交给共享出口。
func orderNormalizeBulkIDs(c *gin.Context, ids []string) ([]string, bool) {
	normalized, err := orderservice.NormalizeBatchIDs(ids)
	if err != nil {
		orderWriteFail(c, err)
		return nil, false
	}
	return normalized, true
}

// orderBulkFormIDs 从表单读 ids；完全没有这个键时返回 nil。
func orderBulkFormIDs(c *gin.Context) []string {
	if c.Request == nil {
		return nil
	}
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		if perr := c.Request.ParseForm(); perr != nil {
			return nil
		}
	}
	vals, ok := c.Request.PostForm["ids"]
	if !ok {
		return nil
	}
	return orderdto.OrderBulkIDs(vals)
}

// orderLogWriteError 记录写失败的内部原因，对外只给声明词条。
func orderLogWriteError(c *gin.Context, err error, message string) {
	logger.Scene(orderErrScene).With("user_id", c.GetInt64("user_id")).Error(err, message)
}

// orderFacingFallback 取一条业务错误按请求语言取词后的兜底文案；非业务错误统一给内部错误。
func orderFacingFallback(c *gin.Context, err error) string {
	if key := orderFacingText(err.Error()); key != "" {
		if text := response.TranslateMessage(c, key); text != key {
			return text
		}
	}
	return response.TranslateMessage(c, orderenums.ErrInternal)
}

// ------------------------------------------------------------ 批量写

// orderBulkWrite 是订单批量写端点的标准入口（绑定/校验/失败出口由 pkg/view 收敛）。
var orderBulkWrite = pageview.OnScene(orderErrScene).
	WithBindError(facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest))

// orderStatusBulk 是勾选多张订单的批量流转。
func (h *Handle) orderStatusBulk(c *gin.Context) {
	orderBulkWrite.RunFormErr[orderdto.OrderStatusForm](c,
		func(ctx context.Context, form *orderdto.OrderStatusForm) error {
			return h.changeStatusBatch(c, ctx, form)
		},
		func(c *gin.Context) { pageview.Success(c) })
}

// changeStatusBatch 是批量流转的投影与调用；失败已写出响应，返回 ErrHandled 阻止二次出口。
func (h *Handle) changeStatusBatch(c *gin.Context, ctx context.Context, form *orderdto.OrderStatusForm) error {
	ids, ok := orderNormalizeBulkIDs(c, form.OrderIDs)
	if !ok {
		return response.ErrHandled
	}
	reqs, ok := orderStatusBulkReqs(c, form, ids)
	if !ok {
		return response.ErrHandled
	}
	if err := h.svc.ChangeStatusBatch(ctx, reqs); err != nil {
		return orderBulkRejected(c, err, "批量流转订单失败", ids[0])
	}
	return nil
}

func orderStatusBulkReqs(c *gin.Context, form *orderdto.OrderStatusForm,
	ids []string) ([]*orderdto.ChangeStatusReq, bool) {
	to := strings.TrimSpace(form.ToStatus)
	if to == "" {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return nil, false
	}
	operatorID, operatorName := operatorFromContext(c)
	return orderChangeStatusReqs(ids, to, form.Remark, operatorID, operatorName), true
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

// orderCancelBulk 是勾选多张订单的批量取消：备注即取消原因。
func (h *Handle) orderCancelBulk(c *gin.Context) {
	orderBulkWrite.RunFormErr[orderdto.OrderCancelForm](c,
		func(ctx context.Context, form *orderdto.OrderCancelForm) error {
			return h.cancelOrderBatch(c, ctx, form)
		},
		func(c *gin.Context) { pageview.Success(c) })
}

func (h *Handle) cancelOrderBatch(c *gin.Context, ctx context.Context, form *orderdto.OrderCancelForm) error {
	ids, ok := orderNormalizeBulkIDs(c, form.OrderIDs)
	if !ok {
		return response.ErrHandled
	}
	reqs, ok := orderCancelBulkReqs(c, form, ids)
	if !ok {
		return response.ErrHandled
	}
	if err := h.svc.CancelOrderBatch(ctx, reqs); err != nil {
		return orderBulkRejected(c, err, "批量取消订单失败", ids[0])
	}
	return nil
}

func orderCancelBulkReqs(c *gin.Context, form *orderdto.OrderCancelForm,
	ids []string) ([]*orderdto.CancelOrderReq, bool) {
	// 批量取消的备注框就叫 remark；单条取消叫 reason。两者都接受，优先 remark。
	reason := strings.TrimSpace(form.Remark)
	if reason == "" {
		reason = strings.TrimSpace(form.Reason)
	}
	if reason == "" {
		orderWriteBadInput(c, orderenums.BulkCancelReasonRequired)
		return nil, false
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
	return reqs, true
}
