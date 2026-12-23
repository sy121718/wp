package userhttp

import (
	"context"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"

	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"

	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	CustomersListPageTemplate    = "admin/user/customers.html"
	CustomerDetailPageTemplate   = "admin/user/customer_detail.html"
	CustomerOverviewPageTemplate = "admin/user/customer_overview"
	CustomerCohortPageTemplate   = "admin/user/customer_cohort"
	CustomerRfmPageTemplate      = "admin/user/customer_rfm"
	CustomerActivityPageTemplate = "admin/user/customer_activity"
)

func customerErrMsg(c *web.Ctx, err error) facing.Msg {
	return customerErrFactOf(pageview.PageErrorFact(c, userErrScene, err))
}

func customerErrFactOf(f pageview.ErrFact) facing.Msg {
	if f.Key == "" && f.Fallback == "" {
		return facing.Msg{}
	}
	return facing.Msg{Key: f.Key, Fallback: f.Fallback}
}

func customerErrText(c *web.Ctx, err error) string {
	return response.MsgText(c, customerErrMsg(c, err))
}

type userLabel struct{ key, fallback string }

func (l userLabel) msg() facing.Msg {
	return facing.Msg{Key: l.key, Fallback: l.fallback}
}

func customerLabelText(c *web.Ctx, l userLabel) string {
	return response.MsgText(c, l.msg())
}

func customerMsgFirst(values ...facing.Msg) facing.Msg {
	for _, v := range values {
		if !v.Empty() {
			return v
		}
	}
	return facing.Msg{}
}

const (
	customerListPath = "/admin/customers"
)

var (
	customerUnavailableLabel = userLabel{userenums.KeyCustomerCapabilityMissing,
		"客户管理能力未装配（装配缺陷），本页只显示列表框架。"}

	customerInvalidIDLabel = userLabel{userenums.KeyCustomerFormInvalidID,
		"客户编号不合法，请回到列表页重新操作。"}

	customerOrdersUnavailableLabel = userLabel{userenums.KeyCustomerOrdersUnavailable,
		"订单摘要不可用：订单模块未装配（装配缺陷），客户资料本身不受影响。"}
)

// CustomerPagePorts 是客户页需要的跨模块只读端口。
//
// 它们是构造型依赖（页面取数时直接读），不走 Set 注入：装配期给不齐就整页不挂，
// 而不是先挂上一条「装配缺陷」的占位提示。
type CustomerPagePorts struct {
	Membership      membershipcontract.Reader
	Growth          ordercontract.CustomerGrowthReader
	Segments        ordercontract.CustomerSegmentReader
	Rfm             ordercontract.CustomerRfmReader
	Cohort          ordercontract.CustomerCohortReader
	Activity        ordercontract.CustomerActivityReader
	MembershipAdmin membershipcontract.AssignmentAdminPort
	MembershipTiers membershipcontract.TierAdminPort
}

// CustomersPage 渲染客户列表；工程只约束依赖订单或会员的筛选事实。
func (h *CustomerHandle) CustomersPage(c *web.Ctx) {
	query, err := binding.ParseQuery[userdto.CustomersPageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	ctx := c.Request().Context()
	selection, err := h.search.Prepare(ctx, query)
	if err != nil {
		pageview.FailScene(c, userErrScene, err)
		return
	}
	list, issue := selection.List, selection.Issue
	view := customerListPageData(list, selection.Filter, selection.Request.Page, selection.Request.Limit, issue, h.svc == nil)
	view.TierOptions = h.membershipTierOptions(ctx, selection.ProjectID)
	view.BackPath = customerListPath
	if list != nil {
		view.Pagination = list.Pagination
	}
	pageview.RenderPage(c, CustomersListPageTemplate, view)
}

func (h *CustomerHandle) CustomerDetailPage(c *web.Ctx) {
	ctx := c.Request().Context()
	query, err := binding.ParseQuery[userdto.CustomerDetailPageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	id := customerQueryID(query.ID)
	if id == 0 {
		pageview.FailMessage(c, userCustomerErrScene, customerInvalidIDLabel.key, customerInvalidIDLabel.fallback)
		return
	}

	if h.svc == nil {
		pageview.RenderPage(c, CustomerDetailPageTemplate, customerDetailPageData(
			customerListURL(query),
			nil, nil, "", nil, false, false, customerUnavailableLabel.msg()))
		return
	}

	detail, err := h.svc.GetCustomer(ctx, id)

	if err != nil || detail == nil {

		msg := customerErrMsg(c, err)
		if msg.Empty() {

			msg = facing.Msg{Key: userenums.MsgUserMissing, Fallback: "用户不存在"}
		}
		pageview.FailMessage(c, userCustomerErrScene, msg.Key, msg.Fallback, msg.Args...)
		return
	}

	var projects []projectcontract.ProjectResp
	var projectsErr facing.Msg
	if h.projects != nil {
		list, perr := h.projects.List(ctx)
		if perr != nil {
			projectsErr = customerErrMsg(c, perr)
		} else {
			projects = list
		}
	}
	selected := projectcontract.PickSelected(query.Project, projects)

	var summary *ordercontract.CustomerOrderSummaryResp
	var summaryErr facing.Msg
	switch {
	case h.orders == nil:
		summaryErr = customerOrdersUnavailableLabel.msg()
	case selected == "":

		summaryErr = facing.Msg{}
	default:
		res, oerr := h.orders.CustomerOrderSummaryOf(ctx, &ordercontract.CustomerOrderSummaryReq{
			ProjectID: selected,
			UserID:    id,
		})
		if oerr != nil {
			summaryErr = customerErrMsg(c, oerr)
		} else {
			summary = res
		}
	}

	memberData := customerDetailPageData(
		customerListURL(query),
		detail, projects, selected, summary, !projectsErr.Empty(), !summaryErr.Empty(),
		customerMsgFirst(projectsErr, summaryErr))
	applyCustomerMembership(memberData, h.membershipView(ctx, c, selected, id))
	pageview.RenderPage(c, CustomerDetailPageTemplate, memberData)
}

func customerListPageData(list *userdto.CustomerListResp, filter userdto.CustomerFilter,
	page, limit int, pageErr facing.Msg, capabilityMissing bool) *userdto.CustomersListPageResp {
	rows := make([]userdto.CustomerListRowResp, 0)
	counters := userdto.CustomerCounters{}
	if list != nil {
		counters = list.Counters
		for _, item := range list.List {
			rows = append(rows, customerRow(item))
		}
	}
	return &userdto.CustomersListPageResp{
		Rows:     rows,
		Total:    customerTotal(list),
		Page:     page,
		Limit:    limit,
		Counters: counters,

		CounterTabs:       customerCounterTabs(counters, filter),
		FilterActive:      customerFilterActive(filter),
		FilterProject:     filter.Project,
		FilterLocked:      filter.Locked,
		FilterKeyword:     filter.Keyword,
		FilterStatus:      filter.Status,
		FilterVerified:    filter.EmailVerified,
		FilterFrom:        filter.RegisteredFrom,
		FilterTo:          filter.RegisteredTo,
		FilterSegment:     filter.Segment,
		FilterSegmentFrom: filter.SegmentFrom,
		FilterSegmentTo:   filter.SegmentTo,
		FilterMinOrders:   customerMinOrdersQueryValue(filter.MinOrders),
		FilterRfm:         filter.RfmSegment,
		FilterActivity:    filter.Activity,
		FilterChurn:       filter.Churn,
		FilterTier:        customerTierQueryValue(filter.TierID),
		FilterTiers:       customerTierQueryValues(utils.MergePositive(filter.TierID, filter.TierIDs)),

		TierOptions: []userdto.MembershipTierOptionResp{},
		ErrKey:      pageErr.Key,
		ErrFallback: pageErr.Fallback,
		HasErr:      !pageErr.Empty(),

		CapabilityMissing: capabilityMissing,
	}
}

func customerDetailPageData(listURL string, detail *userdto.CustomerResp, projects []projectcontract.ProjectResp,
	selected string, summary *ordercontract.CustomerOrderSummaryResp,
	projectsFailed, summaryFailed bool, pageErr facing.Msg) *userdto.CustomerDetailPageResp {
	view := &userdto.CustomerDetailPageResp{
		ErrKey:          pageErr.Key,
		ErrFallback:     pageErr.Fallback,
		HasErr:          !pageErr.Empty(),
		HasDetail:       detail != nil,
		Projects:        utils.AnySlice(projects),
		SelectedProject: selected,
		HasProjects:     len(projects) > 0,
		ProjectsFailed:  projectsFailed,
		SummaryFailed:   summaryFailed,
		HasSummary:      summary != nil,
		ListURL:         listURL,
	}
	if detail != nil {
		row := customerRow(detail)
		view.Customer = row
		view.ID = detail.ID
		view.Username = detail.Username
		view.Email = detail.Email

		view.DisplayName = row.DisplayName
		view.Nickname = row.Nickname

		view.Status = row.Status

		view.StatusLabelKey = row.StatusLabelKey
		view.StatusLabelFallback = row.StatusLabelFallback
		view.EmailVerified = detail.EmailVerified
		view.EmailVerifiedKey = row.EmailVerifiedKey
		view.EmailVerifiedFallback = row.EmailVerifiedFallback

		view.RegisteredAt = row.RegisteredAt
		view.RegisterIP = row.RegisterIP
		view.RegisterLocation = row.RegisterLocation
		view.LastLoginTime = row.LastLoginTime
		view.LastLoginIP = row.LastLoginIP
		view.LastLoginLocation = row.LastLoginLocation
		view.Locked = detail.Locked
		view.LockedUntil = row.LockedUntil
		view.LoginFailureCount = detail.LoginFailureCount
		view.Actionable = row.Actionable
		view.NextStatus = row.NextStatus

		view.PendingHintKey = row.PendingHintKey
		view.PendingHintFallback = row.PendingHintFallback

		view.LockHintKey = row.LockHintKey
		view.LockHintFallback = row.LockHintFallback
	}
	if summary != nil {
		view.OrderCount = summary.OrderCount
		view.PaidOrderCount = summary.PaidOrderCount
		view.TotalAmountLabel = summary.TotalAmountLabel
		view.LastOrderNo = summary.LastOrderNo

		view.LastOrderTime = summary.LastOrderTime
		view.LastOrderID = summary.LastOrderID
		view.HasOrders = summary.HasOrders

		view.LastOrderStatusKey, view.LastOrderStatusFallback = ordercontract.OrderStatusLabel(summary.LastOrderStatus)
	} else {
		view.HasSummary = false
	}

	return view
}

func customerRow(item *userdto.CustomerResp) userdto.CustomerListRowResp {

	statusKey, statusFallback := userenums.StatusLabel(item.Status)
	verifyKey, verifyFallback := userenums.EmailVerifiedLabel(item.EmailVerified)
	row := userdto.CustomerListRowResp{
		ID:       item.ID,
		Username: customerTextOrEmpty(item.Username),
		Email:    customerTextOrEmpty(item.Email),

		DisplayName:           item.DisplayName,
		Nickname:              item.Nickname,
		Status:                item.Status,
		StatusLabelKey:        statusKey,
		StatusLabelFallback:   statusFallback,
		EmailVerified:         item.EmailVerified,
		EmailVerifiedKey:      verifyKey,
		EmailVerifiedFallback: verifyFallback,

		RegisteredAt:      item.RegisteredAt,
		RegisterIP:        customerTextOrEmpty(item.RegisterIP),
		RegisterLocation:  customerTextOrEmpty(item.RegisterLocation),
		LastLoginTime:     item.LastLoginTime,
		LastLoginIP:       customerTextOrEmpty(item.LastLoginIP),
		LastLoginLocation: customerTextOrEmpty(item.LastLoginLocation),
		Locked:            item.Locked,
		LockedUntil:       item.LockedUntilTime,
		LoginFailureCount: item.LoginFailureCount,
	}
	switch item.Status {
	case userenums.StatusActive:
		row.Actionable = true
		row.NextStatus = userenums.StatusDisabled
	case userenums.StatusDisabled:
		row.Actionable = true
		row.NextStatus = userenums.StatusActive
	case userenums.StatusPending:

		row.PendingHintKey = userenums.LabelKeyPendingHint
		row.PendingHintFallback = userenums.LabelPendingHint
	}
	if item.Locked {
		row.LockHintKey = userenums.LabelKeyLockedHint
		row.LockHintFallback = userenums.LabelLockedHint
	} else if item.LoginFailureCount > 0 {
		row.LockHintKey = userenums.LabelKeyFailuresHint
		row.LockHintFallback = userenums.LabelFailuresHint
	}
	return row
}

func customerCounterTabs(counters userdto.CustomerCounters, filter userdto.CustomerFilter) []userdto.CounterTabResp {
	setStatus := func(v int) func(url.Values) {
		return func(q url.Values) {
			if v == userenums.StatusAll {
				q.Del("status")
				return
			}
			q.Set("status", strconv.Itoa(v))
		}
	}
	setVerified := func(v int) func(url.Values) {
		return func(q url.Values) {
			if v == userdto.EmailVerifiedAll {
				q.Del("emailVerified")
				return
			}
			q.Set("emailVerified", strconv.Itoa(v))
		}
	}

	allKey, allLabel := userenums.StatusLabel(userenums.StatusAll)
	activeKey, activeLabel := userenums.StatusLabel(userenums.StatusActive)
	disabledKey, disabledLabel := userenums.StatusLabel(userenums.StatusDisabled)
	pendingKey, pendingLabel := userenums.StatusLabel(userenums.StatusPending)
	lockedKey, lockedLabel := userenums.LabelKeyStatusLocked, userenums.LabelStatusLocked
	verifiedKey, verifiedLabel := userenums.EmailVerifiedLabel(true)
	unverifiedKey, unverifiedLabel := userenums.EmailVerifiedLabel(false)
	tabs := []struct {
		Key      string
		LabelKey string
		Label    string
		Count    int64
		Active   bool
		Apply    func(url.Values)
	}{
		{"all", allKey, allLabel, counters.Total,
			filter.Status == userenums.StatusAll && filter.EmailVerified == userdto.EmailVerifiedAll && !filter.Locked,
			func(q url.Values) { q.Del("status"); q.Del("emailVerified"); q.Del("locked") }},
		{"active", activeKey, activeLabel, counters.Active,
			filter.Status == userenums.StatusActive, setStatus(userenums.StatusActive)},
		{"disabled", disabledKey, disabledLabel, counters.Disabled,
			filter.Status == userenums.StatusDisabled, setStatus(userenums.StatusDisabled)},
		{"pending", pendingKey, pendingLabel, counters.Pending,
			filter.Status == userenums.StatusPending, setStatus(userenums.StatusPending)},
		{"locked", lockedKey, lockedLabel, counters.Locked,
			filter.Locked, func(q url.Values) { q.Set("locked", "1") }},
		{"verified", verifiedKey, verifiedLabel, counters.Verified,
			filter.EmailVerified == userdto.EmailVerifiedYes, setVerified(userdto.EmailVerifiedYes)},
		{"unverified", unverifiedKey, unverifiedLabel, counters.Unverified,
			filter.EmailVerified == userdto.EmailVerifiedNo, setVerified(userdto.EmailVerifiedNo)},
	}
	out := make([]userdto.CounterTabResp, 0, len(tabs))
	for _, t := range tabs {
		q := customerFilterValues(filter)
		t.Apply(q)
		target := customerListPath
		if len(q) > 0 {
			target += "?" + q.Encode()
		}

		out = append(out, userdto.CounterTabResp{
			Key: t.Key, LabelKey: t.LabelKey, Label: t.Label,
			Count: t.Count, Active: t.Active, URL: target,
		})
	}
	return out
}

// customerFilterActive 判定「当前列表是否处在筛选态」。
// 口径必须覆盖页面上所有可见筛选项：漏一个就会出现「筛过了但空态仍说没有客户」。
func customerFilterActive(filter userdto.CustomerFilter) bool {
	return strings.TrimSpace(filter.Keyword) != "" ||
		filter.Status != userenums.StatusAll ||
		filter.EmailVerified != userdto.EmailVerifiedAll ||
		filter.Locked ||
		strings.TrimSpace(filter.Segment) != "" ||
		strings.TrimSpace(filter.SegmentFrom) != "" ||
		strings.TrimSpace(filter.SegmentTo) != "" ||
		filter.MinOrders > 0 ||
		strings.TrimSpace(filter.RfmSegment) != "" ||
		strings.TrimSpace(filter.Activity) != "" ||
		strings.TrimSpace(filter.Churn) != "" ||
		len(utils.MergePositive(filter.TierID, filter.TierIDs)) > 0 ||
		strings.TrimSpace(filter.RegisteredFrom) != "" ||
		strings.TrimSpace(filter.RegisteredTo) != ""
}

func customerFilterValues(filter userdto.CustomerFilter) url.Values {
	q := url.Values{}
	setIf := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			q.Set(k, v)
		}
	}
	setIf("project", filter.Project)
	setIf("keyword", filter.Keyword)
	setIf("status", customerStatusQueryValue(filter.Status))
	setIf("emailVerified", customerVerifiedQueryValue(filter.EmailVerified))
	setIf("locked", customerLockedQueryValue(filter.Locked))
	setIf("registeredFrom", filter.RegisteredFrom)
	setIf("registeredTo", filter.RegisteredTo)
	setIf("segment", filter.Segment)
	setIf("minOrders", customerMinOrdersQueryValue(filter.MinOrders))
	setIf("rfm", filter.RfmSegment)
	setIf("activity", filter.Activity)
	setIf("churn", filter.Churn)
	for _, id := range customerTierQueryValues(utils.MergePositive(filter.TierID, filter.TierIDs)) {
		q.Add("tier", id)
	}
	setIf("segmentFrom", filter.SegmentFrom)
	setIf("segmentTo", filter.SegmentTo)
	return q
}

func customerTierQueryValues(ids []int64) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			out = append(out, strconv.FormatInt(id, 10))
		}
	}
	return out
}

func customerTierQueryValue(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

func customerMinOrdersQueryValue(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func customerStatusQueryValue(status int) string {
	if status == userenums.StatusAll {
		return ""
	}
	return strconv.Itoa(status)
}

func customerLockedQueryValue(locked bool) string {
	if !locked {
		return ""
	}
	return "1"
}

func customerVerifiedQueryValue(v int) string {
	if v == userdto.EmailVerifiedAll {
		return ""
	}
	return strconv.Itoa(v)
}

func customerTotal(list *userdto.CustomerListResp) int64 {
	if list == nil {
		return 0
	}
	return list.Total
}

func customerTextOrEmpty(value string) string {
	if strings.TrimSpace(value) == "" {
		return userenums.LabelEmptyField
	}
	return value
}

func (h *CustomerHandle) membershipView(ctx context.Context, c *web.Ctx, projectID string, userID uint64) userdto.CustomerMembershipViewResp {
	if h.membership == nil {

		return userdto.CustomerMembershipViewResp{Notice: customerMembershipUnavailableLabel.msg()}
	}
	if userID == 0 || projectID == "" {
		return userdto.CustomerMembershipViewResp{Notice: customerMembershipNoProjectLabel.msg()}
	}
	member, err := h.membership.Resolve(ctx, projectID, userID)
	if err != nil {
		fact := pageview.PageErrorFact(c, userErrScene, err)
		return userdto.CustomerMembershipViewResp{Notice: customerErrFactOf(fact), NoticeDetail: fact.Tail}
	}
	if member == nil {
		return userdto.CustomerMembershipViewResp{Notice: customerMembershipFailedLabel.msg()}
	}
	return userdto.CustomerMembershipViewResp{
		HasMembership:   true,
		TierName:        member.TierName,
		IsDefaultTier:   member.IsDefaultTier,
		FreeShipping:    member.FreeShipping,
		DiscountPercent: member.DiscountPercent,
	}
}

func applyCustomerMembership(dst *userdto.CustomerDetailPageResp, view userdto.CustomerMembershipViewResp) {
	dst.MembershipNoticeKey = view.Notice.Key
	dst.MembershipNoticeDetail = view.NoticeDetail
	dst.MembershipNoticeFallback = view.Notice.Fallback
	dst.HasMembershipNotice = !view.Notice.Empty()
	dst.HasMembership = view.HasMembership
	dst.MembershipTierName = view.TierName
	dst.MembershipIsDefault = view.IsDefaultTier
	dst.MembershipFreeShipping = view.FreeShipping
	dst.MembershipDiscountPercent = view.DiscountPercent
}

var (
	customerMembershipUnavailableLabel = userLabel{userenums.KeyCustomerMembershipUnavailable, "会员模块尚未接入，这里看不到等级。"}
	customerMembershipNoProjectLabel   = userLabel{userenums.KeyCustomerMembershipNoProject, "还没有站点工程：会员等级按工程计算，选定工程后才能看到。"}
	customerMembershipFailedLabel      = userLabel{userenums.KeyCustomerMembershipFailed, "会员等级暂时读不出来 —— 客户资料本身不受影响。"}
)

// customerListURL 由详情页查询串还原「返回列表」地址：只透传列表筛选键。
func customerListURL(query *userdto.CustomerDetailPageQuery) string {
	if query == nil {
		return customerListPath
	}
	q := url.Values{}
	for key, v := range map[string]string{
		"keyword":        query.Keyword,
		"status":         query.Status,
		"emailVerified":  query.EmailVerified,
		"locked":         query.Locked,
		"registeredFrom": query.RegisteredFrom,
		"registeredTo":   query.RegisteredTo,
		"page":           query.Page,
		"limit":          query.Limit,
	} {
		if v = strings.TrimSpace(v); v != "" {
			q.Set(key, v)
		}
	}
	if len(q) == 0 {
		return customerListPath
	}
	return customerListPath + "?" + q.Encode()
}

const userErrScene = "user"

func customerQueryID(raw string) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// customerWriteResult 是单条客户动作的成功提示：走统一提示组件，按词条取词。
func customerWriteResult(c *web.Ctx, key string) {
	var fallback string
	switch key {
	case userenums.MsgCustomerEnabled:
		fallback = "账号已启用"
	case userenums.MsgCustomerDisabled:
		fallback = "账号已停用"
	case userenums.MsgCustomerUnlocked:
		fallback = "账号已解除锁定"
	case userenums.MsgCustomerFailuresCleared:
		fallback = "账号未处于锁定状态，登录失败计数已清零"
	case userenums.MsgCustomerNotLocked:
		fallback = "该账号没有处于锁定状态，无需解除"
	}
	pageview.SuccessMessage(c, key, fallback)
}

func (h *CustomerHandle) BulkCustomerStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[userdto.CustomerBulkForm](c)
	if err != nil {
		customerBulkFail(c, userenums.Err(userenums.ErrInvalidParam))
		return
	}
	ids, err := form.CustomerBulkIDs()
	if err != nil {
		customerBulkFail(c, err)
		return
	}
	status, err := form.CustomerBulkStatusValue()
	if err != nil {
		customerBulkFail(c, err)
		return
	}
	if err := h.svc.BulkSetCustomerStatus(c.Request().Context(), &userdto.CustomerBulkStatusReq{
		IDs: ids, Status: &status,
	}); err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *CustomerHandle) BulkCustomerUnlock(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[userdto.CustomerBulkForm](c)
	if err != nil {
		customerBulkFail(c, userenums.Err(userenums.ErrInvalidParam))
		return
	}
	ids, err := form.CustomerBulkIDs()
	if err != nil {
		customerBulkFail(c, err)
		return
	}
	if err := h.svc.BulkUnlockCustomers(c.Request().Context(), &userdto.CustomerBulkUnlockReq{IDs: ids}); err != nil {
		pageview.FailScene(c, userCustomerErrScene, err)
		return
	}
	pageview.Success(c)
}

// customerBulkFail 把批量请求的失败事实交给共享 HTML 出口。
func customerBulkFail(c *web.Ctx, err error) {
	pageview.FailStatus(c, http.StatusBadRequest, userCustomerErrScene, err)
}

// customerPageFilterOf 把列表查询参数归一成筛选条件（含多选等级的主等级）。
