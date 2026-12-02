package inventorytasks

import (
	"context"
	"time"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// DailyOutRebuilder 是能重建某日 SKU 出库汇总的服务能力。
type DailyOutRebuilder interface {
	RebuildAllDailyOut(ctx context.Context, day time.Time) error
}

// Tasks 交出仓库的夜间汇总循环：每天把前一天出库汇总进 inventory_sku_daily_out。
// 同一天重复执行幂等（先删当日再按流水重算）。
func Tasks(runner DailyOutRebuilder) []lifecycle.BackgroundTask {
	if runner == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "inventory.daily_out",
		Start: func(ctx context.Context) func() {
			return lifecycle.PeriodicTask{
				Interval: time.Hour,
				Round: func(ctx context.Context) {
					// 汇总「昨天」（UTC），避免当天数据仍在变动时反复重算。
					day := time.Now().UTC().AddDate(0, 0, -1)
					if err := runner.RebuildAllDailyOut(ctx, day); err != nil {
						logger.Scene("inventory").Error(err, "SKU 每日出库汇总失败")
					}
				},
			}.Start(ctx)
		},
	}}
}
