package analyticsservice_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
	analyticsservice "go_wp/internal/module/analytics/service"
	"go_wp/public/test/support"
)

func TestSummaryRejectsMalformedSiteID(t *testing.T) {
	s := analyticsservice.NewService(nil, nil, "test-pepper")
	projectID := "11111111-1111-4111-8111-111111111111"
	for _, siteID := range []string{"not-a-uuid", "12345", "11111111-1111-4111-8111-11111111111"} {
		_, err := s.Summary(context.Background(), &analyticsdto.SummaryReq{
			ProjectID: projectID,
			SiteID:    siteID,
		})
		if !errors.Is(err, analyticsservice.ErrInvalidParam) {
			t.Errorf("siteId=%q 应报 ErrInvalidParam，实际 %v", siteID, err)
		}
	}
}

func TestSummarySiteIsolationAndProjectDedupUV(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := uuid.NewString()
	siteA := uuid.NewString()
	siteB := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "双站流量测试工程")
	for _, site := range []struct {
		id        string
		code      string
		name      string
		isDefault bool
	}{
		{siteA, "a", "站点A", true},
		{siteB, "b", "站点B", false},
	} {
		if err := db.Exec(
			`INSERT INTO sites (id, project_id, code, name, status, is_default) VALUES (?, ?, ?, ?, 'active', ?)`,
			site.id, projectID, site.code, site.name, site.isDefault,
		).Error; err != nil {
			t.Fatalf("写入测试站点 %s 失败: %v", site.code, err)
		}
	}

	svc := analyticsservice.NewService(db, nil, "test-pepper")
	m := analyticsmodel.NewModel(db)

	nowUTC := time.Now().UTC()
	today := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	day := today.AddDate(0, 0, -1)
	dayEnd := today
	dayStr := day.Format("2006-01-02")
	todayStr := today.Format("2006-01-02")

	seedView := func(siteID, path, visitor, session, lang, ref, ua string, at time.Time) {
		t.Helper()
		sid := siteID
		if err := m.Insert(ctx, &analyticsmodel.PageViewEntity{
			ProjectID:    projectID,
			SiteID:       &sid,
			Path:         path,
			Lang:         lang,
			SessionID:    session,
			VisitorHash:  visitor,
			ReferrerHost: ref,
			UAClass:      ua,
			IPHash:       "ip-hash",
			ViewedAt:     at,
		}); err != nil {
			t.Fatalf("写入浏览明细失败: %v", err)
		}
	}

	// 昨天（将执行预聚合）
	// 站点 A：v-shared 访问 3 次（/home x2, /about x1） -> PV=3, UV=1
	seedView(siteA, "/home", "v-shared", "s-a1", "zh-CN", "google.com", "desktop", day.Add(time.Hour))
	seedView(siteA, "/home", "v-shared", "s-a1", "zh-CN", "google.com", "desktop", day.Add(2*time.Hour))
	seedView(siteA, "/about", "v-shared", "s-a1", "zh-CN", "bing.com", "desktop", day.Add(3*time.Hour))
	// 站点 B：v-shared 访问 1 次（/home），v-only-b 访问 1 次（/pricing） -> PV=2, UV=2
	seedView(siteB, "/home", "v-shared", "s-b1", "en-US", "yahoo.com", "mobile", day.Add(4*time.Hour))
	seedView(siteB, "/pricing", "v-only-b", "s-b2", "en-US", "yahoo.com", "mobile", day.Add(5*time.Hour))

	if err := m.RollupDay(ctx, projectID, day, day, dayEnd); err != nil {
		t.Fatalf("RollupDay 失败: %v", err)
	}
	if err := m.RollupSiteDay(ctx, projectID, []string{siteA, siteB}, day, day, dayEnd); err != nil {
		t.Fatalf("RollupSiteDay 失败: %v", err)
	}

	checkRolled := func(phase string) {
		t.Helper()
		resA, err := svc.Summary(ctx, &analyticsdto.SummaryReq{
			ProjectID: projectID, SiteID: siteA, From: dayStr, To: dayStr,
		})
		if err != nil {
			t.Fatalf("%s siteA Summary 失败: %v", phase, err)
		}
		if resA.Source != analyticsdto.SourceSummary || resA.SiteID != siteA {
			t.Fatalf("%s siteA 应命中 summary 并回传 siteId，实得 source=%q siteId=%q", phase, resA.Source, resA.SiteID)
		}
		if resA.Total != 3 || resA.Visitors != 1 || resA.PathTotal != 2 {
			t.Fatalf("%s siteA PV/UV/PathTotal 期望 3/1/2，实得 %d/%d/%d", phase, resA.Total, resA.Visitors, resA.PathTotal)
		}
		if len(resA.Daily) != 1 || resA.Daily[0].Views != 3 || resA.Daily[0].Visitors != 1 {
			t.Fatalf("%s siteA 日趋势异常: %+v", phase, resA.Daily)
		}
		if len(resA.Paths) != 2 || resA.Paths[0].Path != "/home" || resA.Paths[0].Views != 2 {
			t.Fatalf("%s siteA 路径排行异常: %+v", phase, resA.Paths)
		}

		resB, err := svc.Summary(ctx, &analyticsdto.SummaryReq{
			ProjectID: projectID, SiteID: siteB, From: dayStr, To: dayStr,
		})
		if err != nil {
			t.Fatalf("%s siteB Summary 失败: %v", phase, err)
		}
		if resB.Source != analyticsdto.SourceSummary || resB.SiteID != siteB {
			t.Fatalf("%s siteB 应命中 summary 并回传 siteId，实得 source=%q siteId=%q", phase, resB.Source, resB.SiteID)
		}
		if resB.Total != 2 || resB.Visitors != 2 || resB.PathTotal != 2 {
			t.Fatalf("%s siteB PV/UV/PathTotal 期望 2/2/2，实得 %d/%d/%d", phase, resB.Total, resB.Visitors, resB.PathTotal)
		}
		if len(resB.Daily) != 1 || resB.Daily[0].Views != 2 || resB.Daily[0].Visitors != 2 {
			t.Fatalf("%s siteB 日趋势异常: %+v", phase, resB.Daily)
		}

		resAll, err := svc.Summary(ctx, &analyticsdto.SummaryReq{
			ProjectID: projectID, SiteID: "", From: dayStr, To: dayStr,
		})
		if err != nil {
			t.Fatalf("%s 全工程 Summary 失败: %v", phase, err)
		}
		if resAll.Source != analyticsdto.SourceSummary || resAll.SiteID != "" {
			t.Fatalf("%s 全工程应命中 summary 且 siteId 为空，实得 source=%q siteId=%q", phase, resAll.Source, resAll.SiteID)
		}
		// 关键判据：全工程 UV 必须去重为 2（v-shared + v-only-b），绝不是 siteA.UV(1) + siteB.UV(2) = 3。
		if resAll.Total != 5 || resAll.Visitors != 2 {
			t.Fatalf("%s 全工程 PV/UV 期望 5/2（去重），实得 %d/%d", phase, resAll.Total, resAll.Visitors)
		}
	}

	// 1. 明细尚存时的预聚合查询
	checkRolled("明细存在")

	// 2. 清理明细后仍应从 page_views_daily / site_page_views_daily 精确读回（全工程 UV 仍为 2，不相加）
	if _, err := m.DeleteViewsBefore(ctx, projectID, dayEnd); err != nil {
		t.Fatalf("清理明细失败: %v", err)
	}
	checkRolled("明细已清理")

	// 3. 当天未预聚合明细口径：双站同访客 v-shared
	seedView(siteA, "/live-a", "v-shared", "s-la", "zh-CN", "google.com", "desktop", today.Add(time.Minute))
	seedView(siteA, "/live-a", "v-shared", "s-la", "zh-CN", "google.com", "desktop", today.Add(2*time.Minute))
	seedView(siteB, "/live-b", "v-shared", "s-lb", "en-US", "bing.com", "mobile", today.Add(3*time.Minute))

	detA, err := svc.Summary(ctx, &analyticsdto.SummaryReq{
		ProjectID: projectID, SiteID: siteA, From: todayStr, To: todayStr, IncludeTrails: true,
	})
	if err != nil {
		t.Fatalf("detail siteA 失败: %v", err)
	}
	if detA.Source != analyticsdto.SourceDetail || detA.Total != 2 || detA.Visitors != 1 || len(detA.Trails) != 1 || detA.Trails[0].Paths[0] != "/live-a" {
		t.Fatalf("detail siteA 结果异常: %+v", detA)
	}
	if len(detA.Langs) != 1 || detA.Langs[0].Value != "zh-CN" {
		t.Fatalf("detail siteA 语言维度未按站点隔离: %+v", detA.Langs)
	}

	detB, err := svc.Summary(ctx, &analyticsdto.SummaryReq{
		ProjectID: projectID, SiteID: siteB, From: todayStr, To: todayStr, IncludeTrails: true,
	})
	if err != nil {
		t.Fatalf("detail siteB 失败: %v", err)
	}
	if detB.Source != analyticsdto.SourceDetail || detB.Total != 1 || detB.Visitors != 1 || len(detB.Trails) != 1 || detB.Trails[0].Paths[0] != "/live-b" {
		t.Fatalf("detail siteB 结果异常: %+v", detB)
	}

	detAll, err := svc.Summary(ctx, &analyticsdto.SummaryReq{
		ProjectID: projectID, SiteID: "", From: todayStr, To: todayStr,
	})
	if err != nil {
		t.Fatalf("detail 全工程失败: %v", err)
	}
	if detAll.Source != analyticsdto.SourceDetail || detAll.Total != 3 || detAll.Visitors != 1 {
		t.Fatalf("detail 全工程 PV/UV 期望 3/1（去重），实得 %d/%d", detAll.Total, detAll.Visitors)
	}
}
