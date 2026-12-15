package orderservice

import (
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
)

// 维度表现的行按销量降序，占比以本组最大行销量为 100%。
func TestSortDimRowsUsesTopRowAsHundred(t *testing.T) {
	rows := []*orderdto.OverviewDimRow{
		{Key: "b", Label: "乙", Units: 25},
		{Key: "a", Label: "甲", Units: 50},
		{Key: "c", Label: "丙", Units: 25},
	}
	sorted := sortDimRows(rows)
	if sorted[0].Key != "a" || sorted[0].SharePct != 100 {
		t.Fatalf("榜首应是销量最大行且占比 100: %+v", sorted[0])
	}
	// 销量相同时按展示名兜底排序（「丙」的码位小于「乙」）。
	if sorted[1].Key != "c" || sorted[1].SharePct != 50 {
		t.Fatalf("同销量按展示名兜底排序、占比 50: %+v", sorted[1])
	}
	if sorted[2].Key != "b" || sorted[2].SharePct != 50 {
		t.Fatalf("末行占比 50: %+v", sorted[2])
	}
}

// 商品排行固定按销量降序，占比以榜首为 100%。
func TestRankProductRowsByUnits(t *testing.T) {
	rows := []*ordermodel.ProductSalesRow{
		{ProductID: "p1", ProductName: "甲", Units: 1},
		{ProductID: "p2", ProductName: "乙", Units: 9},
	}
	ranked := rankProductRows(rows)
	if len(ranked) != 2 || ranked[0].Sub != "p2" || ranked[0].Value != 9 || ranked[0].ValueText != "9" {
		t.Fatalf("销量排行应乙在前且用件数文本: %+v", ranked)
	}
	if ranked[0].SharePct != 100 {
		t.Fatalf("榜首占比应为 100: %+v", ranked[0])
	}
}

// 趋势粒度按区间长度自动选：31 天内按日、一年内按周、更长按月。
func TestOverviewTrendGrainByRangeLength(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		days int
		want string
	}{
		{14, "day"}, {31, "day"}, {32, "week"}, {366, "week"}, {367, "month"}, {800, "month"},
	}
	for _, c := range cases {
		if got := overviewTrendGrain(from, from.AddDate(0, 0, c.days)); got != c.want {
			t.Fatalf("%d 天区间粒度应为 %s，实际 %s", c.days, c.want, got)
		}
	}
}

// 周桶从周一起、月桶从 1 号起，标签分别是 MM-DD 与 YYYY-MM。
func TestTrendBucketStartAndLabel(t *testing.T) {
	// 2026-03-04 是周三
	day := time.Date(2026, 3, 4, 13, 5, 0, 0, time.UTC)
	if got := trendBucketStart(day, "week"); got.Format("2006-01-02") != "2026-03-02" {
		t.Fatalf("周桶应对齐到周一: %s", got.Format("2006-01-02"))
	}
	if got := trendBucketStart(day, "month"); got.Format("2006-01-02") != "2026-03-01" {
		t.Fatalf("月桶应对齐到 1 号: %s", got.Format("2006-01-02"))
	}
	if got := trendBucketLabel(day, "day"); got != "03-04" {
		t.Fatalf("日桶标签应为 MM-DD，实际 %s", got)
	}
	if got := trendBucketLabel(day, "month"); got != "2026-03" {
		t.Fatalf("月桶标签应为 YYYY-MM，实际 %s", got)
	}
	if got := trendNextBucket(trendBucketStart(day, "week"), "week"); got.Format("2006-01-02") != "2026-03-09" {
		t.Fatalf("下一周桶应加 7 天: %s", got.Format("2006-01-02"))
	}
}

// 环比：上一周期为 0 时不给（HasPrev=false），否则按百分比算。
func TestOverviewChangeSkipsZeroBase(t *testing.T) {
	if got := overviewChange(120, 100); !got.HasPrev || got.Pct != 20 {
		t.Fatalf("120 vs 100 应为 +20%%: %+v", got)
	}
	if got := overviewChange(80, 100); !got.HasPrev || got.Pct != -20 {
		t.Fatalf("80 vs 100 应为 -20%%: %+v", got)
	}
	if got := overviewChange(50, 0); got.HasPrev {
		t.Fatalf("上一周期为 0 不该给环比: %+v", got)
	}
}
