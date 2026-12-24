package orderhttp

import (
	"context"
	"errors"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/web"

	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CouponListPageTemplate 是优惠码列表页模板。
const CouponListPageTemplate = "admin/order/coupons.html"

// CouponFormPageTemplate 是优惠码新建 / 编辑独立页模板。
const CouponFormDrawerTemplate = "admin/order/drawers/coupon_form.html"

// CouponProjectPort 是优惠码页面所需的最小工程端口。
type CouponProjectPort interface {
	projectcontract.ProjectLister
	Exists(ctx context.Context, id string) (bool, error)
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
func (h *Handle) CouponsPage(c *web.Ctx) (web.Result, error) {
	return h.couponsPage(c, false)
}

// MyCouponsPage 渲染分配给我的优惠码。
func (h *Handle) MyCouponsPage(c *web.Ctx) (web.Result, error) {
	return h.couponsPage(c, true)
}

func (h *Handle) couponsPage(c *web.Ctx, mineOnly bool) (web.Result, error) {
	ctx := c.Request().Context()
	query, err := binding.Query[orderdto.CouponPageQuery](c)
	if err != nil {
		return nil, err
	}

	projects, loadErr := h.couponProjects.List(ctx)

	loadErrText := ""
	if loadErr != nil {
		projects = nil
		loadErrText = orderFacingError(c, loadErr)
	}

	selected := ""
	if loadErr == nil {
		selected = projectcontract.PickSelected(query.Project, projects)
	}

	page, limit := orderservice.ListPageParams(query.Page, query.Limit, query.Offset)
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
	var pg pagination.Page
	if selected != "" {
		list, lerr := h.svc.ListCoupons(ctx, &orderdto.CouponListReq{
			ProjectID: selected,
			Keyword:   filter.Keyword,
			Status:    filter.Status,
			IDs:       ids,
			Page:      page,
			Limit:     limit,
		})
		if lerr != nil {
			loadErrText = firstNonEmpty(loadErrText, couponFacingError(c, lerr))
		} else {
			coupons, pg = list.List, list.Pagination
			page, limit = pg.Page, pg.Limit
		}
	}

	view := &orderdto.CouponListPageResp{
		Title: orderenums.CouponsHeading,

		Projects:        projects,
		SelectedProject: selected,
		Coupons:         coupons,
		Total:           pg.Total,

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

	view.Pagination = pg
	return c.View(CouponListPageTemplate, view), nil
}

// CouponNewDrawer 渲染优惠码新建抽屉片段。
func (h *Handle) CouponNewDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	query, err := binding.Query[orderdto.CouponFormPageQuery](c)
	if err != nil {
		return nil, err
	}
	// 抽屉不做整页重定向：缺工程按参数事实失败，由抽屉的错误区显示。
	projectID := strings.TrimSpace(query.Project)
	if projectID == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	if err := h.checkCouponFormProject(c, projectID); err != nil {
		return nil, err
	}
	return c.Fragment(CouponFormDrawerTemplate, &orderdto.CouponFormPageResp{
		SelectedProject: projectID,
	}), nil
}

// CouponEditDrawer 渲染优惠码编辑抽屉片段。
func (h *Handle) CouponEditDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	query, err := binding.Query[orderdto.CouponEditFormQuery](c)
	if err != nil {
		return nil, err
	}
	rawID := query.ID
	id := orderQueryID(rawID)
	projectID := strings.TrimSpace(query.Project)
	if id == 0 || strconv.FormatUint(id, 10) != rawID || projectID == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	if err := h.checkCouponFormProject(c, projectID); err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	cp, err := h.svc.GetCoupon(ctx, id)
	if err != nil {
		// service 交的是 facing 错误（Error() 返回裸 key），匹配走 errors.Is；
		// 拿 err.Error() 和 key 做字符串比较会在包装或换文案时静默失效。
		if errors.Is(err, orderenums.Err(orderenums.ErrCouponNotFound)) {
			return nil, facing.WithStatus(facing.New(orderenums.ErrCouponNotFound), http.StatusNotFound)
		}
		return nil, err
	}
	if cp == nil || cp.ID != id || cp.ProjectID != projectID {
		return nil, facing.WithStatus(facing.New(orderenums.ErrCouponNotFound), http.StatusNotFound)
	}

	return c.Fragment(CouponFormDrawerTemplate, &orderdto.CouponFormPageResp{
		Coupon:          cp,
		HasCoupon:       true,
		SelectedProject: projectID,
	}), nil
}

func (h *Handle) checkCouponFormProject(c *web.Ctx, projectID string) error {
	exists, err := h.couponProjects.Exists(c.Request().Context(), projectID)
	if err != nil {
		return err
	}
	if !exists {
		return facing.WithStatus(facing.New(orderenums.ErrCouponNotFound), http.StatusNotFound)
	}
	return nil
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
func (h *Handle) CouponDetailPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.CouponDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(query.Project)
	couponID := orderQueryID(query.ID)
	if projectID == "" || couponID == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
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

	cp, gerr := h.svc.GetCoupon(ctx, couponID)
	switch {
	case gerr != nil:
		view.LoadErr = couponFacingError(c, gerr)
	case cp == nil || cp.ProjectID != projectID:
		view.LoadErr = response.MsgText(c, couponForeignLabel)
	default:
		view.Coupon = cp
		rl, rerr := h.svc.ListCouponRedemptions(ctx, &orderdto.CouponRedemptionListReq{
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

	return c.View(CouponDetailPageTemplate, view), nil
}

func couponListHref(listQuery string) string {
	return "/admin/coupons?" + listQuery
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

func couponFacingError(c *web.Ctx, err error) string {
	if err == nil {
		return ""
	}
	if key := couponFacingText(err.Error()); key != "" {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: key})
	}
	logger.Scene("order-coupon").With("path", c.Request().URL.Path).Error(err, "优惠码写操作失败")
	return response.InternalText(c)
}

func couponEcho(c *web.Ctx) url.Values {
	if c == nil || c.Request() == nil {
		return url.Values{}
	}
	_ = c.Request().ParseMultipartForm(couponEchoMemory)
	if c.Request().PostForm == nil {
		return url.Values{}
	}
	return c.Request().PostForm
}

const couponEchoMemory = 32 << 20

// ------------------------------------------------------------ 优惠码数据接口

// ListCoupons 列出优惠码（JSON 数据出口）。
func (h *Handle) ListCoupons(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.CouponListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListCoupons(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

// GetCoupon 取一条优惠码（JSON 数据出口）。
func (h *Handle) GetCoupon(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.CouponGetQuery](c)
	if err != nil {
		return nil, err
	}
	id := orderQueryID(query.CouponID)
	if id == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	res, err := h.svc.GetCoupon(c.Request().Context(), id)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

// CreateCoupon 新建优惠码（HTML 片段出口）。
func (h *Handle) CreateCoupon(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CouponSaveReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req.StartsAt = couponTimeInputValue(req.StartsAt)
	req.EndsAt = couponTimeInputValue(req.EndsAt)
	applyCouponOperator(c, req)
	if _, err := h.svc.CreateCoupon(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCouponCreated, "优惠码已创建。"), nil
}

// UpdateCoupon 更新优惠码或批量启停（HTML 片段出口）。
func (h *Handle) UpdateCoupon(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		return h.couponToggleBulk(c)
	}
	req, err := binding.Form[orderdto.CouponSaveReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if req.ID == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req.StartsAt = couponTimeInputValue(req.StartsAt)
	req.EndsAt = couponTimeInputValue(req.EndsAt)
	applyCouponOperator(c, req)
	if _, err := h.svc.UpdateCoupon(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCouponUpdated, "优惠码已更新。"), nil
}

// DeleteCoupon 删除优惠码或批量删除（HTML 片段出口）。
func (h *Handle) DeleteCoupon(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		return h.couponDeleteBulk(c)
	}
	form, err := binding.Form[orderdto.CouponDeleteForm](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if form.ID == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.DeleteCoupon(c.Request().Context(), form.ID); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCouponDeleted, "优惠码已删除。"), nil
}

// ValidateCoupon 校验优惠码（JSON 数据出口）。
func (h *Handle) ValidateCoupon(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.CouponValidateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ValidateCoupon(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

// ListCouponRedemptions 列出优惠码使用记录（JSON 数据出口）。
func (h *Handle) ListCouponRedemptions(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.CouponRedemptionListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListCouponRedemptions(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

// AuditCouponCounts 审计优惠码计数（JSON 数据出口）。
func (h *Handle) AuditCouponCounts(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.CouponCountAuditReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.AuditCouponCounts(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

func applyCouponOperator(c *web.Ctx, req *orderdto.CouponSaveReq) {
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

// couponDeleteBulk 是勾选多张优惠码的批量删除：表单原样交给 service 一次调用，
// 整批同一事务；失败只回一句公共文案，逐条原因走 BlockedItems 的数据出口。
func (h *Handle) couponDeleteBulk(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[orderdto.CouponBulkDeleteReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if _, err := h.svc.DeleteCoupons(c.Request().Context(), form); err != nil {
		orderLogWriteError(c, err, "批量删除优惠码失败")
		return nil, err
	}
	// 普通写成功只回公共一句：批量要么全成、要么全败，不展示逐条回执。
	return web.Success(), nil
}

// couponToggleBulk 是勾选多张优惠码的批量启停：一次调用只改 status，
// 不整行覆盖名称、门槛、时间窗等其它字段。
func (h *Handle) couponToggleBulk(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[orderdto.CouponBulkStatusForm](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req, ok := couponToggleReq(c, form)
	if !ok {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if _, err := h.svc.SetCouponsStatus(c.Request().Context(), req); err != nil {
		orderLogWriteError(c, err, "批量启停优惠码失败")
		return nil, err
	}
	return web.Success(), nil
}

// couponToggleReq 把表单投影成 service 入参：目标状态只接受 "0"/"1"，
// 操作人只从会话取。
func couponToggleReq(c *web.Ctx, form *orderdto.CouponBulkStatusForm) (*orderdto.CouponBulkStatusReq, bool) {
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
