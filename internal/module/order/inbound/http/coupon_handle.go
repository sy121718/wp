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
	"go_wp/pkg/assignment"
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

// CouponFormPageTemplate 是优惠码新建 / 编辑独立页模板。
const CouponFormPageTemplate = "admin/order/coupon_form.html"

type couponPageHandle struct {
	orders   ordercontract.OrderService
	projects projectcontract.ProjectService

	assignments *assignment.Store
	assignables assignment.Directory
}

// NewCouponPageHandle 构造优惠码页面控制器。
func NewCouponPageHandle(orders ordercontract.OrderService, projects projectcontract.ProjectService) *couponPageHandle {
	return &couponPageHandle{orders: orders, projects: projects}
}

const couponRedemptionPageSize = 50

var couponStatusFilterValues = []string{
	orderenums.CouponStateEnabled,
	orderenums.CouponStateDisabled,
	orderenums.CouponStateExpired,
	orderenums.CouponStateExhausted,
}

// couponStateLabelFacts 把优惠券显示状态的词条 key 交给模板按请求语言取词。
func couponStateLabelFacts() map[string]orderdto.StatusLabelFact {
	out := make(map[string]orderdto.StatusLabelFact, len(couponStateLabelValues))
	for _, v := range couponStateLabelValues {
		key, fallback := orderenums.CouponStateLabel(v)
		out[v] = orderdto.StatusLabelFact{Key: key, Fallback: fallback}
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
	h.couponsPage(c, false)
}

// MyCouponsPage 渲染分配给我的优惠码。
func (h *couponPageHandle) MyCouponsPage(c *gin.Context) {
	h.couponsPage(c, true)
}

func (h *couponPageHandle) couponsPage(c *gin.Context, mineOnly bool) {
	ctx := c.Request.Context()
	query, err := binding.ParseQuery[orderdto.CouponPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	// 旧链接把 couponId 挂在列表上：引导到独立核销详情页。
	if couponID := orderQueryID(query.CouponID); couponID != 0 {
		if projectID := strings.TrimSpace(query.Project); projectID != "" {
			c.Redirect(http.StatusFound, couponDetailHref(projectID, orderdto.CouponPageFilter{
				Status: strings.TrimSpace(query.Status), Keyword: strings.TrimSpace(query.Keyword),
			}, couponID))
			return
		}
		c.Redirect(http.StatusFound, "/admin/coupons")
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
	filter := orderdto.CouponPageFilter{
		Status:  strings.TrimSpace(query.Status),
		Keyword: strings.TrimSpace(query.Keyword),
	}

	filterStatusValue, filterStatusValid := couponFilterStatusValue(filter.Status)

	var ids []uint64
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myCouponIDs(c)
		if idsErr != nil {
			loadErrText = firstNonEmpty(loadErrText, couponFacingError(c, idsErr))
			ids = []uint64{}
		}
	}
	var coupons []*orderdto.CouponResp
	var total int64
	if selected != "" {
		list, lerr := h.orders.ListCoupons(ctx, &orderdto.CouponListReq{
			ProjectID: selected,
			Keyword:   filter.Keyword,
			Status:    filter.Status,
			IDs:       ids,
			Offset:    pagination.PageOffset(page, limit),
			Limit:     limit,
		})
		if lerr != nil {
			loadErrText = firstNonEmpty(loadErrText, couponFacingError(c, lerr))
		} else {
			coupons, total = list.List, list.Total
		}
	}

	view := &orderdto.CouponListPageResp{
		Title: orderenums.CouponsHeading,

		Projects:        projects,
		SelectedProject: selected,
		Coupons:         coupons,
		Total:           total,

		StatusValues:      couponStatusFilterValues,
		StateLabels:       couponStateLabelFacts(),
		FilterStatus:      filterStatusValue,
		FilterStatusValid: filterStatusValid,
		FilterKeyword:     filter.Keyword,

		MineOnly: mineOnly,
		BasePath: couponBasePath(mineOnly),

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
// CouponNewPage 渲染优惠码新建页。
func (h *couponPageHandle) CouponNewPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	query, err := binding.ParseQuery[orderdto.CouponFormPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	projectID := strings.TrimSpace(query.Project)
	if projectID == "" {
		c.Redirect(http.StatusFound, "/admin/coupons")
		return
	}
	if !h.couponFormProjectOK(c, projectID) {
		return
	}
	pageview.RenderPage(c, CouponFormPageTemplate, &orderdto.CouponFormPageResp{
		SelectedProject: projectID,
		CancelHref:      couponCancelHref(projectID, query.Status, query.Keyword),
	})
}

// CouponEditPage 渲染优惠码编辑页。
func (h *couponPageHandle) CouponEditPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	query, err := binding.ParseQuery[orderdto.CouponEditFormQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	rawID := query.ID
	id := orderQueryID(rawID)
	projectID := strings.TrimSpace(query.Project)
	if id == 0 || strconv.FormatUint(id, 10) != rawID || projectID == "" {
		// 页面 GET 失败也要交 JSON 体：空 body 的 400 会让前端拿不到 message。
		pageview.FailParam(c, "order")
		return
	}
	if !h.couponFormProjectOK(c, projectID) {
		return
	}
	ctx := c.Request.Context()
	cp, err := h.orders.GetCoupon(ctx, id)
	if err != nil {
		// service 交的是 facing 错误（Error() 返回裸 key），匹配走 errors.Is；
		// 拿 err.Error() 和 key 做字符串比较会在包装或换文案时静默失效。
		if errors.Is(err, orderenums.Err(orderenums.ErrCouponNotFound)) {
			pageview.FailStatus(c, http.StatusNotFound, "order", facing.New(orderenums.ErrCouponNotFound))
			return
		}
		response.InternalErrorForPage(c, "coupon-form", err)
		return
	}
	if cp == nil || cp.ID != id || cp.ProjectID != projectID {
		pageview.FailStatus(c, http.StatusNotFound, "order", facing.New(orderenums.ErrCouponNotFound))
		return
	}

	pageview.RenderPage(c, CouponFormPageTemplate, &orderdto.CouponFormPageResp{
		Coupon:          cp,
		HasCoupon:       true,
		SelectedProject: projectID,
		CancelHref:      couponCancelHref(projectID, query.Status, query.Keyword),
	})
}

func (h *couponPageHandle) couponFormProjectOK(c *gin.Context, projectID string) bool {
	exists, err := h.projects.Exists(c.Request.Context(), projectID)
	if err != nil {
		response.InternalErrorForPage(c, "coupon-form", err)
		return false
	}
	if !exists {
		pageview.FailStatus(c, http.StatusNotFound, "order", facing.New(orderenums.ErrCouponNotFound))
		return false
	}
	return true
}

func couponCancelHref(projectID, status, keyword string) string {
	return "/admin/coupons?" + couponListQuery(projectID, orderdto.CouponPageFilter{Status: status, Keyword: keyword}, 0, 0)
}

func couponListQuery(projectID string, filter orderdto.CouponPageFilter, page, limit int) string {
	q := url.Values{}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			q.Set(key, value)
		}
	}
	set("project", projectID)
	set("status", filter.Status)
	set("keyword", filter.Keyword)
	if page > 0 {
		set("page", strconv.Itoa(page))
	}
	if limit > 0 {
		set("limit", strconv.Itoa(limit))
	}
	return q.Encode()
}

// CouponDetailPageTemplate 是优惠码核销记录独立页模板。
const CouponDetailPageTemplate = "admin/order/coupon_detail.html"

// CouponDetailPage 渲染优惠码详情：券面事实 + 最近核销记录。
func (h *couponPageHandle) CouponDetailPage(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.CouponDetailPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	projectID := strings.TrimSpace(query.Project)
	couponID := orderQueryID(query.ID)
	if projectID == "" || couponID == 0 {
		c.Redirect(http.StatusFound, "/admin/coupons")
		return
	}
	ctx := c.Request.Context()
	filter := orderdto.CouponPageFilter{
		Status:  strings.TrimSpace(query.Status),
		Keyword: strings.TrimSpace(query.Keyword),
	}
	listQuery := couponListQuery(projectID, filter, 0, 0)

	view := &orderdto.CouponDetailPageResp{
		Title:           orderenums.CouponsHeading,
		SelectedProject: projectID,
		StateLabels:     couponStateLabelFacts(),
		RedemptionLimit: couponRedemptionPageSize,
		ListQuery:       listQuery,
		ListHref:        couponListHref(listQuery),
	}

	cp, gerr := h.orders.GetCoupon(ctx, couponID)
	switch {
	case gerr != nil:
		view.LoadErr = couponFacingError(c, gerr)
	case cp == nil || cp.ProjectID != projectID:
		view.LoadErr = response.MsgText(c, couponForeignLabel)
	default:
		view.Coupon = cp
		rl, rerr := h.orders.ListCouponRedemptions(ctx, &orderdto.CouponRedemptionListReq{
			ProjectID: projectID,
			CouponID:  couponID,
			Offset:    0,
			Limit:     couponRedemptionPageSize,
		})
		if rerr != nil {
			view.LoadErr = couponFacingError(c, rerr)
		} else {
			view.Redemptions, view.RedemptionTotal = rl.List, rl.Total
		}
	}

	pageview.RenderPage(c, CouponDetailPageTemplate, view)
}

func couponListHref(listQuery string) string {
	if listQuery == "" {
		return "/admin/coupons"
	}
	return "/admin/coupons?" + listQuery
}

func couponDetailHref(projectID string, filter orderdto.CouponPageFilter, couponID uint64) string {
	href := "/admin/coupons/detail?" + couponListQuery(projectID, filter, 0, 0)
	return href + "&id=" + strconv.FormatUint(couponID, 10)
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
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.ListCoupons(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// GetCoupon 取一条优惠码（JSON 数据出口）。
func (h *Handle) GetCoupon(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.CouponGetQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	id := orderQueryID(query.CouponID)
	if id == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "order", facing.New(orderenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.GetCoupon(c.Request.Context(), id)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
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
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.ValidateCoupon(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// ListCouponRedemptions 列出优惠码使用记录（JSON 数据出口）。
func (h *Handle) ListCouponRedemptions(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.CouponRedemptionListReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.ListCouponRedemptions(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// AuditCouponCounts 审计优惠码计数（JSON 数据出口）。
func (h *Handle) AuditCouponCounts(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.CouponCountAuditReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.AuditCouponCounts(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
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
	filter := orderdto.CouponPageFilter{}
	if q, err := binding.ParseQuery[orderdto.CouponListReq](c); err == nil {
		filter.Status, filter.Keyword = q.Status, q.Keyword
	} else {
		pageview.FailParam(c, "order")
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
