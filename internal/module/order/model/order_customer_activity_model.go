package model

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// OrderCustomerActivityRow 是客户活跃度分析里一个客户的原始事实：
// 统计区间内的订单数 + 截至观察日的首末单时刻 + 观察当月 / 上一自然月是否下过单。
type OrderCustomerActivityRow struct {
	UserID           int64     `gorm:"column:user_id"`
	RangeOrders      int64     `gorm:"column:range_orders"`
	FirstAt          time.Time `gorm:"column:first_at"`
	LastAt           time.Time `gorm:"column:last_at"`
	OrderedObsMonth  bool      `gorm:"column:ordered_obs_month"`
	OrderedPrevMonth bool      `gorm:"column:ordered_prev_month"`
}

// CustomerActivityRows 取区间内下过单的客户的活跃事实。
// 口径：区间订单数只看 from..to，首末单与月活跃标记看截至观察日的历史（观察点 = 区间末日）。
func (m *OrderModel) CustomerActivityRows(ctx context.Context, projectID string, from, to time.Time,
	obsMonth, prevMonth string, statuses []string) ([]*OrderCustomerActivityRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	out := make([]*OrderCustomerActivityRow, 0, 64)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		orders := OrderEntity{}.TableName() + " AS o"
		statusesText := salesStatusesText(statuses)
		ranged := tx.Table(orders).
			Select("o.user_id, COUNT(*) AS range_orders").
			Where("o.project_id = ?", projectID).
			Where("o.create_time >= ?", from).
			Where("o.create_time < ?", to).
			Where("o.status = ANY(string_to_array(?, ',')::text[])", statusesText).
			Where("o.user_id IS NOT NULL").
			Group("o.user_id")
		hist := tx.Table(orders).
			Select("o.user_id, MIN(o.create_time) AS first_at, MAX(o.create_time) AS last_at, "+
				"BOOL_OR(to_char(o.create_time AT TIME ZONE 'UTC', 'YYYY-MM') = ?) AS ordered_obs_month, "+
				"BOOL_OR(to_char(o.create_time AT TIME ZONE 'UTC', 'YYYY-MM') = ?) AS ordered_prev_month",
				obsMonth, prevMonth).
			Where("o.create_time < ?", to).
			Where("o.project_id = ?", projectID).
			Where("o.status = ANY(string_to_array(?, ',')::text[])", statusesText).
			Where("o.user_id IS NOT NULL").
			Group("o.user_id")
		return tx.Table("(?) AS r", ranged).
			Joins("JOIN (?) AS h ON h.user_id = r.user_id", hist).
			Select("r.user_id, r.range_orders, h.first_at, h.last_at, h.ordered_obs_month, h.ordered_prev_month").
			Scan(&out).Error
	})
	return out, err
}
