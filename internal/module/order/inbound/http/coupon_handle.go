package orderhttp

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// CouponListPageTemplate 是优惠码列表页模板。
const CouponListPageTemplate = "admin/order/coupons.html"

// CouponEditFormTemplate 是优惠码编辑表单片段模板。
const CouponEditFormTemplate = "admin/order/coupon_edit_form.html"

// CouponListPageResp 是优惠码列表页的渲染数据。
type CouponListPageResp struct {
	Title           string `view:"title"`
	Menu            string `view:"menu"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Coupons []*orderdto.CouponResp
	Total   int64

	Expanded        *orderdto.CouponResp
	Redemptions     []*orderdto.CouponRedemptionResp
	RedemptionTotal int64
	RedemptionLimit int

	StatusValues      []string
	StateLabels       map[string]StatusLabelFact
	FilterStatus      string
	FilterStatusValid bool
	FilterKeyword     string

	LoadErr string

	ListQuery string

	Page  int
	Limit int

	Pagination pagination.Page
}

// CouponEditFormView 是优惠码编辑表单片段的渲染数据。
type CouponEditFormView struct {
	Coupon    *orderdto.CouponResp
	ListQuery string
}

type couponPageHandle struct {
	orders   ordercontract.OrderService
	projects projectcontract.ProjectService
}

// NewCouponPageHandle 构造优惠码页面控制器。
func NewCouponPageHandle(orders ordercontract.OrderService, projects projectcontract.ProjectService) *couponPageHandle {
	return &couponPageHandle{orders: orders, projects: projects}
}

type couponFilter struct {
	Status string

	Keyword string

	CouponID uint64
}

const couponRedemptionPageSize = 50

var couponStatusFilterValues = []string{
	orderenums.CouponStateEnabled,
	orderenums.CouponStateDisabled,
	orderenums.CouponStateExpired,
	orderenums.CouponStateExhausted,
}

// couponStateLabelFacts 把优惠券显示状态的词条 key 交给模板按请求语言取词。
func couponStateLabelFacts() map[string]StatusLabelFact {
	out := make(map[string]StatusLabelFact, len(couponStateLabelValues))
	for _, v := range couponStateLabelValues {
		key, fallback := orderenums.CouponStateLabel(v)
		out[v] = StatusLabelFact{Key: key, Fallback: fallback}
	}
	return out
}

var couponStateLabelValues = []string{
	orderenums.CouponStateEnabled,
	orderenums.CouponStateDisabled,
	orderenums.CouponStateExpired,
	orderenums.CouponStateNotStarted,
	orderenums.CouponStateExhausted,
}

// CouponsPage 渲染优惠码列表页。
func (h *couponPageHandle) CouponsPage(c *gin.Context) {
	ctx := c.Request.Context()
	query, err := binding.ParseQuery[orderdto.CouponPageQuery](c)
	if err != nil {
		response.ParamError(c)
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
		selected = strings.TrimSpace(query.Project)
		if selected == "" && len(projects) > 0 {
			selected = projects[0].ID
		}
	}

	page, limit := orderPageWindow(query.Page, query.Limit, query.Offset)
	filter := couponFilter{
		Status:   strings.TrimSpace(query.Status),
		Keyword:  strings.TrimSpace(query.Keyword),
		CouponID: orderQueryID(query.CouponID),
	}

	filterStatusValue, filterStatusValid := couponFilterStatusValue(filter.Status)

	var coupons []*orderdto.CouponResp
	var total int64
	if selected != "" {
		list, lerr := h.orders.ListCoupons(ctx, &orderdto.CouponListReq{
			ProjectID: selected,
			Keyword:   filter.Keyword,
			Status:    filter.Status,
			Offset:    pagination.PageOffset(page, limit),
			Limit:     limit,
		})
		if lerr != nil {
			loadErrText = firstNonEmpty(loadErrText, couponFacingError(c, lerr))
		} else {
			coupons, total = list.List, list.Total
		}
	}

	var expanded *orderdto.CouponResp
	var redemptions []*orderdto.CouponRedemptionResp
	var redemptionTotal int64
	if selected != "" && filter.CouponID > 0 {
		cp, gerr := h.orders.GetCoupon(ctx, filter.CouponID)
		switch {
		case gerr != nil:
			loadErrText = firstNonEmpty(loadErrText, couponFacingError(c, gerr))
		case cp == nil || cp.ProjectID != selected:
			loadErrText = firstNonEmpty(loadErrText, response.MsgText(c, couponForeignLabel))
		default:
			expanded = cp
			rl, rerr := h.orders.ListCouponRedemptions(ctx, &orderdto.CouponRedemptionListReq{
				ProjectID: selected,
				CouponID:  filter.CouponID,
				Offset:    0,
				Limit:     couponRedemptionPageSize,
			})
			if rerr != nil {
				loadErrText = firstNonEmpty(loadErrText, couponFacingError(c, rerr))
			} else {
				redemptions, redemptionTotal = rl.List, rl.Total
			}
		}
	}

	view := &CouponListPageResp{
		Title: orderenums.CouponsHeading,
		Menu:  "coupons",

		Projects:        projects,
		SelectedProject: selected,
		Coupons:         coupons,
		Total:           total,
		Expanded:        expanded,
		Redemptions:     redemptions,
		RedemptionTotal: redemptionTotal,
		RedemptionLimit: couponRedemptionPageSize,

		StatusValues:      couponStatusFilterValues,
		StateLabels:       couponStateLabelFacts(),
		FilterStatus:      filterStatusValue,
		FilterStatusValid: filterStatusValid,
		FilterKeyword:     filter.Keyword,

		LoadErr: loadErrText,

		ListQuery: couponListQuery(selected, filter, page, limit),
		Page:      page,
		Limit:     limit,
	}

	view.Pagination = pagination.Page{
		Total: total, Page: page, Limit: limit,
		Base: backpath.WithParams("/admin/coupons", map[string]string{
			"project": selected, "status": filter.Status, "keyword": filter.Keyword,
		}),
	}
	pageview.RenderPage(c, CouponListPageTemplate, view)
}

// CouponEditForm 渲染优惠码编辑表单片段。
func (h *couponPageHandle) CouponEditForm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	query, err := binding.ParseQuery[orderdto.CouponEditFormQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	rawID := query.ID
	id := orderQueryID(rawID)
	projectID := strings.TrimSpace(query.Project)
	if id == 0 || strconv.FormatUint(id, 10) != rawID || projectID == "" {
		// 页面 GET 失败也要交 JSON 体：空 body 的 400 会让前端拿不到 message。
		response.ParamError(c)
		return
	}
	ctx := c.Request.Context()
	exists, err := h.projects.Exists(ctx, projectID)
	if err != nil {
		response.InternalErrorForPage(c, "coupon-edit-form", err)
		return
	}
	if !exists {
		response.ErrorWithMessage(c, http.StatusNotFound, orderenums.ErrCouponNotFound)
		return
	}
	cp, err := h.orders.GetCoupon(ctx, id)
	if err != nil {
		// service 交的是 facing 错误（Error() 返回裸 key），匹配走 errors.Is；
		// 拿 err.Error() 和 key 做字符串比较会在包装或换文案时静默失效。
		if errors.Is(err, orderenums.Err(orderenums.ErrCouponNotFound)) {
			response.ErrorWithMessage(c, http.StatusNotFound, orderenums.ErrCouponNotFound)
			return
		}
		response.InternalErrorForPage(c, "coupon-edit-form", err)
		return
	}
	if cp == nil || cp.ID != id || cp.ProjectID != projectID {
		response.ErrorWithMessage(c, http.StatusNotFound, orderenums.ErrCouponNotFound)
		return
	}

	pageview.RenderFragment(c, CouponEditFormTemplate, CouponEditFormView{
		Coupon:    cp,
		ListQuery: couponListQuery(projectID, couponFilter{Status: query.Status, Keyword: query.Keyword}, 0, 0),
	})
}

func couponListQuery(projectID string, filter couponFilter, page, limit int) string {
	q := url.Values{}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			q.Set(key, value)
		}
	}
	set("project", projectID)
	set("status", filter.Status)
	set("keyword", filter.Keyword)
	if filter.CouponID > 0 {
		set("couponId", strconv.FormatUint(filter.CouponID, 10))
	}
	if page > 0 {
		set("page", strconv.Itoa(page))
	}
	if limit > 0 {
		set("limit", strconv.Itoa(limit))
	}
	return q.Encode()
}

func couponFilterStatusValue(raw string) (value string, ok bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", false
	}
	for _, v := range couponStatusFilterValues {
		if v == s {
			return v, true
		}
	}
	return strings.TrimSpace(raw), false
}

var couponFacingExtras = []string{
	orderenums.MsgCouponCreated, orderenums.MsgCouponUpdated, orderenums.MsgCouponDeleted,
	orderenums.ErrCouponCodeTaken, orderenums.ErrCouponTypeInvalid, orderenums.ErrCouponValueInvalid,
	orderenums.ErrCouponWindowInvalid, orderenums.ErrCouponInUse,
	couponIDInvalidLabel.Fallback, couponForeignLabel.Fallback,
}

var (
	couponIDInvalidLabel = facing.Msg{Key: orderenums.CouponFormInvalidID, Fallback: "优惠码编号不合法，请回到列表页重新操作。"}

	couponForeignLabel = facing.Msg{Key: orderenums.CouponFormForeignProject, Fallback: "这张优惠码不属于当前选中的站点工程，请切回它所属的工程再操作。"}
)

func couponFacingText(raw string) string {
	msg := strings.TrimSpace(raw)
	if msg == "" {
		return ""
	}
	if hit := orderFacingText(msg); hit != "" {
		return hit
	}
	for _, allowed := range couponFacingExtras {
		if msg == allowed {
			return msg
		}
	}
	return ""
}

func couponFacingError(c *gin.Context, err error) string {
	if err == nil {
		return ""
	}
	if key := couponFacingText(err.Error()); key != "" {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: key})
	}
	logger.Scene("order-coupon").With("path", c.Request.URL.Path).Error(err, "优惠码写操作失败")
	return response.InternalText(c)
}

func couponEcho(c *gin.Context) url.Values {
	if c == nil || c.Request == nil {
		return url.Values{}
	}
	_ = c.Request.ParseMultipartForm(couponEchoMemory)
	if c.Request.PostForm == nil {
		return url.Values{}
	}
	return c.Request.PostForm
}

const couponEchoMemory = 32 << 20

// ------------------------------------------------------------ 优惠码数据接口

// ListCoupons 列出优惠码（JSON 数据出口）。
func (h *Handle) ListCoupons(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.CouponListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.ListCoupons(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// GetCoupon 取一条优惠码（JSON 数据出口）。
func (h *Handle) GetCoupon(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.CouponGetQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	id := orderQueryID(query.CouponID)
	if id == 0 {
		response.ErrorWithMessage(c, http.StatusBadRequest, orderenums.ErrInvalidParam)
		return
	}
	res, err := h.svc.GetCoupon(c.Request.Context(), id)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// CreateCoupon 新建优惠码（HTML 片段出口）。
func (h *Handle) CreateCoupon(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CouponSaveReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req.StartsAt = couponTimeInputValue(req.StartsAt)
	req.EndsAt = couponTimeInputValue(req.EndsAt)
	applyCouponOperator(c, req)
	if _, err := h.svc.CreateCoupon(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteResultNav(c, "ordCpCreated", couponBackURL(c, req.ProjectID))
}

// UpdateCoupon 更新优惠码或批量启停（HTML 片段出口）。
func (h *Handle) UpdateCoupon(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		h.couponToggleBulk(c)
		return
	}
	req, err := binding.ParseForm[orderdto.CouponSaveReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if req.ID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req.StartsAt = couponTimeInputValue(req.StartsAt)
	req.EndsAt = couponTimeInputValue(req.EndsAt)
	applyCouponOperator(c, req)
	if _, err := h.svc.UpdateCoupon(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteResultNav(c, "ordCpUpdated", couponBackURL(c, req.ProjectID))
}

// DeleteCoupon 删除优惠码或批量删除（HTML 片段出口）。
func (h *Handle) DeleteCoupon(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		h.couponDeleteBulk(c)
		return
	}
	form, err := binding.ParseForm[orderdto.CouponDeleteForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if form.ID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if err := h.svc.DeleteCoupon(c.Request.Context(), form.ID); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordCpDeleted")
}

// ValidateCoupon 校验优惠码（JSON 数据出口）。
func (h *Handle) ValidateCoupon(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.CouponValidateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.ValidateCoupon(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// ListCouponRedemptions 列出优惠码使用记录（JSON 数据出口）。
func (h *Handle) ListCouponRedemptions(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.CouponRedemptionListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.ListCouponRedemptions(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// AuditCouponCounts 审计优惠码计数（JSON 数据出口）。
func (h *Handle) AuditCouponCounts(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.CouponCountAuditReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.AuditCouponCounts(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

func applyCouponOperator(c *gin.Context, req *orderdto.CouponSaveReq) {
	id, name := operatorFromContext(c)
	req.OperatorID = id
	req.OperatorName = name
}

// couponTimeInputValue 把浏览器 datetime-local 的值规整成数据库接受的时刻串。
func couponTimeInputValue(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02 15:04:05")
		}
	}
	return s
}

// couponBackURL 是优惠码写成功后回到列表的地址：保留当前筛选上下文。
// 查询参数经 binding.ParseQuery 读取（键名在 DTO 的 form tag 里），不手工读查询串。
func couponBackURL(c *gin.Context, projectID string) string {
	filter := couponFilter{}
	if q, err := binding.ParseQuery[orderdto.CouponListReq](c); err == nil {
		filter.Status, filter.Keyword = q.Status, q.Keyword
	} else {
		response.ParamError(c)
	}
	return "/admin/coupons?" + couponListQuery(projectID, filter, 0, 0)
}

// couponDeleteBulk 是勾选多张优惠码的批量删除：表单原样交给 service 一次调用，
// 整批同一事务；失败只回一句公共文案，逐条原因走 BlockedItems 的数据出口。
func (h *Handle) couponDeleteBulk(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[orderdto.CouponBulkDeleteReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.DeleteCoupons(c.Request.Context(), form); err != nil {
		orderWriteFailure(c, err, "批量删除优惠码失败")
		return
	}
	// 普通写成功只回公共一句：批量要么全成、要么全败，不展示逐条回执。
	pageview.Success(c)
}

// couponToggleBulk 是勾选多张优惠码的批量启停：一次调用只改 status，
// 不整行覆盖名称、门槛、时间窗等其它字段。
func (h *Handle) couponToggleBulk(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[orderdto.CouponBulkStatusForm](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	req, ok := couponToggleReq(c, form)
	if !ok {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.SetCouponsStatus(c.Request.Context(), req); err != nil {
		orderWriteFailure(c, err, "批量启停优惠码失败")
		return
	}
	pageview.Success(c)
}

// couponToggleReq 把表单投影成 service 入参：目标状态只接受 "0"/"1"，
// 操作人只从会话取。
func couponToggleReq(c *gin.Context, form *orderdto.CouponBulkStatusForm) (*orderdto.CouponBulkStatusReq, bool) {
	target, ok := couponToggleTarget(form.Status)
	if !ok {
		return nil, false
	}
	operatorID, _ := operatorFromContext(c)
	return &orderdto.CouponBulkStatusReq{
		IDs:        form.IDs,
		ProjectID:  form.ProjectID,
		Status:     target,
		OperatorID: operatorID,
	}, true
}

// couponToggleTarget 只接受 "0" / "1"：表单取值是字符串，语义是启停。
func couponToggleTarget(raw string) (int, bool) {
	switch strings.TrimSpace(raw) {
	case "0":
		return 0, true
	case "1":
		return 1, true
	default:
		return 0, false
	}
}
