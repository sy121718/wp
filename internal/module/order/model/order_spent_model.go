package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/i18n"
	"go_wp/pkg/rls"
)

// 退货收件不代表已退钱。未冻结只读退款费用，冻结后只读更正过的主币退款快照；
// 完结后的独立退款调整另计，三者都不再叠加退货申请金额。
const orderNetTotalSQLExpr = `GREATEST(` + baseRevenueSQL + `
 - CASE WHEN o.frozen_at IS NOT NULL THEN o.refund_total ELSE COALESCE((
 SELECT SUM(f.base_amount) FROM order_fees f
 WHERE f.project_id=o.project_id AND f.order_id=o.id AND f.kind='refund'),0) END
 - COALESCE((SELECT SUM(a.base_amount) FROM order_post_adjustments a
 WHERE a.project_id=o.project_id AND a.order_id=o.id AND a.kind='refund'),0),0)`

// 未固化基准的外币旧单可能把原币当成主币，拒绝整组，不能把不可信金额当零消费。
const invalidFXSQL = `(UPPER(COALESCE(NULLIF(TRIM(o.fx_base_code),''), TRIM(o.currency))) <> ?
 OR (UPPER(TRIM(o.currency)) <> UPPER(COALESCE(NULLIF(TRIM(o.fx_base_code),''), TRIM(o.currency))) AND COALESCE(o.fx_rate,0)<=0))`

var errMissingSnapshot = errors.New("订单缺少可核对的主币快照")

var errMissingPaymentTime = errors.New("已成交订单缺少可核对的支付时间")

// MembershipPurchaseStatsRow 是相同支付窗口内的净消费事实。零净额订单保留账号行，
// 但不计有效订单数，供会员域区分合法零消费与查询失败。
type MembershipPurchaseStatsRow struct {
	WindowDays int
	UserID     uint64
	Amount     int64
	Orders     int64
}

// MembershipPurchaseStatsTx 一次读取所有窗口；退款归回原支付订单，不以申请退货代替退款。
// 窗口按支付时点 [asOf-days*24h, asOf) 判断，缺失支付时间或主币快照时整批拒绝。
func (m *OrderModel) MembershipPurchaseStatsTx(ctx context.Context, tx *gorm.DB, projectID string, windows []int, asOf time.Time, userIDs []uint64) ([]MembershipPurchaseStatsRow, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	if len(windows) == 0 {
		return []MembershipPurchaseStatsRow{}, nil
	}
	values := make([]string, len(windows))
	args := make([]any, len(windows))
	for i, days := range windows {
		values[i] = "(?::integer)"
		args[i] = days
	}
	purchases := tx.WithContext(ctx).Table("orders AS o").Select("o.user_id,o.paid_at,"+orderNetTotalSQLExpr+" AS amount,"+invalidFXSQL+" AS invalid_fx", strings.ToUpper(strings.TrimSpace(i18n.GetDefaultCurrency()))).
		Where("o.project_id=? AND o.user_id IS NOT NULL AND o.user_id>0", projectID).Where("o.status IN ?", DefaultSalesStatuses)
	if len(userIDs) > 0 {
		purchases = purchases.Where("o.user_id IN ?", userIDs)
	}
	query := tx.WithContext(ctx).Table("(VALUES "+strings.Join(values, ",")+") AS w(days)", args...).
		Select("w.days AS window_days,p.user_id,SUM(p.amount) AS amount,COUNT(*) FILTER (WHERE p.amount>0) AS orders,BOOL_OR(p.invalid_fx) AS invalid_fx,BOOL_OR(p.paid_at IS NULL) AS missing_payment_time").
		Joins("JOIN (?) AS p ON p.paid_at IS NULL OR (p.paid_at<CAST(? AS timestamptz) AND (w.days=0 OR p.paid_at>=CAST(? AS timestamptz)-w.days*INTERVAL '24 hours'))", purchases, asOf, asOf).
		Group("w.days,p.user_id").Order("w.days,p.user_id")

	var rows []struct {
		MembershipPurchaseStatsRow
		InvalidFX          bool
		MissingPaymentTime bool
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]MembershipPurchaseStatsRow, 0, len(rows))
	for _, row := range rows {
		if row.InvalidFX {
			return nil, errMissingSnapshot
		}
		if row.MissingPaymentTime {
			return nil, errMissingPaymentTime
		}
		result = append(result, row.MembershipPurchaseStatsRow)
	}
	return result, nil
}

const spentTotalsSelect = "o.user_id, COALESCE(SUM(" + orderNetTotalSQLExpr + "), 0) AS amount, BOOL_OR(" + invalidFXSQL + ") AS invalid_fx"

func (m *OrderModel) SpentTotalsByProject(ctx context.Context, projectID string) (map[uint64]int64, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (map[uint64]int64, error) { return m.SpentTotalsByProjectTx(ctx, tx, projectID) })
}

func (m *OrderModel) SpentTotalsByProjectTx(ctx context.Context, tx *gorm.DB, projectID string) (map[uint64]int64, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var rows []struct {
		UserID    uint64
		Amount    int64
		InvalidFX bool `gorm:"column:invalid_fx"`
	}
	err := tx.WithContext(ctx).Table(OrderEntity{}.TableName()+" AS o").
		Select(spentTotalsSelect, strings.ToUpper(strings.TrimSpace(i18n.GetDefaultCurrency()))).
		Where("o.project_id = ?", projectID).
		Where("o.user_id IS NOT NULL").
		Where("o.status = ANY(string_to_array(?, ',')::text[])", strings.Join(DefaultSalesStatuses, ",")).
		Group("o.user_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	totals := make(map[uint64]int64, len(rows))
	for _, r := range rows {
		if r.InvalidFX {
			return nil, errMissingSnapshot
		}
		if r.UserID != 0 {
			totals[r.UserID] = r.Amount
		}
	}
	return totals, nil
}
