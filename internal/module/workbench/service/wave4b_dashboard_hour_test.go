package service

import (
	"testing"
	"time"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/utils"
)

func TestWave4BShiftTrendBucketKeyHourUsesLayoutHour(t *testing.T) {
	got := shiftTrendBucketKey("2026-10-04T09:00", 1, trendGranularityHour)
	if got != "2026-10-05T09:00" {
		t.Fatalf("小时桶平移错误: got=%q want=%q (layout=%q)", got, "2026-10-05T09:00", utils.LayoutHour)
	}
	points := buildTrend(
		map[string]*workbenchdto.OverviewTrendPoint{"2026-10-05T09:00": {Day: "2026-10-05T09:00", Orders: 3}},
		map[string]int64{"2026-10-05T09:00": 10},
		map[string]*workbenchdto.OverviewTrendPoint{"2026-10-04T09:00": {Day: "2026-10-04T09:00", Orders: 2}},
		map[string]int64{"2026-10-04T09:00": 7},
		1,
		trendGranularityHour,
	)
	if len(points) != 1 || points[0].PrevOrders != 2 || points[0].PrevViews != 7 {
		t.Fatalf("小时粒度上期对比合并失败: %+v", points)
	}
	_ = time.UTC
}
