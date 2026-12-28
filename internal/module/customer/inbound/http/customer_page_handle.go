package customerhttp

import (
	"context"
	"strconv"
	"strings"

	customerdto "go_wp/internal/module/customer/dto"
	customerenums "go_wp/internal/module/customer/enums"
	customerservice "go_wp/internal/module/customer/service"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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

type userLabel struct{ key, fallback string }

func (l userLabel) msg() facing.Msg {
	return facing.Msg{Key: l.key, Fallback: l.fallback}
}

func customerMsgFirst(values ...facing.Msg) facing.Msg {
	for _, v := range values {
		if !v.Empty() {
			return v
		}
	}
	return facing.Msg{}
}

var (
	customerOrdersUnavailableLabel = userLabel{"custOrdUnavail",
		"订单摘要不可用：订单模块未装配（装配缺陷），客户资料本身不受影响。"}
)

// CustomersPage 渲染客户列表；工程只约束依赖订单或会员的筛选事实。
func (h *CustomerHandle) CustomersPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomersPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	selection, err := h.search.Prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	tiers, err := h.membershipTierOptions(ctx, selection.ProjectID)
	if err != nil {
		return nil, err
	}
	view := &customerdto.CustomersListPageResp{
		CustomerListResult: customerservice.CustomerListFacts(selection.List, selection.Filter),
		TierOptions:        tiers,
		ListQuery:          query.ListQuery,
	}
	return view, nil
}

func (h *CustomerHandle) CustomerDetailPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	query, err := binding.Query[customerdto.CustomerDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	id := customerQueryID(query.ID)
	if id == 0 {
		c.SetScene(userCustomerErrScene)
		return nil, facing.NewMessage(customerenums.ErrCustomerInvalidID, "客户编号不合法，请回到列表页重新操作。")
	}

	if h.svc == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerCapabilityMissing)
	}
	detail, err := h.svc.GetCustomer(ctx, id)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, userenums.Err(userenums.ErrUserNotFound)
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
	selected, selectionErr := customerservice.SelectAuthorizedProject(projects, query.Project)
	if selectionErr != nil {
		return nil, selectionErr
	}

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
		query.ListQuery,
		detail, projects, selected, summary, !projectsErr.Empty(), !summaryErr.Empty(),
		customerMsgFirst(projectsErr, summaryErr))
	applyCustomerMembership(memberData, h.membershipView(ctx, c, selected, id))
	if pageview.CanAccess(c, "/admin/customers/churn") {
		risk, err := h.churn.LoadCustomerRiskSections(ctx, selected, id, detail.Email)
		if err != nil {
			return nil, err
		}
		memberData.FailedOrdersAvailable = risk.FailedOrdersAvailable
		memberData.FailedOrders = risk.FailedOrders
		memberData.AbandonedCartsAvailable = risk.AbandonedCartsAvailable
		memberData.AbandonedCarts = risk.AbandonedCarts
	}
	return memberData, nil
}

func customerDetailPageData(listQuery string, detail *usercontract.CustomerResp, projects []projectcontract.ProjectResp,
	selected string, summary *ordercontract.CustomerOrderSummaryResp,
	projectsFailed, summaryFailed bool, pageErr facing.Msg) *customerdto.CustomerDetailPageResp {
	view := &customerdto.CustomerDetailPageResp{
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
		ListQuery:       listQuery,
	}
	if detail != nil {
		row := customerservice.CustomerRow(detail)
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
		view.CanClearFailures = detail.CanClearFailures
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
		view.TotalAmount = summary.TotalAmount
		view.BaseCurrency = summary.BaseCurrency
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

func (h *CustomerHandle) membershipView(ctx context.Context, c *web.Ctx, projectID string, userID uint64) customerdto.CustomerMembershipViewResp {
	if h.membership == nil {

		return customerdto.CustomerMembershipViewResp{Notice: customerMembershipUnavailableLabel.msg()}
	}
	if userID == 0 || projectID == "" {
		return customerdto.CustomerMembershipViewResp{Notice: customerMembershipNoProjectLabel.msg()}
	}
	member, err := h.membership.PreviewMembership(ctx, projectID, userID)
	if err != nil {
		fact := pageview.PageErrorFact(c, userErrScene, err)
		return customerdto.CustomerMembershipViewResp{Notice: customerErrFactOf(fact), NoticeDetail: fact.Tail}
	}
	if member == nil {
		return customerdto.CustomerMembershipViewResp{Notice: customerMembershipFailedLabel.msg()}
	}
	return customerdto.CustomerMembershipViewResp{
		HasMembership:   true,
		TierName:        member.TierName,
		TierID:          member.TierID,
		Source:          member.Source,
		AssignedAt:      member.AssignedAt,
		ExpiresAt:       member.ExpiresAt,
		IsDefaultTier:   member.IsDefaultTier,
		FreeShipping:    member.FreeShipping,
		DiscountPercent: member.DiscountPercent,
	}
}

func applyCustomerMembership(dst *customerdto.CustomerDetailPageResp, view customerdto.CustomerMembershipViewResp) {
	dst.MembershipNoticeKey = view.Notice.Key
	dst.MembershipNoticeDetail = view.NoticeDetail
	dst.MembershipNoticeFallback = view.Notice.Fallback
	dst.HasMembershipNotice = !view.Notice.Empty()
	dst.HasMembership = view.HasMembership
	dst.MembershipTierName = view.TierName
	dst.MembershipTierID = view.TierID
	dst.MembershipSource = view.Source
	dst.MembershipAssignedAt = view.AssignedAt
	dst.MembershipExpiresAt = view.ExpiresAt
	dst.MembershipIsDefault = view.IsDefaultTier
	dst.MembershipFreeShipping = view.FreeShipping
	dst.MembershipDiscountPercent = view.DiscountPercent
}

var (
	customerMembershipUnavailableLabel = userLabel{"custMbrUnavail", "会员模块尚未接入，这里看不到等级。"}
	customerMembershipNoProjectLabel   = userLabel{"custMbrNoProj", "还没有站点工程：会员等级按工程计算，选定工程后才能看到。"}
	customerMembershipFailedLabel      = userLabel{"custMbrFailed", "会员等级暂时读不出来 —— 客户资料本身不受影响。"}
)

const userErrScene = "user"

func customerQueryID(raw string) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// customerWriteResult 是单条客户动作的成功提示：走统一提示组件，按词条取词。
func customerWriteResult(key string) web.Result {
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
	return web.SuccessMessage(key, fallback)
}

func (h *CustomerHandle) BulkCustomerStatus(c *web.Ctx) error {
	form, err := binding.Form[customerdto.CustomerBulkForm](c)
	if err != nil {
		return err
	}
	ids, err := form.CustomerBulkIDs()
	if err != nil {
		return err
	}
	status, err := form.CustomerBulkStatusValue()
	if err != nil {
		return err
	}
	return h.svc.BulkSetCustomerStatus(c.Context(), &usercontract.CustomerBulkStatusReq{
		IDs: ids, Status: &status,
	})
}

func (h *CustomerHandle) BulkCustomerUnlock(c *web.Ctx) error {
	form, err := binding.Form[customerdto.CustomerBulkForm](c)
	if err != nil {
		return err
	}
	ids, err := form.CustomerBulkIDs()
	if err != nil {
		return err
	}
	return h.svc.BulkUnlockCustomers(c.Context(), &usercontract.CustomerBulkUnlockReq{IDs: ids})
}

// CustomerMembershipEditDrawer 只绑定输入、确认工程授权并转交完整编辑事实。
func (h *CustomerHandle) CustomerMembershipEditDrawer(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerMembershipEditQuery](c)
	if err != nil {
		return nil, err
	}
	projectID, err := h.search.AuthorizedProject(c.Context(), query.Project)
	if err != nil {
		return nil, err
	}
	return h.memberEditor.Load(c.Context(), projectID, query.ID)
}
