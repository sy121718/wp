package orderservice

import (
	"strconv"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
)

// 维度表现的行按销量降序，占比使用组内总销量。
func TestSortDimRowsUsesGroupTotal(t *testing.T) {
	rows := []*orderdto.OverviewDimRow{
		{Key: "b", Label: "乙", Units: 25},
		{Key: "a", Label: "甲", Units: 50},
		{Key: "c", Label: "丙", Units: 25},
	}
	sorted := sortDimRows(rows)
	if sorted[0].Key != "a" || sorted[0].SharePct != 50 {
		t.Fatalf("榜首应是销量最大行且占比 50: %+v", sorted[0])
	}
	// 销量相同时按展示名兜底排序（「丙」的码位小于「乙」）。
	if sorted[1].Key != "c" || sorted[1].SharePct != 25 {
		t.Fatalf("同销量按展示名兜底排序、占比 25: %+v", sorted[1])
	}
	if sorted[2].Key != "b" || sorted[2].SharePct != 25 {
		t.Fatalf("末行占比 25: %+v", sorted[2])
	}
}

// 商品排行固定按销量降序，占比使用全部商品销量。
func TestRankProductRowsByUnits(t *testing.T) {
	rows := []*ordermodel.ProductUnitsRow{
		{ProductID: "p1", ProductName: "甲", Units: 1},
		{ProductID: "p2", ProductName: "乙", Units: 9},
	}
	ranked := rankProductRows(rows)
	if len(ranked) != 2 || ranked[0].Sub != "p2" || ranked[0].Value != 9 {
		t.Fatalf("销量排行应乙在前且销量为 9: %+v", ranked)
	}
	if ranked[0].SharePct != 90 {
		t.Fatalf("榜首占比应为 90: %+v", ranked[0])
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

// 榜外销量也在分母内，低占比不设视觉下限。
func TestProductOverviewRankIncludesUnlistedSales(t *testing.T) {
	rows := []*ordermodel.ProductUnitsRow{{ProductID: "hot", Units: 990}}
	for i := range 10 {
		rows = append(rows, &ordermodel.ProductUnitsRow{ProductID: strconv.Itoa(i), Units: 1})
	}
	rank := rankProductRows(rows)
	if len(rank) != 10 || rank[0].SharePct != 99 || rank[9].SharePct != 0.1 {
		t.Fatalf("排行分母或小额占比错误 %+v", rank)
	}
}

func TestProductOverviewScopeAndWindow(t *testing.T) {
	now := time.Date(2026, 1, 4, 10, 0, 0, 0, time.UTC)
	from, to, err := productOverviewWindow("", "", now)
	if err != nil || from.Format(time.DateOnly) != "2025-12-29" || to.Format(time.DateOnly) != "2026-01-05" {
		t.Fatalf("本周边界应从周一至周日（含） %v %v %v", from, to, err)
	}
	from, to, err = productOverviewWindow("", "2025-12-19", now)
	if err != nil || from.Format(time.DateOnly) != "2025-12-01" || to.Format(time.DateOnly) != "2025-12-20" {
		t.Fatalf("仅有历史截止日时从当月月首起算 %v %v %v", from, to, err)
	}
	if _, _, err = productOverviewWindow("", "2025-11-31", now); err == nil {
		t.Fatal("应拒绝无效的截止日期")
	}
	svc := new(Service)
	for _, full := range []bool{true, false} {
		if _, err := svc.ProductOverview(t.Context(), []projectcontract.ProjectResp{{ID: "mine"}}, &orderdto.OverviewQuery{Project: "other"}, full); err == nil {
			t.Fatal("拒绝列表外工程")
		}
	}
}

func TestProductOverviewAmbiguousSnapshot(t *testing.T) {
	ids := map[string]string{}
	for _, id := range []string{"a", "a", "b", "b"} {
		recordUniqueID(ids, "同名", id)
	}
	recordUniqueID(ids, "唯一", "c")
	if ids["同名"] != "" || ids["唯一"] != "c" {
		t.Fatalf("同名不得误跳目录：%v", ids)
	}
}
