package orderservice

import (
	"context"
	"slices"
	"strconv"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web/actor"
)

// OrderDetailAccess 是三个独立读取权限。分配给我的记录仍按详情口径判断。
type OrderDetailAccess struct {
	All, Pending, Completed bool
}

func (a OrderDetailAccess) Allows(head *orderdto.OrderResp) bool {
	if head == nil {
		return false
	}
	if a.All {
		return true
	}
	if head.FrozenAt != nil {
		return a.Completed && head.Status == ordermodel.OrderStatusCompleted
	}
	return a.Pending && slices.Contains(pendingWorkbenchStatuses, head.Status)
}

type OrderLister interface {
	ListOrders(context.Context, *orderdto.ListOrderReq) (*orderdto.OrderListResp, error)
}

type OrderListScope struct {
	Orders       OrderLister
	Projects     []projectcontract.ProjectResp
	Sites        projectcontract.SiteReader
	Assignments  *assignment.Store
	UserID       uint64
	MineOnly     bool
	DetailAccess OrderDetailAccess
}

// nil 表示不按分配筛选。我的订单即使未装配分配读口，也只允许返回空集合。
func (s OrderListScope) assignedIDs(ctx context.Context) ([]uint64, error) {
	if !s.MineOnly {
		return nil, nil
	}
	if s.Assignments == nil || s.UserID == 0 {
		return []uint64{}, nil
	}
	roles, err := actor.RoleCodes(ctx, strconv.FormatUint(s.UserID, 10))
	if err != nil {
		return nil, err
	}
	keys, err := s.Assignments.VisibleRecordIDs(ctx, "order", s.UserID, roles)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(keys))
	for _, key := range keys {
		if id, err := strconv.ParseUint(key, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// QueryOrderList 按可见工程与分配范围查询，用实际生效的日期和分页生成筛选事实。
func QueryOrderList(ctx context.Context, query *orderdto.OrderListPageQuery, scope OrderListScope) (*orderdto.OrderListResult, error) {
	project := projectcontract.PickSelected(query.Project, scope.Projects)
	page, limit := ListPageParams(query.Page, query.Limit, query.Offset)
	f, defaultWindow, allDates := ResolveOrderListFilter(query, time.Now())
	var sites []projectcontract.SiteResp
	list := &orderdto.OrderListResp{Pagination: pagination.NewPage(0, page, limit)}
	if project != "" {
		ids, err := scope.assignedIDs(ctx)
		if err != nil {
			return nil, err
		}
		list, err = scope.Orders.ListOrders(ctx, &orderdto.ListOrderReq{
			ProjectID: project, IDs: ids, Page: page, Limit: limit,
			Status: f.Status, Keyword: f.Keyword, PaymentMethod: f.PaymentMethod,
			CreatedVia: f.CreatedVia, SourceSiteID: f.SourceSiteID, ProductID: f.ProductID,
			From: f.From, To: f.To,
		})
		if err != nil {
			return nil, err
		}
		f.From, f.To = list.From, list.To
		if scope.Sites != nil {
			sites, err = scope.Sites.ListSites(ctx, project)
			if err != nil {
				logger.Scene("order").With("projectId", project).With("err", err).Warn("站点列表读取失败，订单列表不显示站点选项")
				sites = nil
			}
		}
	}
	rows := make([]orderdto.OrderListRow, 0, len(list.List))
	for _, o := range list.List {
		viaKey, viaFallback := orderenums.CreatedViaLabel(o.CreatedVia)
		rows = append(rows, orderdto.OrderListRow{OrderResp: o, DetailAllowed: scope.DetailAccess.Allows(o), CreatedViaLabel: orderdto.StatusLabelFact{Key: viaKey, Fallback: viaFallback}})
	}
	var tabs []orderdto.StatusTabResp
	for _, value := range OrderStatuses() {
		count := list.Counts[value]
		if value == "" {
			count = list.CountsAll
		}
		tabs = append(tabs, orderdto.StatusTabResp{Value: value, Count: count, Selected: value == f.Status})
	}
	params := map[string]string{
		"project": project, "limit": strconv.Itoa(list.Pagination.Limit),
		"keyword": f.Keyword, "paymentMethod": f.PaymentMethod, "createdVia": f.CreatedVia,
		"sourceSiteId": f.SourceSiteID, "productId": f.ProductID, "to": f.To,
	}
	if allDates {
		params["allDates"] = "1"
	} else if f.From == "" && f.To == "" && !defaultWindow {
		// 手动清空日期也表示不限时间，翻页时不能重新套用默认窗口。
		params["preset"] = "custom"
	}
	for key, value := range params {
		if value == "" {
			delete(params, key)
		}
	}
	return &orderdto.OrderListResult{TrackingEnabled: list.TrackingEnabled,
		Projects: scope.Projects, SelectedProject: project, Sites: sites, MineOnly: scope.MineOnly,
		Orders: rows, Pagination: list.Pagination,
		StatusTabs: tabs, OrderStatusLabels: OrderStatusFacts(list.List),
		// 完结、取消、退款均有独立流程。提交时仍逐单锁定并验证状态机。
		BulkStatusOptions: []string{ordermodel.OrderStatusPaid, ordermodel.OrderStatusShipped},
		CreatedViaValues:  slices.Clone(createdViaValues), CreatedViaLabels: CreatedViaFacts(),
		Filter: f, FilterParams: params, DefaultDateWindow: defaultWindow, AllDates: allDates,
		HasFilter: HasUserOrderFilter(f, defaultWindow, allDates) || params["preset"] != "",
	}, nil
}

func OrderStatuses() []string {
	return []string{"", ordermodel.OrderStatusPending, ordermodel.OrderStatusPaid, ordermodel.OrderStatusShipped,
		ordermodel.OrderStatusCompleted, "returned", ordermodel.OrderStatusRefunded, ordermodel.OrderStatusCancelled, ordermodel.OrderStatusFailed}
}

func OrderStatusFacts(orders []*orderdto.OrderResp) map[string]orderdto.StatusLabelFact {
	statuses := append(OrderStatuses(), shippingWorkbenchStatuses...)
	for _, o := range orders {
		if o != nil && o.Status != "" {
			statuses = append(statuses, o.Status)
		}
	}
	facts := make(map[string]orderdto.StatusLabelFact, len(statuses))
	for _, status := range statuses {
		key, fallback := orderenums.OrderStatusLabel(status)
		facts[status] = orderdto.StatusLabelFact{Key: key, Fallback: fallback}
	}
	return facts
}

var createdViaValues = []string{"", "checkout", "admin", "api"}

func CreatedViaFacts() map[string]orderdto.StatusLabelFact {
	facts := make(map[string]orderdto.StatusLabelFact, len(createdViaValues))
	for _, via := range createdViaValues {
		key, fallback := orderenums.CreatedViaLabel(via)
		facts[via] = orderdto.StatusLabelFact{Key: key, Fallback: fallback}
	}
	return facts
}
