package customerservice

import (
	"context"
	"strings"
	"time"

	cartcontract "go_wp/internal/module/cart/contract"
	customerdto "go_wp/internal/module/customer/dto"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

const (
	churnTabChurn     = "churn"
	churnTabFailed    = "failed"
	churnTabAbandoned = "abandoned"

	customerRiskSectionLimit = 5
	legacyEmailLookupCap     = 2000
)

// CustomerChurnMonitor 负责编排流失明细、下单失败/取消单与弃购挽回监控的跨模块聚合读。
type CustomerChurnMonitor struct {
	Users    usercontract.BasicCustomerReader
	Projects projectcontract.ProjectLister
	Orders   ordercontract.CustomerChurnMonitorReader
	Carts    cartcontract.AbandonedCartMonitorReader
}

func normalizeChurnTab(raw string) string {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case churnTabFailed:
		return churnTabFailed
	case churnTabAbandoned:
		return churnTabAbandoned
	default:
		return churnTabChurn
	}
}

func customerBasicDisplayName(b *usercontract.CustomerBasic) string {
	if b == nil {
		return ""
	}
	if s := strings.TrimSpace(b.DisplayName); s != "" {
		return s
	}
	if s := strings.TrimSpace(b.Nickname); s != "" {
		return s
	}
	return strings.TrimSpace(b.Username)
}

func resolveChurnMonitorWindow(tab, rangeKey, rawFrom, rawTo string, now time.Time) (from, to string) {
	if strings.TrimSpace(rawFrom) != "" || strings.TrimSpace(rawTo) != "" || strings.TrimSpace(rangeKey) != "" {
		rng := CustomerOverviewRange(rangeKey, rawFrom, rawTo, now)
		return rng.From, rng.To
	}
	today := customerOverviewDayStart(now)
	days := 30
	if tab == churnTabChurn {
		days = 365
	}
	return today.AddDate(0, 0, -(days - 1)).Format(utils.LayoutDay), today.Format(utils.LayoutDay)
}

// BuildMonitor 按所选视角组装「流失与弃购监控」工作台的全部业务事实。
func (m *CustomerChurnMonitor) BuildMonitor(ctx context.Context, q *customerdto.CustomerChurnPageQuery) (*customerdto.CustomerChurnMonitorView, error) {
	if q == nil {
		q = &customerdto.CustomerChurnPageQuery{}
	}
	tab := normalizeChurnTab(q.Tab)
	from, to := resolveChurnMonitorWindow(tab, q.Range, q.From, q.To, time.Now().UTC())

	var projects []projectcontract.ProjectResp
	if m.Projects != nil {
		list, err := m.Projects.List(ctx)
		if err != nil {
			return nil, err
		}
		projects = list
	}
	selected := projectcontract.PickSelected(q.Project, projects)

	view := &customerdto.CustomerChurnMonitorView{
		Projects:        projects,
		SelectedProject: selected,
		HasProjects:     len(projects) > 0,
		Tab:             tab,
		From:            from,
		To:              to,
		ObservationDate: to,
		Tier:            strings.TrimSpace(strings.ToLower(q.Tier)),
		Status:          strings.TrimSpace(strings.ToLower(q.Status)),
		Keyword:         strings.TrimSpace(q.Keyword),
		ChurnAvailable:  m.Orders != nil,
		CartAvailable:   m.Carts != nil,
		ChurnTierCounts: map[string]int64{"yellow": 0, "orange": 0, "red": 0, "black": 0},
		ChurnRows:       []customerdto.CustomerChurnRow{},
		FailedRows:      []customerdto.CustomerFailedOrderRow{},
		AbandonedStats:  map[string]int64{"active": 0, "abandoned": 0, "completed": 0, "recovered": 0},
		AbandonedRows:   []customerdto.CustomerAbandonedCartRow{},
		Pagination:      pagination.NewPage(0, 1, 20),
	}
	if selected == "" {
		return view, nil
	}

	switch tab {
	case churnTabFailed:
		if err := m.fillFailedOrders(ctx, view, q); err != nil {
			return nil, err
		}
	case churnTabAbandoned:
		if err := m.fillAbandonedCarts(ctx, view, q); err != nil {
			return nil, err
		}
	default:
		if err := m.fillChurnDetails(ctx, view, q); err != nil {
			return nil, err
		}
	}
	return view, nil
}

func (m *CustomerChurnMonitor) fillChurnDetails(ctx context.Context, view *customerdto.CustomerChurnMonitorView, q *customerdto.CustomerChurnPageQuery) error {
	if m.Orders == nil {
		return nil
	}
	res, err := m.Orders.CustomerChurnDetails(ctx, &ordercontract.CustomerChurnDetailsReq{
		ProjectID: view.SelectedProject,
		From:      view.From,
		To:        view.To,
		ChurnTier: view.Tier,
		Page:      q.Page,
		Limit:     q.Limit,
	})
	if err != nil || res == nil {
		return err
	}
	view.From = res.From
	view.To = res.To
	view.ObservationDate = res.ObservationDate
	view.Tier = res.ChurnTier
	view.ChurnCurrency = res.Currency
	view.ChurnTotal = res.Total
	if res.TierCounts != nil {
		view.ChurnTierCounts = res.TierCounts
	}
	view.Pagination = res.Pagination

	uids := make([]uint64, 0, len(res.Rows))
	for _, r := range res.Rows {
		if r != nil && r.UserID > 0 {
			uids = append(uids, r.UserID)
		}
	}
	basics := m.fetchUsersByIDs(ctx, uids)

	rows := make([]customerdto.CustomerChurnRow, 0, len(res.Rows))
	for _, r := range res.Rows {
		if r == nil {
			continue
		}
		name := r.CustomerName
		email := r.CustomerEmail
		if b := basics[r.UserID]; b != nil {
			if dn := customerBasicDisplayName(b); dn != "" {
				name = dn
			}
			if strings.TrimSpace(b.Email) != "" {
				email = strings.TrimSpace(b.Email)
			}
		}
		rows = append(rows, customerdto.CustomerChurnRow{
			UserID:            r.UserID,
			DisplayName:       name,
			Email:             email,
			Phone:             r.CustomerPhone,
			LastOrderID:       r.LastOrderID,
			LastOrderNo:       r.LastOrderNo,
			LastOrderAt:       r.LastOrderAt,
			DaysSinceLast:     r.DaysSinceLast,
			ChurnTier:         r.ChurnTier,
			HistoryOrderCount: r.HistoryOrderCount,
			HistoryAmount:     r.HistoryAmount,
			Currency:          r.Currency,
		})
	}
	view.ChurnRows = rows
	return nil
}

func (m *CustomerChurnMonitor) fillFailedOrders(ctx context.Context, view *customerdto.CustomerChurnMonitorView, q *customerdto.CustomerChurnPageQuery) error {
	if m.Orders == nil {
		return nil
	}
	res, err := m.Orders.ListFailedOrCancelledOrders(ctx, &ordercontract.FailedOrCancelledOrdersReq{
		ProjectID: view.SelectedProject,
		Status:    view.Status,
		From:      view.From,
		To:        view.To,
		Keyword:   view.Keyword,
		Page:      q.Page,
		Limit:     q.Limit,
	})
	if err != nil || res == nil {
		return err
	}
	view.From = res.From
	view.To = res.To
	view.Status = res.Status
	view.FailedCount = res.FailedCount
	view.CancelledCount = res.CancelledCount
	view.FailedAllCount = res.AllCount
	view.Pagination = res.Pagination

	uids := make([]uint64, 0, len(res.Rows))
	for _, r := range res.Rows {
		if r != nil && r.UserID != nil && *r.UserID > 0 {
			uids = append(uids, *r.UserID)
		}
	}
	basics := m.fetchUsersByIDs(ctx, uids)
	view.FailedRows = mapFailedOrderRows(res.Rows, basics)
	return nil
}

func mapFailedOrderRows(items []*ordercontract.FailedOrCancelledOrderItem, basics map[uint64]*usercontract.CustomerBasic) []customerdto.CustomerFailedOrderRow {
	rows := make([]customerdto.CustomerFailedOrderRow, 0, len(items))
	for _, r := range items {
		if r == nil {
			continue
		}
		var uid uint64
		if r.UserID != nil && *r.UserID > 0 {
			uid = *r.UserID
		}
		name := r.CustomerName
		if uid > 0 && name == "" {
			name = customerBasicDisplayName(basics[uid])
		}
		rows = append(rows, customerdto.CustomerFailedOrderRow{
			OrderID:       r.OrderID,
			OrderNo:       r.OrderNo,
			UserID:        uid,
			HasCustomer:   uid > 0,
			CustomerName:  name,
			CustomerEmail: r.CustomerEmail,
			CustomerPhone: r.CustomerPhone,
			Status:        r.Status,
			CancelReason:  r.CancelReason,
			Total:         r.Total,
			Currency:      r.Currency,
			CreatedAt:     r.CreatedAt,
		})
	}
	return rows
}

func (m *CustomerChurnMonitor) fillAbandonedCarts(ctx context.Context, view *customerdto.CustomerChurnMonitorView, q *customerdto.CustomerChurnPageQuery) error {
	if m.Carts == nil {
		return nil
	}
	res, err := m.Carts.MonitorAbandonedCarts(ctx, &cartcontract.AbandonedMonitorReq{
		ProjectID: view.SelectedProject,
		Status:    view.Status,
		Keyword:   view.Keyword,
		From:      view.From,
		To:        view.To,
		Page:      q.Page,
		Limit:     q.Limit,
	})
	if err != nil || res == nil {
		return err
	}
	if res.Stats != nil {
		view.AbandonedStats = res.Stats
	}
	view.Pagination = res.Pagination

	uids := make([]uint64, 0, len(res.Rows))
	needEmailMatch := false
	for _, r := range res.Rows {
		if r == nil {
			continue
		}
		if r.UserID != nil && *r.UserID > 0 {
			uids = append(uids, *r.UserID)
		} else if strings.TrimSpace(r.Email) != "" {
			needEmailMatch = true
		}
	}
	basics := m.fetchUsersByIDs(ctx, uids)
	byEmail := map[string]*usercontract.CustomerBasic{}
	if needEmailMatch && m.Users != nil {
		if all, uerr := m.Users.ListAllBasic(ctx, usercontract.CustomerBasicFilter{Limit: legacyEmailLookupCap}); uerr == nil {
			for _, b := range all {
				if b != nil && strings.TrimSpace(b.Email) != "" {
					byEmail[strings.ToLower(strings.TrimSpace(b.Email))] = b
				}
			}
		}
	}
	view.AbandonedRows = mapAbandonedCartRows(res.Rows, basics, byEmail)
	return nil
}

func mapAbandonedCartRows(
	items []*cartcontract.AbandonedMonitorItem,
	basics map[uint64]*usercontract.CustomerBasic,
	byEmail map[string]*usercontract.CustomerBasic,
) []customerdto.CustomerAbandonedCartRow {
	rows := make([]customerdto.CustomerAbandonedCartRow, 0, len(items))
	for _, r := range items {
		if r == nil {
			continue
		}
		var uid uint64
		var custName string
		if r.UserID != nil && *r.UserID > 0 {
			uid = *r.UserID
			custName = customerBasicDisplayName(basics[uid])
		} else if em := strings.ToLower(strings.TrimSpace(r.Email)); em != "" {
			if b := byEmail[em]; b != nil && b.ID > 0 {
				uid = b.ID
				custName = customerBasicDisplayName(b)
			}
		}
		var oid uint64
		if r.LastOrderID != nil && *r.LastOrderID > 0 {
			oid = *r.LastOrderID
		}
		rows = append(rows, customerdto.CustomerAbandonedCartRow{
			SnapshotID:           r.ID,
			VisitorKey:           r.VisitorKey,
			Email:                r.Email,
			UserID:               uid,
			CustomerName:         custName,
			IsRegistered:         uid > 0,
			LastOrderID:          oid,
			HasOrder:             oid > 0,
			LineCount:            r.LineCount,
			ItemCount:            r.ItemCount,
			Total:                r.Total,
			Currency:             r.Currency,
			Status:               r.Status,
			LastActiveAt:         r.LastActiveAt,
			RecoveryCouponCode:   r.RecoveryCouponCode,
			RecoveryEmailSentAt:  r.RecoveryEmailSentAt,
			RecoveredAt:          r.RecoveredAt,
			RecoveryAttempts:     r.RecoveryAttempts,
			RecoveryLogCount:     r.RecoveryLogCount,
			CanCreateCoupon:      r.CanCreateCoupon,
			EmailRecoveryEnabled: r.EmailRecoveryEnabled,
			CanSendEmail:         r.CanSendEmail,
		})
	}
	return rows
}

func (m *CustomerChurnMonitor) fetchUsersByIDs(ctx context.Context, ids []uint64) map[uint64]*usercontract.CustomerBasic {
	if m.Users == nil || len(ids) == 0 {
		return nil
	}
	got, err := m.Users.ByIDs(ctx, ids)
	if err != nil {
		return nil
	}
	return got
}

// LoadCustomerRiskSections 读取单个客户的最近失败/取消订单与关联弃购快照（用于客户详情页只读区块）。
func (m *CustomerChurnMonitor) LoadCustomerRiskSections(ctx context.Context, projectID string, userID uint64, email string) (customerdto.CustomerRiskSectionsView, error) {
	out := customerdto.CustomerRiskSectionsView{
		FailedOrders:   []customerdto.CustomerFailedOrderRow{},
		AbandonedCarts: []customerdto.CustomerAbandonedCartRow{},
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return out, nil
	}
	if m.Orders != nil && userID > 0 {
		res, err := m.Orders.ListCustomerFailedOrCancelledOrders(ctx, &ordercontract.CustomerFailedOrdersReq{
			ProjectID: projectID,
			UserID:    userID,
			Limit:     customerRiskSectionLimit,
		})
		if err != nil {
			return out, err
		}
		if res != nil {
			out.FailedOrdersAvailable = true
			out.FailedOrders = mapFailedOrderRows(res.Rows, nil)
		}
	}
	if m.Carts != nil && (userID > 0 || strings.TrimSpace(email) != "") {
		res, err := m.Carts.CustomerAbandonedCarts(ctx, &cartcontract.CustomerAbandonedCartsReq{
			ProjectID: projectID,
			UserID:    userID,
			Email:     email,
			Limit:     customerRiskSectionLimit,
		})
		if err != nil {
			return out, err
		}
		if res != nil {
			out.AbandonedCartsAvailable = true
			out.AbandonedCarts = mapAbandonedCartRows(res.Rows, nil, nil)
		}
	}
	return out, nil
}
