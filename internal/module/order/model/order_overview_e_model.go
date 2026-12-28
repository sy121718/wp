package model

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// 阶段 E：订单概览 / 商品概览的聚合。
// 口径纪律：已结算（已完结且有冻结利润）与预估（未完结）分两组，**绝不相加**；
// 成本回读自仓库出库单快照（orders.cost_total），订单模块不直查库存表。

// OrderOverviewRow 是概览里按订单聚合的一行（供订单服务组装概览页）。
type OrderOverviewRow struct {
	OrderID          uint64    `gorm:"column:order_id"`
	OrderNo          string    `gorm:"column:order_no"`
	Status           string    `gorm:"column:status"`
	PaymentMethod    string    `gorm:"column:payment_method"`
	CreatedVia       string    `gorm:"column:created_via"`
	Total            int64     `gorm:"column:total"`
	BaseTotal        int64     `gorm:"column:base_total"`
	ShippingTotal    int64     `gorm:"column:shipping_total"`
	CustomerShipping int64     `gorm:"column:customer_shipping_fee"`
	FXRate           *float64  `gorm:"column:fx_rate"`
	RefundTotal      int64     `gorm:"column:refund_total"`
	CostTotal        int64     `gorm:"column:cost_total"`
	ShipCostTotal    int64     `gorm:"column:ship_cost_total"`
	FeeTotal         int64     `gorm:"column:fee_total"`
	ProfitAmount     int64     `gorm:"column:profit_amount"`
	Frozen           bool      `gorm:"column:frozen"`
	CreateTime       time.Time `gorm:"column:create_time"`
}

// orderOverviewSettled 是「已结算」口径：已完结且已冻结利润。
// orderOverviewOpen 是「预估」口径：已付款 / 已发货但未完结。
func orderOverviewOpen(q *gorm.DB, projectID string, from, to time.Time) *gorm.DB {
	return q.Where("o.project_id = ? AND o.status IN ?", projectID, []string{
		OrderStatusPaid, OrderStatusShipped,
		OrderStatusReadyToShip, OrderStatusPartialShipped, OrderStatusReshipping,
	}).
		Where("o.create_time >= ? AND o.create_time < ?", from, to)
}

const orderOverviewOrderSelect = `o.id AS order_id, o.order_no, o.status, o.payment_method, o.created_via,
       o.total, o.base_total, o.shipping_total, o.customer_shipping_fee, o.fx_rate,
       o.refund_total, o.cost_total, o.ship_cost_total, o.fee_total,
       o.profit_amount, (o.frozen_at IS NOT NULL) AS frozen, o.create_time`

// OverviewOrders 取一组订单行（已结算 / 预估各一档），供概览页在内存中汇总而不逐单回查。
func (m *OrderModel) OverviewOrders(ctx context.Context, projectID string, from, to time.Time, settled bool,
	f OrderOverviewFilter) ([]*OrderOverviewRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	out := make([]*OrderOverviewRow, 0, 64)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table(OrderEntity{}.TableName() + " AS o").Select(orderOverviewOrderSelect)
		if settled {
			q = settledOrders(tx, projectID, OrderStatusCompleted, from, to).Select(orderOverviewOrderSelect)
		} else {
			q = orderOverviewOpen(q, projectID, from, to)
		}
		q = f.Apply(q)
		return q.Order("o.id DESC").Scan(&out).Error
	})
	return out, err
}

// SettledOverviewUnits 与结算金额共用完结时间、冻结状态和筛选范围。
func (m *OrderModel) SettledOverviewUnits(ctx context.Context, projectID string, from, to time.Time, f OrderOverviewFilter) (int64, error) {
	var units int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := f.Apply(settledOrders(tx, projectID, OrderStatusCompleted, from, to))
		return q.Joins("JOIN " + OrderItemEntity{}.TableName() + " AS i ON i.order_id = o.id").
			Select(orderLineUnitsSelect).Scan(&units).Error
	})
	return units, err
}

// OpenOverviewItems 只读估算所用的订单行字段，避免把完整区间的订单 ID 展开成大量绑定参数。
func (m *OrderModel) OpenOverviewItems(ctx context.Context, projectID string, from, to time.Time, f OrderOverviewFilter) ([]*OrderItemEntity, error) {
	var items []*OrderItemEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := f.Apply(orderOverviewOpen(orderSalesItemsJoin(tx), projectID, from, to))
		return q.Select("i.order_id, i.quantity, i.sku_lines").Order("i.order_id, i.id").Scan(&items).Error
	})
	return items, err
}

// OrderOverviewFilter 是订单概览/结算页的订单下钻条件（支付方式 / UTM 来源）；空串表示不过滤。
type OrderOverviewFilter struct {
	PaymentMethod string
	UTMSource     string
}

// Apply 把这组条件加到以 o 为订单别名的查询上。
func (f OrderOverviewFilter) Apply(q *gorm.DB) *gorm.DB {
	if v := strings.TrimSpace(f.PaymentMethod); v != "" {
		q = q.Where("o.payment_method = ?", v)
	}
	if v := strings.TrimSpace(f.UTMSource); v != "" {
		q = q.Where("o.attribution -> 'utm' ->> 'source' = ?", v)
	}
	return q
}

// OverviewFilterOptions 返回订单概览筛选下拉的候选值：工程内出现过的支付方式与 UTM 来源。
func (m *OrderModel) OverviewFilterOptions(ctx context.Context, projectID string) (payments []string, sources []string, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, nil, ErrProjectRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var pays []struct {
			Value string `gorm:"column:value"`
		}
		if perr := tx.Table(OrderEntity{}.TableName()).
			Where("project_id = ? AND payment_method <> ''", projectID).
			Select("DISTINCT payment_method AS value").Order("value").Scan(&pays).Error; perr != nil {
			return perr
		}
		for _, p := range pays {
			payments = append(payments, p.Value)
		}
		var srcs []struct {
			Value string `gorm:"column:value"`
		}
		if serr := tx.Table(OrderEntity{}.TableName()).
			Where("project_id = ? AND COALESCE(attribution -> 'utm' ->> 'source', '') <> ''", projectID).
			Select("DISTINCT attribution -> 'utm' ->> 'source' AS value").Order("value").Scan(&srcs).Error; serr != nil {
			return serr
		}
		for _, s := range srcs {
			sources = append(sources, s.Value)
		}
		return nil
	})
	return payments, sources, err
}

// overviewSalesRowCap 是概览聚合一次取回的行数上限。
// 只供订单概览的金额与毛利拆分使用。商品排行使用完整区间的件数聚合。
const overviewSalesRowCap = 2000

// orderLineMetricsSelect 是订单行三个基础指标的唯一表达式：
// 销量 / 净销售额取 DefaultSalesStatuses 全部订单行，毛利只取已完结且冻结的订单
// 并按行销售额占订单销售额比例分摊冻结利润（未完结订单不计入毛利）。
const orderLineUnitsSelect = `COALESCE(SUM(i.quantity),0) AS units`
const orderLineMetricsSelect = orderLineUnitsSelect + `,
       COALESCE(SUM(i.line_total),0) AS sales,
       COALESCE(SUM(
           CASE WHEN o.status = ? AND o.frozen_at IS NOT NULL AND o.subtotal > 0
               THEN o.profit_amount * i.line_total / o.subtotal ELSE 0 END
       ),0) AS profit`

// ProductSalesRow 是按商品聚合的一行：销量、销售额与毛利（退货件数另查）。
//
// 口径分列、绝不相加：Settled* 只算「已完结且已冻结」的订单（已结算），
// Open* 只算 DefaultSalesStatuses 里除 completed 之外的订单（未完结）；
// Units/Sales 是两者合计，只用于排行展示，不参与已结算/未完结的相加。
type ProductSalesRow struct {
	ProductID     string `gorm:"column:product_id"`
	ProductName   string `gorm:"column:product_name"`
	Units         int64  `gorm:"column:units"`
	Sales         int64  `gorm:"column:sales"`
	Profit        int64  `gorm:"column:profit"`
	SettledUnits  int64  `gorm:"column:settled_units"`
	SettledSales  int64  `gorm:"column:settled_sales"`
	SettledProfit int64  `gorm:"column:settled_profit"`
	OpenUnits     int64  `gorm:"column:open_units"`
	OpenSales     int64  `gorm:"column:open_sales"`
}

// productSettledSplitSelect 在基础指标之外再拆出「已结算 / 未完结」两组列。
// 已结算（settled_*）的条件与毛利、与订单概览的 settledOrders 完全一致：
// status = completed 且 frozen_at IS NOT NULL —— 只有冻结的完结单才算结算，
// 否则页面上「已结算」的销量/销售额会比同组毛利多算未冻结的完结单。
// 未完结（open_*）取 DefaultSalesStatuses 里除 completed 之外的在途单（在途单不会冻结）。
const productSettledSplitSelect = `,
       COALESCE(SUM(CASE WHEN o.status = ? AND o.frozen_at IS NOT NULL
           THEN i.quantity ELSE 0 END),0) AS settled_units,
       COALESCE(SUM(CASE WHEN o.status = ? AND o.frozen_at IS NOT NULL
           THEN i.line_total ELSE 0 END),0) AS settled_sales,
       COALESCE(SUM(
           CASE WHEN o.status = ? AND o.frozen_at IS NOT NULL AND o.subtotal > 0
               THEN o.profit_amount * i.line_total / o.subtotal ELSE 0 END
       ),0) AS settled_profit,
       COALESCE(SUM(CASE WHEN o.status <> ? THEN i.quantity ELSE 0 END),0) AS open_units,
       COALESCE(SUM(CASE WHEN o.status <> ? THEN i.line_total ELSE 0 END),0) AS open_sales`

// ProductSalesByRange 按商品（product_id）聚合销量、销售额与毛利，并拆出已结算/未完结两组。
// 毛利只取**已完结且已冻结**订单的 profit_amount，按本商品行销售额占订单销售额的比例分摊
// （与利润瀑布同源，未完结订单的预估利润不计入毛利排行）。
func (m *OrderModel) ProductSalesByRange(ctx context.Context, projectID string, from, to time.Time,
	limit int, f OrderOverviewFilter) ([]*ProductSalesRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	if limit <= 0 || limit > overviewSalesRowCap {
		limit = overviewSalesRowCap
	}
	out := make([]*ProductSalesRow, 0, 32)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		// 毛利分摊：仅已完结且冻结的订单参与；按行销售额占订单销售额比例分摊冻结利润。
		return f.Apply(orderItemScope(orderSalesItemsJoin(tx), projectID, from, to)).
			Select("i.product_id, MAX(i.product_name) AS product_name, "+
				orderLineMetricsSelect+productSettledSplitSelect,
				OrderStatusCompleted, OrderStatusCompleted, OrderStatusCompleted,
				OrderStatusCompleted, OrderStatusCompleted, OrderStatusCompleted).
			Group("i.product_id").
			Order("sales DESC").Limit(limit).Scan(&out).Error
	})
	return out, err
}

// ProductUnitsRow 仅包含商品排行和维度统计需要的销量快照。
type ProductUnitsRow struct {
	ProductID   string
	ProductName string
	Units       int64
}

// ProductUnitsByRange 按工程和日期聚合，保留区间内全部商品，避免按销售额截断影响件数排名和占比。
func (m *OrderModel) ProductUnitsByRange(ctx context.Context, projectID string, from, to time.Time) ([]*ProductUnitsRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	var out []*ProductUnitsRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return orderItemScope(orderSalesItemsJoin(tx), projectID, from, to).
			Select("i.product_id, MAX(i.product_name) AS product_name, " + orderLineUnitsSelect).
			Group("i.product_id").Scan(&out).Error
	})
	return out, err
}

// VariantSalesRow 是按变体（order_items.variant_id）聚合的一行，供概览的属性维度使用。
type VariantSalesRow struct {
	VariantID string `gorm:"column:variant_id"`
	Units     int64  `gorm:"column:units"`
}

// DimSalesRow 是按一个维度值聚合的一行（分类名 / 品牌名），Key 即维度值。
type DimSalesRow struct {
	Key   string `gorm:"column:dim_key"`
	Units int64  `gorm:"column:units"`
}

// VariantSalesByRange 按变体聚合区间内的销量。
func (m *OrderModel) VariantSalesByRange(ctx context.Context, projectID string, from, to time.Time) ([]*VariantSalesRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}

	out := make([]*VariantSalesRow, 0, 32)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return orderItemScope(orderSalesItemsJoin(tx), projectID, from, to).
			Select("i.variant_id, " + orderLineUnitsSelect).
			Group("i.variant_id").
			Scan(&out).Error
	})
	return out, err
}

// CategorySalesByRange 按订单行的分类快照名聚合（一个商品可属多个分类 → 各分类重复计入）。
func (m *OrderModel) CategorySalesByRange(ctx context.Context, projectID string, from, to time.Time) ([]*DimSalesRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	out := make([]*DimSalesRow, 0, 16)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return orderItemScope(orderSalesItemsJoin(tx), projectID, from, to).
			Joins("CROSS JOIN LATERAL jsonb_array_elements_text(i.category_snapshot) AS c(name)").
			Select("c.name AS dim_key, " + orderLineUnitsSelect).
			Where("c.name <> ''").
			Group("c.name").Scan(&out).Error
	})
	return out, err
}

// BrandSalesByRange 按订单行的品牌快照名聚合（品牌是单值，不重复计入）。
func (m *OrderModel) BrandSalesByRange(ctx context.Context, projectID string, from, to time.Time) ([]*DimSalesRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	out := make([]*DimSalesRow, 0, 16)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return orderItemScope(orderSalesItemsJoin(tx), projectID, from, to).
			Select("i.brand_snapshot AS dim_key, " + orderLineUnitsSelect).
			Where("i.brand_snapshot <> ''").
			Group("i.brand_snapshot").Scan(&out).Error
	})
	return out, err
}

// ReturnedUnitsByProduct 统计区间内已收货退货件数（按商品）。
func (m *OrderModel) ReturnedUnitsByProduct(ctx context.Context, projectID string, from, to time.Time) (map[string]int64, error) {
	out := map[string]int64{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var rows []struct {
			ProductID string `gorm:"column:product_id"`
			Qty       int64  `gorm:"column:qty"`
		}
		if serr := tx.Table(ReturnItemEntity{}.TableName()+" AS ri").
			Joins("JOIN "+ReturnEntity{}.TableName()+" AS r ON r.id = ri.return_id").
			Where("r.project_id = ? AND r.status IN ?", projectID, ReturnedStatuses).
			Where("r.create_time >= ? AND r.create_time < ?", from, to).
			Select("ri.product_id, COALESCE(SUM(ri.received_quantity),0) AS qty").
			Group("ri.product_id").Scan(&rows).Error; serr != nil {
			return serr
		}
		for _, r := range rows {
			out[r.ProductID] = r.Qty
		}
		return nil
	})
	return out, err
}

// TrendSalesRow 是销售趋势的一个时间桶（日出/周出/月出）：销量、净销售额与毛利。
type TrendSalesRow struct {
	Bucket time.Time `gorm:"column:bucket"`
	Units  int64     `gorm:"column:units"`
	Sales  int64     `gorm:"column:sales"`
	Profit int64     `gorm:"column:profit"`
}

// ProductSalesTrendByRange 按时间桶聚合销量 / 净销售额 / 毛利。
// 口径与 ProductSalesByRange 完全一致；grain 只能是 day / week / month（由服务层按区间长度选）。
func (m *OrderModel) ProductSalesTrendByRange(ctx context.Context, projectID, grain string,
	from, to time.Time, f OrderOverviewFilter) ([]*TrendSalesRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	out := make([]*TrendSalesRow, 0, 32)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return f.Apply(orderItemScope(orderSalesItemsJoin(tx), projectID, from, to)).
			Select("date_trunc(?, o.create_time AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS bucket, "+
				orderLineMetricsSelect, grain, OrderStatusCompleted).
			Group("bucket").Order("bucket").Scan(&out).Error
	})
	return out, err
}
