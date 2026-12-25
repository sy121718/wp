package feature

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
)

func linkAnalyticsSites(t *testing.T, f *analyticsFixture) {
	t.Helper()
	linker, ok := f.svc.(interface {
		LinkSites(projectcontract.SiteReader)
	})
	if !ok {
		t.Fatal("统计服务未提供 LinkSites")
	}
	linker.LinkSites(projectservice.NewSiteService(f.db, nil))
}

func seedSiteView(t *testing.T, f *analyticsFixture, siteID, path, visitor, referrer, uaClass, lang string, at time.Time) {
	t.Helper()
	if err := f.db.Exec(
		`INSERT INTO page_views (project_id, site_id, path, lang, session_id, visitor_hash, referrer_host, ua_class, ip_hash, viewed_at)
		 VALUES (?, ?, ?, ?, 'sess', ?, ?, ?, 'iphash', ?)`,
		f.projectID, siteID, path, lang, visitor, referrer, uaClass, at,
	).Error; err != nil {
		t.Fatalf("插入站点访问明细失败: %v", err)
	}
}

func TestProjectCrossDayPathUVConsistency(t *testing.T) {
	f := newAnalyticsFixture(t)
	today := utcDay(time.Now())
	day1 := today.AddDate(0, 0, -3)
	day2 := today.AddDate(0, 0, -1)

	seedView(t, f, "/guide", "v-same", day1.Add(2*time.Hour))
	seedView(t, f, "/guide", "v-same", day2.Add(3*time.Hour))

	pathReader, ok := f.svc.(analyticscontract.PathViewReader)
	if !ok {
		t.Fatal("统计服务未实现 PathViewReader")
	}
	from, to := dayStr(day1), dayStr(day2)
	detailSum := summaryOf(t, f, from, to)
	detailPV, err := pathReader.PathViews(context.Background(), &analyticsdto.PathViewsReq{
		ProjectID: f.projectID, From: from, To: to, Paths: []string{"/guide"},
	})
	if err != nil {
		t.Fatalf("明细 PathViews 失败: %v", err)
	}
	if detailSum.Source != analyticsdto.SourceDetail || detailSum.VisitorsMetric != analyticsdto.VisitorsMetricUnique {
		t.Fatalf("明细 Summary 来源/口径异常: source=%q metric=%q", detailSum.Source, detailSum.VisitorsMetric)
	}
	if detailSum.Total != 2 || detailSum.Visitors != 1 || len(detailSum.Paths) != 1 || detailSum.Paths[0].Visitors != 1 {
		t.Fatalf("明细 Summary 应为 PV=2/UV=1/pathUV=1，实际 %+v", detailSum)
	}
	if detailPV.VisitorsMetric != analyticsdto.VisitorsMetricUnique || detailPV.Paths["/guide"].Views != 2 || detailPV.Paths["/guide"].Visitors != 1 {
		t.Fatalf("明细 PathViews 应为 PV=2/UV=1/unique，实际 %+v", detailPV)
	}

	runRollup(t, f.svc)

	rollupSum := summaryOf(t, f, from, to)
	rollupPV, err := pathReader.PathViews(context.Background(), &analyticsdto.PathViewsReq{
		ProjectID: f.projectID, From: from, To: to, Paths: []string{"/guide"},
	})
	if err != nil {
		t.Fatalf("汇总 PathViews 失败: %v", err)
	}
	if rollupSum.Source != analyticsdto.SourceSummary || rollupSum.VisitorsMetric != analyticsdto.VisitorsMetricUnique {
		t.Fatalf("汇总 Summary（明细完整）来源/口径异常: source=%q metric=%q", rollupSum.Source, rollupSum.VisitorsMetric)
	}
	if rollupSum.Total != 2 || rollupSum.Visitors != 1 || len(rollupSum.Paths) != 1 || rollupSum.Paths[0].Visitors != 1 {
		t.Fatalf("汇总 Summary 应与明细一致 PV=2/UV=1/pathUV=1，实际 %+v", rollupSum)
	}
	if rollupPV.VisitorsMetric != analyticsdto.VisitorsMetricUnique || rollupPV.Paths["/guide"].Views != 2 || rollupPV.Paths["/guide"].Visitors != 1 {
		t.Fatalf("汇总 PathViews 应与明细一致 PV=2/UV=1/unique，实际 %+v", rollupPV)
	}
}

func TestSiteCrossDayPathUVConsistency(t *testing.T) {
	f := newAnalyticsFixture(t)
	linkAnalyticsSites(t, f)
	siteB := uuid.NewString()
	if err := f.db.Exec(
		`INSERT INTO sites (id, project_id, code, name, status, is_default) VALUES (?, ?, 'site-b', '站点B', 'active', false)`,
		siteB, f.projectID,
	).Error; err != nil {
		t.Fatalf("创建站点 B 失败: %v", err)
	}

	today := utcDay(time.Now())
	day1 := today.AddDate(0, 0, -2)
	day2 := today.AddDate(0, 0, -1)

	seedSiteView(t, f, f.siteID, "/site-doc", "v-same", "google.com", "desktop", "zh-CN", day1.Add(time.Hour))
	seedSiteView(t, f, f.siteID, "/site-doc", "v-same", "google.com", "desktop", "zh-CN", day2.Add(time.Hour))
	// 另一站点同访客，不应污染主站统计
	seedSiteView(t, f, siteB, "/site-doc", "v-other-b", "bing.com", "mobile", "en-US", day1.Add(2*time.Hour))

	from, to := dayStr(day1), dayStr(day2)
	detailRes, err := f.svc.Summary(context.Background(), &analyticsdto.SummaryReq{
		ProjectID: f.projectID, SiteID: f.siteID, From: from, To: to,
	})
	if err != nil {
		t.Fatalf("站点明细 Summary 失败: %v", err)
	}
	if detailRes.Source != analyticsdto.SourceDetail || detailRes.VisitorsMetric != analyticsdto.VisitorsMetricUnique {
		t.Fatalf("站点明细口径异常: source=%q metric=%q", detailRes.Source, detailRes.VisitorsMetric)
	}
	if detailRes.Total != 2 || detailRes.Visitors != 1 || len(detailRes.Paths) != 1 || detailRes.Paths[0].Visitors != 1 {
		t.Fatalf("站点明细应为 PV=2/UV=1/pathUV=1，实际 %+v", detailRes)
	}

	runRollup(t, f.svc)

	rollupRes, err := f.svc.Summary(context.Background(), &analyticsdto.SummaryReq{
		ProjectID: f.projectID, SiteID: f.siteID, From: from, To: to,
	})
	if err != nil {
		t.Fatalf("站点汇总 Summary 失败: %v", err)
	}
	if rollupRes.Source != analyticsdto.SourceSummary || rollupRes.VisitorsMetric != analyticsdto.VisitorsMetricUnique {
		t.Fatalf("站点汇总口径异常: source=%q metric=%q", rollupRes.Source, rollupRes.VisitorsMetric)
	}
	if rollupRes.Total != 2 || rollupRes.Visitors != 1 || len(rollupRes.Paths) != 1 || rollupRes.Paths[0].Visitors != 1 {
		t.Fatalf("站点汇总应与明细一致 PV=2/UV=1/pathUV=1，实际 %+v", rollupRes)
	}
}

func TestExpiredDetailCrossDayMarksVisitorDays(t *testing.T) {
	f := newAnalyticsFixture(t)
	linkAnalyticsSites(t, f)
	today := utcDay(time.Now())
	day1 := today.AddDate(0, 0, -2)
	day2 := today.AddDate(0, 0, -1)

	seedSiteView(t, f, f.siteID, "/expired", "v-same", "google.com", "desktop", "zh-CN", day1.Add(time.Hour))
	seedSiteView(t, f, f.siteID, "/expired", "v-same", "google.com", "desktop", "zh-CN", day2.Add(time.Hour))
	runRollup(t, f.svc)

	// 模拟历史明细已过保留期被清理（仅保留日汇总）
	if err := f.db.Exec(`DELETE FROM page_views WHERE project_id = ?`, f.projectID).Error; err != nil {
		t.Fatalf("清理明细失败: %v", err)
	}

	from, to := dayStr(day1), dayStr(day2)
	sum := summaryOf(t, f, from, to)
	if sum.Source != analyticsdto.SourceSummary {
		t.Fatalf("应命中 summary，实际 %q", sum.Source)
	}
	if sum.VisitorsMetric != analyticsdto.VisitorsMetricVisitorDays {
		t.Fatalf("明细过期跨天窗口必须标注 visitor_days，实际 %q", sum.VisitorsMetric)
	}
	if sum.Total != 2 || sum.Visitors != 2 || len(sum.Paths) != 1 || sum.Paths[0].Visitors != 2 {
		t.Fatalf("过期跨天汇总应返回访客人日 2，实际 %+v", sum)
	}

	pathReader, ok := f.svc.(analyticscontract.PathViewReader)
	if !ok {
		t.Fatal("统计服务未实现 PathViewReader")
	}
	pvRes, err := pathReader.PathViews(context.Background(), &analyticsdto.PathViewsReq{
		ProjectID: f.projectID, From: from, To: to, Paths: []string{"/expired"},
	})
	if err != nil {
		t.Fatalf("PathViews 失败: %v", err)
	}
	if pvRes.VisitorsMetric != analyticsdto.VisitorsMetricVisitorDays {
		t.Fatalf("PathViews 明细过期跨天窗口必须标注 visitor_days，实际 %q", pvRes.VisitorsMetric)
	}
	if pvRes.Paths["/expired"].Views != 2 || pvRes.Paths["/expired"].Visitors != 2 {
		t.Fatalf("PathViews 过期跨天应返回 PV=2/visitorDays=2，实际 %+v", pvRes.Paths["/expired"])
	}

	siteSum, err := f.svc.Summary(context.Background(), &analyticsdto.SummaryReq{
		ProjectID: f.projectID, SiteID: f.siteID, From: from, To: to,
	})
	if err != nil {
		t.Fatalf("站点汇总 Summary 失败: %v", err)
	}
	if siteSum.VisitorsMetric != analyticsdto.VisitorsMetricVisitorDays || siteSum.Total != 2 || siteSum.Visitors != 2 {
		t.Fatalf("站点明细过期跨天窗口应标注 visitor_days，实际 %+v", siteSum)
	}

	// 单日窗口不存在跨天重复，恒为 unique
	single := summaryOf(t, f, dayStr(day1), dayStr(day1))
	if single.VisitorsMetric != analyticsdto.VisitorsMetricUnique {
		t.Fatalf("单日窗口应标注 unique，实际 %q", single.VisitorsMetric)
	}
}

func TestDimensionsCrossDayExactUVAndEmptyAfterPurge(t *testing.T) {
	f := newAnalyticsFixture(t)
	today := utcDay(time.Now())
	day1 := today.AddDate(0, 0, -3)
	day2 := today.AddDate(0, 0, -1)

	seedSiteView(t, f, f.siteID, "/dim", "v-same", "google.com", "desktop", "zh-CN", day1.Add(time.Hour))
	seedSiteView(t, f, f.siteID, "/dim", "v-same", "google.com", "desktop", "zh-CN", day2.Add(time.Hour))
	runRollup(t, f.svc)

	from, to := dayStr(day1), dayStr(day2)
	res := summaryOf(t, f, from, to)
	if res.Source != analyticsdto.SourceSummary || res.BreakdownSource != analyticsdto.SourceDetail {
		t.Fatalf("来源不符: source=%q breakdown=%q", res.Source, res.BreakdownSource)
	}
	assertRanks(t, "来源域（跨天去重）", res.Referrers, []string{"google.com"}, []int64{2}, []int64{1})
	assertRanks(t, "设备分类（跨天去重）", res.UAClasses, []string{"desktop"}, []int64{2}, []int64{1})
	assertRanks(t, "语言（跨天去重）", res.Langs, []string{"zh-CN"}, []int64{2}, []int64{1})

	if err := f.db.Exec(`DELETE FROM page_views WHERE project_id = ?`, f.projectID).Error; err != nil {
		t.Fatalf("清理明细失败: %v", err)
	}
	purged := summaryOf(t, f, from, to)
	if purged.VisitorsMetric != analyticsdto.VisitorsMetricVisitorDays {
		t.Fatalf("明细过期跨天应标注 visitor_days，实际 %q", purged.VisitorsMetric)
	}
	if len(purged.Referrers) != 0 || len(purged.UAClasses) != 0 || len(purged.Langs) != 0 {
		t.Fatalf("明细过期后三个维度排行应为空，实际 ref=%+v ua=%+v lang=%+v",
			purged.Referrers, purged.UAClasses, purged.Langs)
	}
}

func TestMixedRetentionVisitorDays(t *testing.T) {
	f := newAnalyticsFixture(t)
	linkAnalyticsSites(t, f)
	first := utcDay(time.Now()).AddDate(0, 0, -3)
	for i := 0; i < 3; i++ {
		at := first.AddDate(0, 0, i).Add(time.Hour)
		for _, path := range []string{"/first", "/second"} {
			seedSiteView(t, f, f.siteID, path, "same", "google.com", "desktop", "zh-CN", at)
		}
	}
	runRollup(t, f.svc)
	if err := f.db.Exec(`DELETE FROM page_views WHERE project_id = ? AND viewed_at < ?`, f.projectID, first.AddDate(0, 0, 1)).Error; err != nil {
		t.Fatal(err)
	}
	from, to := dayStr(first), dayStr(first.AddDate(0, 0, 2))
	for _, siteID := range []string{"", f.siteID} {
		sum, err := f.svc.Summary(context.Background(), &analyticsdto.SummaryReq{ProjectID: f.projectID, SiteID: siteID, From: from, To: to})
		if err != nil {
			t.Fatal(err)
		}
		if sum.VisitorsMetric != analyticsdto.VisitorsMetricVisitorDays || sum.Total != 6 || sum.Visitors != 3 || len(sum.Paths) != 2 || sum.Paths[0].Visitors != 3 || sum.Paths[1].Visitors != 3 {
			t.Fatalf("同一访客三天访问两条路径，应按天去重 %+v", sum)
		}
	}
	res, err := f.svc.(analyticscontract.PathViewReader).PathViews(context.Background(), &analyticsdto.PathViewsReq{ProjectID: f.projectID, From: from, To: to, Paths: []string{"/first", "/second"}})
	if err != nil || res.VisitorsMetric != analyticsdto.VisitorsMetricVisitorDays || res.Paths["/first"].Visitors != 3 || res.Paths["/second"].Visitors != 3 {
		t.Fatalf("路径口径不一致 %+v %v", res, err)
	}
}
