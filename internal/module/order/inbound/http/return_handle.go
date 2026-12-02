package orderhttp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// ReturnListPageTemplate 是退货列表页模板。
const ReturnListPageTemplate = "admin/order/returns.html"

type returnPageHandle struct {
	orders     ordercontract.OrderService
	projects   projectcontract.ProjectLister
	warehouses ordercontract.ReturnWarehouseSource
	dict       sysconfigcontract.DictReader
}

// NewReturnPageHandle 构造退货页面控制器。
func NewReturnPageHandle(orders ordercontract.OrderService, projects projectcontract.ProjectLister,
	warehouses ordercontract.ReturnWarehouseSource, dict sysconfigcontract.DictReader) *returnPageHandle {
	return &returnPageHandle{orders: orders, projects: projects, warehouses: warehouses, dict: dict}
}

var returnStatusValues = []string{
	"", "requested", "approved", "received", "completed", "rejected", "cancelled",
}

func statusLabelFacts(values []string, resolve func(string) (string, string)) map[string]orderdto.StatusLabelFact {
	facts := make(map[string]orderdto.StatusLabelFact, len(values))
	for _, value := range values {
		key, fallback := resolve(value)
		facts[value] = orderdto.StatusLabelFact{Key: key, Fallback: fallback}
	}
	return facts
}

// ReturnsPage 渲染退货列表页。
func (h *returnPageHandle) ReturnsPage(c *gin.Context) {
	ctx := c.Request.Context()
	query, err := binding.ParseQuery[orderdto.ReturnPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	// 旧链接把 returnId 挂在列表上：引导到独立详情页，列表本身不再加载详情。
	if returnID := orderQueryID(query.ReturnID); returnID != 0 {
		if projectID := strings.TrimSpace(query.Project); projectID != "" {
			c.Redirect(http.StatusFound, returnDetailHref(projectID, returnFilterOf(query), returnID))
			return
		}
		c.Redirect(http.StatusFound, "/admin/returns")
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
	filter := orderdto.ReturnPageFilter{
		Status:  strings.TrimSpace(query.Status),
		Keyword: strings.TrimSpace(query.Keyword),
		OrderID: orderQueryID(query.OrderID),
	}

	returns, counts, total, page, limit, loadErrText := h.loadReturnsPageData(
		ctx, c, selected, filter, page, limit, loadErrText)

	view := &orderdto.ReturnListPageResp{
		Title:           orderenums.ReturnsHeading,
		Projects:        projects,
		SelectedProject: selected,

		Returns: returns,
		Counts:  counts,
		Total:   total,

		CountsAll: countsAll(counts),

		StatusTabs:         returnStatusTabs(),
		FilterStatus:       filter.Status,
		ReturnStatusLabels: returnStatusPageFacts(returnStatusValues, filter.Status, returns, nil),
		OrderStatusLabels:  orderStatusPageFacts(orderStatusValues, nil),
		FilterKeyword:      filter.Keyword,
		FilterOrderID:      filter.OrderID,

		LoadErr: loadErrText,

		ListQuery: returnListQuery(selected, filter, page, limit),

		CountryLabel: countryLabelFunc(c, h.dict),
		Page:         page,
		Limit:        limit,
	}

	view.Pagination = pagination.Page{
		Total: total, Page: page, Limit: limit,
		Base: backpath.WithParams("/admin/returns", map[string]string{
			"project": selected, "status": filter.Status, "keyword": filter.Keyword,
		}),
	}
	pageview.RenderPage(c, ReturnListPageTemplate, view)
}

func (h *returnPageHandle) loadReturnsPageData(ctx context.Context, c *gin.Context, selected string,
	filter orderdto.ReturnPageFilter, page, limit int, loadErrText string) (
	returns []*orderdto.ReturnResp, counts map[string]int64, total int64, curPage, curLimit int, errText string) {
	counts = countsFilled(nil, returnStatusValues)
	curPage, curLimit, errText = page, limit, loadErrText
	if selected == "" {
		return nil, counts, 0, curPage, curLimit, errText
	}
	list, lerr := h.orders.ListReturns(ctx, &orderdto.ReturnListReq{
		ProjectID: selected,
		Status:    filter.Status,
		Keyword:   filter.Keyword,
		OrderID:   filter.OrderID,
		Page:      page,
		Limit:     limit,
	})
	if lerr != nil {
		return nil, counts, 0, curPage, curLimit, firstNonEmpty(errText, orderFacingError(c, lerr))
	}
	if list.Page > 0 {
		curPage = list.Page
	}
	if list.Limit > 0 {
		curLimit = list.Limit
	}
	return list.List, countsFilled(list.Counts, returnStatusValues), list.Total, curPage, curLimit, errText
}

func returnFilterOf(query *orderdto.ReturnPageQuery) orderdto.ReturnPageFilter {
	return orderdto.ReturnPageFilter{
		Status:  strings.TrimSpace(query.Status),
		Keyword: strings.TrimSpace(query.Keyword),
		OrderID: orderQueryID(query.OrderID),
	}
}

func returnListQuery(projectID string, filter orderdto.ReturnPageFilter, page, limit int) string {
	q := url.Values{}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			q.Set(key, value)
		}
	}
	set("project", projectID)
	set("keyword", filter.Keyword)
	set("status", filter.Status)
	if filter.OrderID > 0 {
		set("orderId", strconv.FormatUint(filter.OrderID, 10))
	}
	if page > 0 {
		set("page", strconv.Itoa(page))
	}
	if limit > 0 {
		set("limit", strconv.Itoa(limit))
	}
	return q.Encode()
}

func returnStatusText(tr translate, status string) string {
	key, fallback := orderenums.ReturnStatusLabel(status)
	return orderLabelOf(tr, orderLabel{key, fallback})
}

func returnStatusPageFacts(values []string, filterStatus string, returns []*orderdto.ReturnResp, detail *orderdto.ReturnDetailResp) map[string]orderdto.StatusLabelFact {
	statuses := append([]string(nil), values...)
	statuses = append(statuses, filterStatus)
	for _, item := range returns {
		if item != nil {
			statuses = append(statuses, item.Status)
		}
	}
	if detail != nil {
		if detail.Return != nil {
			statuses = append(statuses, detail.Return.Status)
		}
	}
	return statusLabelFacts(statuses, orderenums.ReturnStatusLabel)
}

func orderStatusPageFacts(values []string, detail *orderdto.ReturnDetailResp) map[string]orderdto.StatusLabelFact {
	statuses := append([]string(nil), values...)
	if detail != nil && detail.Order != nil {
		statuses = append(statuses, detail.Order.Status)
	}
	return statusLabelFacts(statuses, orderenums.OrderStatusLabel)
}

func countsAll(counts map[string]int64) int64 {
	var all int64
	for _, v := range counts {
		all += v
	}
	return all
}

func orderStatusLabelFunc(c *gin.Context) func(string) string {
	tr := orderTr(c)
	return func(status string) string {
		key, fallback := orderenums.OrderStatusLabel(status)
		return tr(key, fallback)
	}
}

func (h *returnPageHandle) enabledWarehouses(ctx context.Context, projectID string) []ordercontract.ReturnWarehouse {
	if h.warehouses == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	list, err := h.warehouses.ListReturnWarehouses(ctx, projectID)
	if err != nil {
		return nil
	}
	out := make([]ordercontract.ReturnWarehouse, 0, len(list))
	for _, w := range list {
		if strings.TrimSpace(w.ID) == "" {
			continue
		}
		if w.Status != "" && w.Status != "enabled" {
			continue
		}
		out = append(out, w)
	}
	return out
}

var returnFacingExtras = []string{
	orderenums.MsgReturnApproved, orderenums.MsgReturnRejected, orderenums.MsgReturnReceived,
	orderenums.ErrReturnRejectReasonRequired, orderenums.ErrReturnNotReviewable, orderenums.ErrReturnNotReceivable,
	orderenums.ErrReturnNotFound,
}

func returnFacingError(c *gin.Context, err error) string {
	if err == nil {
		return ""
	}
	if key := returnFacingText(err.Error()); key != "" {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: key})
	}
	logger.Scene("order-return").With("path", c.Request.URL.Path).Error(err, "退货页读取失败")
	return response.InternalText(c)
}

func returnFacingText(raw string) string {
	msg := strings.TrimSpace(raw)
	if msg == "" {
		return ""
	}
	if hit := orderFacingText(msg); hit != "" {
		return hit
	}
	for _, allowed := range returnFacingExtras {
		if msg == allowed {
			return msg
		}
	}
	return ""
}

func toReturnWarehouses(in []ordercontract.ReturnWarehouse) []orderdto.ReturnWarehouseResp {
	out := make([]orderdto.ReturnWarehouseResp, 0, len(in))
	for _, w := range in {
		out = append(out, orderdto.ReturnWarehouseResp{ID: w.ID, Name: w.Name, Code: w.Code, IsDefault: w.IsDefault})
	}
	return out
}

// ------------------------------------------------------------ 退货审核写端点

// ApproveReturn 通过退货申请（HTML 片段出口）。
func (h *Handle) ApproveReturn(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		h.returnBulkApprove(c)
		return
	}
	form, err := binding.ParseForm[orderdto.ReturnReviewForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.ReturnID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.ReturnReviewReq{
		ReturnID:      form.ReturnID,
		Remark:        form.Remark,
		AutoReceive:   form.AutoReceive,
		WarehouseID:   form.WarehouseID,
		TransactionID: form.TransactionID,
	}
	applyReturnOperator(c, req)
	if _, err := h.svc.ApproveReturn(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordRetApproved")
}

// RejectReturn 驳回退货申请（HTML 片段出口）。
func (h *Handle) RejectReturn(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		h.returnBulkReject(c)
		return
	}
	form, err := binding.ParseForm[orderdto.ReturnReviewForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.ReturnID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.ReturnReviewReq{ReturnID: form.ReturnID, Remark: form.Remark}
	applyReturnOperator(c, req)
	if _, err := h.svc.RejectReturn(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordRetRejected")
}

// ReceiveReturn 退货收货（HTML 片段出口）。
func (h *Handle) ReceiveReturn(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[orderdto.ReturnReceiveForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.ReturnID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req := &orderdto.ReturnReceiveReq{
		ReturnID:      form.ReturnID,
		WarehouseID:   form.WarehouseID,
		Remark:        form.Remark,
		TransactionID: form.TransactionID,
	}
	id, name := operatorFromContext(c)
	req.OperatorType = "admin"
	req.OperatorID = id
	req.OperatorName = name
	if _, err := h.svc.ReceiveReturn(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordRetReceived")
}

func applyReturnOperator(c *gin.Context, req *orderdto.ReturnReviewReq) {
	id, name := operatorFromContext(c)
	req.OperatorType = "admin"
	req.OperatorID = id
	req.OperatorName = name
}

// ListReturns 列出退货单（JSON 数据出口）。
func (h *Handle) ListReturns(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.ReturnListReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.ListReturns(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	if res != nil {
		localizeReturnLabels(c, res.List...)
	}
	response.Success(c, res)
}

// GetReturn 取一条退货单（JSON 数据出口）。
func (h *Handle) GetReturn(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.ReturnGetQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	id := orderQueryID(query.ReturnID)
	if id == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "order", facing.New(orderenums.ErrInvalidParam))
		return
	}
	res, gerr := h.svc.GetReturn(c.Request.Context(), id)
	if gerr != nil {
		if msg := orderFacingText(gerr.Error()); msg != "" {
			pageview.FailStatus(c, http.StatusBadRequest, "order", facing.New(msg))
		} else {
			pageview.FailStatus(c, http.StatusBadRequest, "order", facing.New(orderenums.ErrInternal))
		}
		return
	}
	if res != nil {
		localizeReturnLabels(c, res.Return)
	}
	response.Success(c, res)
}

// localizeReturnLabels 给退货列表/详情补状态文案。
//
// 这是数据接口（response.Success 直接把 ReturnResp 交给调用方），状态文案是
// 该字段的对外内容，因此取词走 pkg/response 的正式口，不在这里自建 i18n 闭包。
func localizeReturnLabels(c *gin.Context, resps ...*orderdto.ReturnResp) {
	for _, r := range resps {
		if r == nil {
			continue
		}
		key, fallback := orderenums.ReturnStatusLabel(r.Status)
		r.StatusLabel = response.MsgText(c, facing.Msg{Key: key, Fallback: fallback})
	}
}

// returnBulkApprove 是勾选多条退货的批量通过。
func (h *Handle) returnBulkApprove(c *gin.Context) {
	orderBulkWrite.RunFormErr[orderdto.ReturnReviewForm](c,
		func(ctx context.Context, form *orderdto.ReturnReviewForm) error {
			return h.approveReturnBatch(c, ctx, form)
		},
		func(c *gin.Context) { pageview.Success(c) })
}

func (h *Handle) approveReturnBatch(c *gin.Context, ctx context.Context, form *orderdto.ReturnReviewForm) error {
	ids, ok := orderNormalizeBulkIDs(c, form.ReturnIDs)
	if !ok {
		return response.ErrHandled
	}
	reqs, ok := returnApproveReqs(c, form, ids)
	if !ok {
		return response.ErrHandled
	}
	if err := h.svc.ApproveReturnBatch(ctx, reqs); err != nil {
		return orderBulkRejected(c, err, "批量同意退货申请失败", ids[0])
	}
	return nil
}

func returnApproveReqs(c *gin.Context, form *orderdto.ReturnReviewForm,
	ids []string) ([]*orderdto.ReturnReviewReq, bool) {
	operatorID, operatorName := operatorFromContext(c)
	return returnReviewReqs(ids, form.Remark, operatorID, operatorName), true
}

// returnBulkReject 是勾选多条退货的批量驳回：备注即驳回原因，必填。
func (h *Handle) returnBulkReject(c *gin.Context) {
	orderBulkWrite.RunFormErr[orderdto.ReturnReviewForm](c,
		func(ctx context.Context, form *orderdto.ReturnReviewForm) error {
			return h.rejectReturnBatch(c, ctx, form)
		},
		func(c *gin.Context) { pageview.Success(c) })
}

func (h *Handle) rejectReturnBatch(c *gin.Context, ctx context.Context, form *orderdto.ReturnReviewForm) error {
	ids, ok := orderNormalizeBulkIDs(c, form.ReturnIDs)
	if !ok {
		return response.ErrHandled
	}
	reqs, ok := returnRejectReqs(c, form, ids)
	if !ok {
		return response.ErrHandled
	}
	if err := h.svc.RejectReturnBatch(ctx, reqs); err != nil {
		return orderBulkRejected(c, err, "批量拒绝退货申请失败", ids[0])
	}
	return nil
}

func returnRejectReqs(c *gin.Context, form *orderdto.ReturnReviewForm,
	ids []string) ([]*orderdto.ReturnReviewReq, bool) {
	remark := strings.TrimSpace(form.Remark)
	if remark == "" {
		orderWriteBadInput(c, orderenums.BulkReturnRejectReasonRequired)
		return nil, false
	}
	operatorID, operatorName := operatorFromContext(c)
	return returnReviewReqs(ids, remark, operatorID, operatorName), true
}

func returnReviewReqs(ids []string, remark string, operatorID uint64,
	operatorName string) []*orderdto.ReturnReviewReq {
	reqs := make([]*orderdto.ReturnReviewReq, 0, len(ids))
	for _, rawID := range ids {
		id, _ := strconv.ParseUint(rawID, 10, 64)
		reqs = append(reqs, &orderdto.ReturnReviewReq{
			ReturnID:     id,
			Remark:       remark,
			OperatorType: orderOperatorTypeAdmin,
			OperatorID:   operatorID,
			OperatorName: operatorName,
		})
	}
	return reqs
}
