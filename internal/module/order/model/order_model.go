package model

import (
	"context"
	"errors"
	"fmt"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/i18n"
	"go_wp/pkg/rls"
)

const (
	OrderStatusPending   = "pending"
	OrderStatusPaid      = "paid"
	OrderStatusShipped   = "shipped"
	OrderStatusCompleted = "completed"
	OrderStatusCancelled = "cancelled"
	OrderStatusRefunded  = "refunded"

	// 阶段 E 履约中间态：分包待出库 / 部分已发 / 补发中。
	OrderStatusReadyToShip    = "ready_to_ship"
	OrderStatusPartialShipped = "partial_shipped"
	OrderStatusReshipping     = "reshipping"
	OrderStatusFailed         = "failed"
)

const (
	CreatedViaCheckout = "checkout"
	CreatedViaAdmin    = "admin"
	CreatedViaAPI      = "api"
)

const (
	OperatorTypeAdmin    = "admin"
	OperatorTypeSystem   = "system"
	OperatorTypeCustomer = "customer"
)

const (
	ReserveStatusReserved = "reserved"
	ReserveStatusFailed   = "failed"
	ReserveStatusNone     = "none"
)

type OrderEntity struct {
	TaxSnapshot       json.RawMessage `gorm:"column:tax_snapshot;default:'{}'"`
	TaxAddedTotal     int64           `gorm:"column:tax_added_total"`
	PricesIncludeTax  bool            `gorm:"column:prices_include_tax"`
	NetSubtotal       int64           `gorm:"column:net_subtotal"`
	OriginalRefundRef string          `gorm:"column:original_refund_ref"`
	ID                uint64          `gorm:"column:id;primaryKey"`
	ProjectID         string          `gorm:"column:project_id"`
	CheckoutActorHash string          `gorm:"column:checkout_actor_hash"`
	HasBenefitFact    *bool           `gorm:"column:has_benefit_fact"`
	SourceSiteID      *string         `gorm:"column:source_site_id"`
	SourceDomain      string          `gorm:"column:source_domain"`
	OrderNo           string          `gorm:"column:order_no"`
	Status            string          `gorm:"column:status"`
	UserID            *uint64         `gorm:"column:user_id"`
	CustomerEmail     string          `gorm:"column:customer_email"`
	CustomerName      string          `gorm:"column:customer_name"`
	CustomerPhone     string          `gorm:"column:customer_phone"`
	Currency          string          `gorm:"column:currency"`
	Subtotal          int64           `gorm:"column:subtotal"`
	DiscountTotal     int64           `gorm:"column:discount_total"`

	MembershipDiscountTotal int64 `gorm:"column:membership_discount_total"`
	ShippingTotal           int64 `gorm:"column:shipping_total"`
	TaxTotal                int64 `gorm:"column:tax_total"`
	Total                   int64 `gorm:"column:total"`

	// 阶段 E 快照：币种/汇率、成本与利润、费用与退款、冻结与设置快照（金额均分，主币种）。
	FXRateID                 *int64     `gorm:"column:fx_rate_id"`
	BaseTotal                int64      `gorm:"column:base_total"`
	CustomerShippingFee      int64      `gorm:"column:customer_shipping_fee"`
	BaseCustomerShippingFee  int64      `gorm:"column:base_customer_shipping_fee"`
	DiscountAmount           int64      `gorm:"column:discount_amount"`
	CostTotal                int64      `gorm:"column:cost_total"`
	ShipCostTotal            int64      `gorm:"column:ship_cost_total"`
	FeeTotal                 int64      `gorm:"column:fee_total"`
	RefundTotal              int64      `gorm:"column:refund_total"`
	ProfitAmount             int64      `gorm:"column:profit_amount"`
	ProfitIsEstimated        bool       `gorm:"column:profit_is_estimated"`
	FrozenAt                 *time.Time `gorm:"column:frozen_at"`
	ReturnWindowDaysSnapshot int        `gorm:"column:return_window_days_snapshot"`
	ShipName                 string     `gorm:"column:ship_name"`
	ShipPhone                string     `gorm:"column:ship_phone"`
	ShipProvince             string     `gorm:"column:ship_province"`
	ShipCity                 string     `gorm:"column:ship_city"`
	ShipDistrict             string     `gorm:"column:ship_district"`
	ShipAddress              string     `gorm:"column:ship_address"`
	ShipZip                  string     `gorm:"column:ship_zip"`

	ShipCountry        string     `gorm:"column:ship_country"`
	BillName           string     `gorm:"column:bill_name"`
	BillPhone          string     `gorm:"column:bill_phone"`
	BillProvince       string     `gorm:"column:bill_province"`
	BillCity           string     `gorm:"column:bill_city"`
	BillDistrict       string     `gorm:"column:bill_district"`
	BillAddress        string     `gorm:"column:bill_address"`
	BillZip            string     `gorm:"column:bill_zip"`
	BillCountry        string     `gorm:"column:bill_country"`
	PaymentMethod      string     `gorm:"column:payment_method"`
	PaymentMethodTitle string     `gorm:"column:payment_method_title"`
	TransactionID      string     `gorm:"column:transaction_id"`
	PaidAt             *time.Time `gorm:"column:paid_at"`
	CompletedAt        *time.Time `gorm:"column:completed_at"`
	CreatedVia         string     `gorm:"column:created_via"`
	IPAddress          string     `gorm:"column:ip_address"`
	UserAgent          string     `gorm:"column:user_agent"`

	Attribution     json.RawMessage `gorm:"column:attribution;type:jsonb;not null"`
	DiscountDetails json.RawMessage `gorm:"column:discount_details;not null"`

	AdminNote    string    `gorm:"column:admin_note"`
	RequestID    string    `gorm:"column:request_id"`
	Remark       string    `gorm:"column:remark"`
	CancelReason string    `gorm:"column:cancel_reason"`
	CreateBy     uint64    `gorm:"column:create_by"`
	CreateTime   time.Time `gorm:"column:create_time"`
	UpdateTime   time.Time `gorm:"column:update_time"`

	FXRate     *string `gorm:"column:fx_rate"`
	FXBaseCode string  `gorm:"column:fx_base_code"`

	CarrierID   *string    `gorm:"column:carrier_id"`
	CarrierName string     `gorm:"column:carrier_name"`
	TrackingNo  string     `gorm:"column:tracking_no"`
	ShippedAt   *time.Time `gorm:"column:shipped_at"`

	ReserveStatus string `gorm:"column:reserve_status;default:reserved"`
	FulfillError  string `gorm:"column:fulfill_error"`
}

func (OrderEntity) TableName() string { return "orders" }

// OrderSourceSiteNone 表示按无来源站点（source_site_id IS NULL，如后台手工建单）筛选。
const OrderSourceSiteNone = "none"

type OrderFilter struct {
	ProjectID     string
	Status        string
	UserID        *uint64
	CustomerEmail string
	Keyword       string
	PaymentMethod string

	CreatedVia string
	// SourceSiteID 非空时按来源站点筛选："none" 匹配 source_site_id IS NULL，其余按合法 UUID 精确匹配。
	SourceSiteID string
	// ProductID 非空时只取含该商品订单行的订单。
	ProductID string
	// Statuses 非空时按多状态筛选（如已成交口径）；与单值 Status 互斥，优先。
	Statuses    []string
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	// IDs 非 nil 时只查这些订单；空切片表示没有任何可见订单。
	IDs []uint64
}

type OrderModel struct{ db *gorm.DB }

func NewOrderModel(db *gorm.DB) *OrderModel { return &OrderModel{db: db} }

func (m *OrderModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&OrderEntity{})
}

func (m *OrderModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func ensureOrderJSONDefaults(e *OrderEntity) {
	if e == nil {
		return
	}
	if len(e.Attribution) == 0 {
		e.Attribution = json.RawMessage("{}")
	}
	if len(e.TaxSnapshot) == 0 {
		e.TaxSnapshot = json.RawMessage("{}")
	}
	if len(e.DiscountDetails) == 0 {
		e.DiscountDetails = json.RawMessage("[]")
	}
	if strings.TrimSpace(e.ReserveStatus) == "" {
		e.ReserveStatus = ReserveStatusReserved
	}
}

func (m *OrderModel) Create(ctx context.Context, e *OrderEntity) (err error) {
	ensureOrderJSONDefaults(e)
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderEntity{}).Create(e).Error
	})
}

func (m *OrderModel) CreateTx(ctx context.Context, tx *gorm.DB, e *OrderEntity) (err error) {
	if err = rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	ensureOrderJSONDefaults(e)
	return tx.WithContext(ctx).Model(&OrderEntity{}).Create(e).Error
}

func (m *OrderModel) GetByID(ctx context.Context, id uint64, projectID string) (e *OrderEntity, err error) {
	e = &OrderEntity{}
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderEntity{}).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

// LocateProjectID 在单个事务内按候选工程切换作用域并只读 project_id 投影定位订单所属工程。
func (m *OrderModel) LocateProjectID(ctx context.Context, id uint64, projectIDs []string) (string, error) {
	if id == 0 {
		return "", nil
	}
	return rls.LocateProject(ctx, m.db, projectIDs, func(tx *gorm.DB, projectID string) (bool, error) {
		var pid string
		qerr := tx.Model(&OrderEntity{}).Select("project_id").Where("id = ? AND project_id = ?", id, projectID).Take(&pid).Error
		if errors.Is(qerr, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return pid != "", qerr
	})
}

func (m *OrderModel) GetByIDForUser(ctx context.Context, projectID string, id uint64, userID uint64) (e *OrderEntity, err error) {
	e = &OrderEntity{}
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderEntity{}).
			Where("id = ? AND user_id = ? AND project_id = ?", id, userID, projectID).First(e).Error
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *OrderModel) LockByIDTx(ctx context.Context, tx *gorm.DB, projectID string, id uint64) (e *OrderEntity, err error) {
	if strings.TrimSpace(projectID) != "" {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return nil, serr
		}
	}
	e = &OrderEntity{}
	q := tx.WithContext(ctx).Model(&OrderEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)
	if strings.TrimSpace(projectID) != "" {
		q = q.Where("project_id = ?", projectID)
	}
	if err = q.First(e).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *OrderModel) GetByNo(ctx context.Context, projectID string, orderNo string) (e *OrderEntity, err error) {
	e = &OrderEntity{}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderEntity{}).Where("project_id = ? AND order_no = ?", projectID, orderNo).First(e).Error
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *OrderModel) GetByRequestID(ctx context.Context, projectID string, requestID string) (e *OrderEntity, err error) {
	if strings.TrimSpace(requestID) == "" {
		return nil, nil
	}
	e = &OrderEntity{}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		// 显式带上 request_id <> '' 匹配部分唯一索引 uk_orders_request_id。
		return tx.Model(&OrderEntity{}).Where("request_id <> '' AND project_id = ? AND request_id = ?", projectID, requestID).First(e).Error
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *OrderModel) List(ctx context.Context, f OrderFilter, resolve pagination.Range) (list []*OrderEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return m.listLocked(tx, f, resolve, &list, &total)
	})
	return list, total, err
}

const (
	orderReturnedWhereSQL = "EXISTS (SELECT 1 FROM order_returns r WHERE r.order_id = orders.id AND r.project_id = orders.project_id AND r.status NOT IN ('cancelled', 'rejected') AND r.service_type IN ('return_refund', 'exchange'))"
	orderRefundedWhereSQL = "(orders.status = 'refunded' OR orders.refund_total > 0 OR EXISTS (SELECT 1 FROM order_returns r WHERE r.order_id = orders.id AND r.project_id = orders.project_id AND r.status IN ('received', 'completed') AND r.refund_amount > 0))"
)

func filterOrderSourceSite(q *gorm.DB, sourceSiteID string) *gorm.DB {
	if sid := strings.TrimSpace(sourceSiteID); sid != "" {
		if strings.EqualFold(sid, OrderSourceSiteNone) {
			q = q.Where("source_site_id IS NULL")
		} else if parsed, err := uuid.Parse(sid); err == nil {
			q = q.Where("source_site_id = ?", parsed.String())
		} else {
			// 非法 UUID 不可能命中任何合法 source_site_id，避免 PostgreSQL 报 uuid 语法错误。
			q = q.Where("1 = 0")
		}
	}
	return q
}

func (m *OrderModel) listLocked(tx *gorm.DB, f OrderFilter, resolve pagination.Range, list *[]*OrderEntity, total *int64) error {
	q := tx.Model(&OrderEntity{}).Where("project_id = ?", f.ProjectID)
	if f.IDs != nil {
		if len(f.IDs) == 0 {
			return nil
		}
		q = q.Where("id IN ?", f.IDs)
	}
	if len(f.Statuses) > 0 {
		q = q.Where("status IN ?", f.Statuses)
	} else if f.Status != "" {
		switch f.Status {
		case OrderStatusPaid:
			q = q.Where("status IN ?", []string{OrderStatusPaid, OrderStatusReadyToShip})
		case OrderStatusShipped:
			q = q.Where("status IN ?", []string{OrderStatusShipped, OrderStatusPartialShipped, OrderStatusReshipping})
		case "returned":
			q = q.Where(orderReturnedWhereSQL)
		case OrderStatusRefunded:
			q = q.Where(orderRefundedWhereSQL)
		default:
			q = q.Where("status = ?", f.Status)
		}
	}
	if f.UserID != nil {
		q = q.Where("user_id = ?", *f.UserID)
	}
	if em := strings.TrimSpace(f.CustomerEmail); em != "" {
		q = q.Where("LOWER(customer_email) = LOWER(?)", em)
	}
	if f.PaymentMethod != "" {
		q = q.Where("payment_method = ?", f.PaymentMethod)
	}
	if f.CreatedVia != "" {
		q = q.Where("created_via = ?", f.CreatedVia)
	}
	q = filterOrderSourceSite(q, f.SourceSiteID)
	if pid := strings.TrimSpace(f.ProductID); pid != "" {
		q = q.Where("EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = orders.id AND i.product_id = ?)", pid)
	}
	if f.CreatedFrom != nil {
		q = q.Where("create_time >= ?", *f.CreatedFrom)
	}
	if f.CreatedTo != nil {
		q = q.Where("create_time <= ?", *f.CreatedTo)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("order_no ILIKE ? OR customer_email ILIKE ? OR customer_name ILIKE ? "+
			"OR tracking_no ILIKE ? OR carrier_name ILIKE ?", like, like, like, like, like)
	}
	if err := q.Count(total).Error; err != nil {
		return err
	}
	offset, limit := resolve(*total)
	return q.Omit("attribution").Order("id DESC").Offset(offset).Limit(limit).Find(list).Error
}

var ErrProjectRequired = errors.New("order: 需要显式工程作用域")

func (m *OrderModel) ListPendingCreatedBefore(ctx context.Context, projectID string, cutoff time.Time, limit int) (list []*OrderEntity, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderEntity{}).
			Where("project_id = ? AND status = ? AND create_time < ?", projectID, OrderStatusPending, cutoff).
			Order("create_time ASC").Limit(limit).Find(&list).Error
	})
	return list, err
}

type PendingShipFilter struct {
	ProjectID string
	Keyword   string
}

func (m *OrderModel) ListPendingShipPage(ctx context.Context, f PendingShipFilter, resolve pagination.Range) (list []*OrderEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&OrderEntity{}).
			Where("project_id = ? AND status IN ?", f.ProjectID, []string{OrderStatusPaid, OrderStatusPartialShipped})
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("(order_no ILIKE ? OR customer_name ILIKE ?)", like, like)
		}
		q = q.Where(pendingShipRemainingSQL)
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		offset, limit := resolve(total)
		return q.Omit("attribution").Order("create_time ASC").
			Offset(offset).Limit(limit).Find(&list).Error
	})
	return list, total, err
}

const pendingShipRemainingSQL = "(SELECT COALESCE(SUM(oi.quantity), 0) FROM order_items AS oi WHERE oi.order_id = orders.id)" +
	" > (SELECT COALESCE(SUM(si.quantity), 0) FROM order_shipment_items AS si" +
	" JOIN order_shipments AS sh ON sh.id = si.shipment_id WHERE sh.order_id = orders.id AND sh.project_id=orders.project_id)" +
	" + (SELECT COALESCE(SUM(pi.quantity), 0) FROM order_package_plan_items pi JOIN order_package_plans p" +
	" ON p.id=pi.package_plan_id AND p.project_id=pi.project_id WHERE p.order_id=orders.id AND p.project_id=orders.project_id AND p.status <> 'cancelled')"

func (m *OrderModel) CountByStatus(ctx context.Context, projectID string, ids []uint64) (counts map[string]int64, err error) {
	var rows []struct {
		Status string `gorm:"column:status"`
		N      int64  `gorm:"column:n"`
	}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&OrderEntity{}).Select("status, COUNT(*) AS n").Where("project_id = ?", projectID)
		if ids != nil {
			if len(ids) == 0 {
				return nil
			}
			q = q.Where("id IN ?", ids)
		}
		return q.Group("status").Scan(&rows).Error
	}); err != nil {
		return nil, err
	}
	counts = make(map[string]int64, len(rows))
	for _, r := range rows {
		counts[r.Status] = r.N
	}
	return counts, nil
}

// CountStatusBuckets 统计统一状态筛选条各桶计数，以及独立的总订单数。
// returned/refunded 与 shipped/completed 允许重叠，因此 totalAll 单独按 COUNT(*) 计算。
func (m *OrderModel) CountStatusBuckets(ctx context.Context, projectID string, ids []uint64, sourceSiteID string) (totalAll int64, counts map[string]int64, err error) {
	counts = make(map[string]int64, 8)
	if ids != nil && len(ids) == 0 {
		return 0, counts, nil
	}
	var row struct {
		TotalAll  int64 `gorm:"column:total_all"`
		Pending   int64 `gorm:"column:pending"`
		Paid      int64 `gorm:"column:paid"`
		Shipped   int64 `gorm:"column:shipped"`
		Completed int64 `gorm:"column:completed"`
		Returned  int64 `gorm:"column:returned"`
		Refunded  int64 `gorm:"column:refunded"`
		Cancelled int64 `gorm:"column:cancelled"`
		Failed    int64 `gorm:"column:failed"`
	}
	selectSQL := "COUNT(*) AS total_all, " +
		"COUNT(*) FILTER (WHERE orders.status = 'pending') AS pending, " +
		"COUNT(*) FILTER (WHERE orders.status IN ('paid', 'ready_to_ship')) AS paid, " +
		"COUNT(*) FILTER (WHERE orders.status IN ('shipped', 'partial_shipped', 'reshipping')) AS shipped, " +
		"COUNT(*) FILTER (WHERE orders.status = 'completed') AS completed, " +
		"COUNT(*) FILTER (WHERE " + orderReturnedWhereSQL + ") AS returned, " +
		"COUNT(*) FILTER (WHERE " + orderRefundedWhereSQL + ") AS refunded, " +
		"COUNT(*) FILTER (WHERE orders.status = 'cancelled') AS cancelled, " +
		"COUNT(*) FILTER (WHERE orders.status = 'failed') AS failed"
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&OrderEntity{}).Select(selectSQL).Where("orders.project_id = ?", projectID)
		if ids != nil {
			q = q.Where("orders.id IN ?", ids)
		}
		return filterOrderSourceSite(q, sourceSiteID).Scan(&row).Error
	}); err != nil {
		return 0, nil, err
	}
	counts[OrderStatusPending] = row.Pending
	counts[OrderStatusPaid] = row.Paid
	counts[OrderStatusShipped] = row.Shipped
	counts[OrderStatusCompleted] = row.Completed
	counts["returned"] = row.Returned
	counts[OrderStatusRefunded] = row.Refunded
	counts[OrderStatusCancelled] = row.Cancelled
	counts[OrderStatusFailed] = row.Failed
	return row.TotalAll, counts, nil
}

// DefaultSalesStatuses 是「已成交」口径：销售额、客户增长、日报等所有
// 按成交统计的查询共用这一份，不许各自写一份。
var DefaultSalesStatuses = []string{
	OrderStatusPaid, OrderStatusReadyToShip, OrderStatusPartialShipped,
	OrderStatusShipped, OrderStatusReshipping, OrderStatusCompleted,
}

type CustomerOrderSummaryRow struct {
	InvalidFX       bool
	OrderCount      int64      `gorm:"column:order_count"`
	PaidOrderCount  int64      `gorm:"column:paid_order_count"`
	TotalAmount     int64      `gorm:"column:total_amount"`
	LastOrderID     *uint64    `gorm:"column:last_order_id"`
	LastOrderNo     *string    `gorm:"column:last_order_no"`
	LastOrderStatus *string    `gorm:"column:last_order_status"`
	LastOrderTime   *time.Time `gorm:"column:last_order_time"`
}

func selectExpr(tx *gorm.DB, expr string, args ...any) *gorm.DB {
	if n := strings.Count(expr, "?"); n != len(args) {
		panic(fmt.Sprintf("order/model: 列表达式含 %d 个 ? 但有 %d 个实参（必须相等）：%s", n, len(args), expr))
	}
	return tx.Select(expr, args...)
}

const customerOrderSummarySelect = "w.invalid_fx AS invalid_fx, COALESCE(w.order_count, 0) AS order_count, " +
	"COALESCE(w.paid_order_count, 0) AS paid_order_count, " +
	"COALESCE(w.total_amount, 0) AS total_amount, " +
	"w.id AS last_order_id, w.order_no AS last_order_no, " +
	"w.status AS last_order_status, w.create_time AS last_order_time"

const customerOrderSummaryInnerSelect = "o.id, o.order_no, o.status, o.create_time, " +
	"COUNT(*) OVER () AS order_count, " +
	"COUNT(*) FILTER (WHERE o.status = ANY(string_to_array(?, ',')::text[])) OVER () AS paid_order_count, " +
	"BOOL_OR(" + invalidFXSQL + ") FILTER (WHERE o.status = ANY(string_to_array(?, ',')::text[])) OVER () AS invalid_fx, " +
	"COALESCE(SUM(" + orderNetTotalSQLExpr + ") FILTER (WHERE o.status = ANY(string_to_array(?, ',')::text[])) OVER (), 0) AS total_amount"

func (m *OrderModel) SummaryByUser(ctx context.Context, projectID string, userID uint64) (row CustomerOrderSummaryRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {

		inner := tx.Table(OrderEntity{}.TableName()+" AS o").
			Select(customerOrderSummaryInnerSelect,

				strings.Join(DefaultSalesStatuses, ","),
				strings.ToUpper(strings.TrimSpace(i18n.GetDefaultCurrency())), strings.Join(DefaultSalesStatuses, ","),
				strings.Join(DefaultSalesStatuses, ",")).
			Where("o.project_id = ?", projectID).
			Where("o.user_id = ?", userID).
			Order("o.id DESC").
			Limit(1)

		return tx.Table("(SELECT 1) AS anchor").
			Select(customerOrderSummarySelect).
			Joins("LEFT JOIN (?) AS w ON TRUE", inner).
			Scan(&row).Error
	})
	if err == nil && row.InvalidFX {
		return CustomerOrderSummaryRow{}, errMissingSnapshot
	}
	return row, err
}

func (m *OrderModel) ListByStatus(ctx context.Context, projectID, status string) (list []*OrderEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OrderEntity{}).
			Where("project_id = ? AND status = ?", projectID, status).
			Order("create_time ASC").Find(&list).Error
	})
	return list, err
}
