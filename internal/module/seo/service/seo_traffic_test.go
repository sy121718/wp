package seoservice

import (
	"math"
	"slices"
	"testing"
	"time"

	analyticscontract "go_wp/internal/module/analytics/contract"
	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
)

func TestNormalizeComparePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://example.com/", "/"},
		{"https://example.com", "/"},
		{"https://example.com/products/alpha/", "/products/alpha"},
		{"http://example.com/products/alpha?utm_source=google#top", "/products/alpha"},
		{"/products/alpha/", "/products/alpha"},
		{"products/alpha?ref=1", "/products/alpha"},
		{"/", "/"},
		{"", ""},
		{"(not set)", ""},
	}
	for _, tc := range cases {
		if got := normalizeComparePath(tc.in); got != tc.want {
			t.Errorf("normalizeComparePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestComputeTrafficHealth(t *testing.T) {
	t.Run("无任何流量数据时返回数据不足", func(t *testing.T) {
		got := computeTrafficHealth(seodto.TrafficKPI{}, nil)
		if got.Known || got.Grade != seoenums.HealthInsufficient {
			t.Fatalf("期望 insufficient 且 Known=false，实际 %+v", got)
		}
	})

	t.Run("纯本站模式（未绑定 Google）不因未接入外部源扣分", func(t *testing.T) {
		kpi := seodto.TrafficKPI{
			HasSite:        true,
			SiteViews:      320,
			SiteViewsDelta: seodto.DeltaFact{Valid: true, Value: 8.0},
		}
		got := computeTrafficHealth(kpi, nil)
		if !got.Known || got.Score != 100 || got.Grade != seoenums.HealthExcellent {
			t.Fatalf("纯本站模式稳定时应为 100 分 excellent，实际 %+v", got)
		}
		if !slices.Equal(got.Factors, []string{seoenums.FactorHealthy}) {
			t.Fatalf("期望因子 [healthy]，实际 %v", got.Factors)
		}
	})

	t.Run("多路指标大跌与已绑源同步报错扣分归因", func(t *testing.T) {
		kpi := seodto.TrafficKPI{
			HasSite:          true,
			SiteViews:        100,
			SiteViewsDelta:   seodto.DeltaFact{Valid: true, Value: -30.0},
			GSCBound:         true,
			HasGSC:           true,
			GSCClicks:        20,
			GSCClicksDelta:   seodto.DeltaFact{Valid: true, Value: -25.0},
			GSCPosition:      15.0,
			PrevGSCPosition:  10.0,
			GA4Bound:         true,
			HasGA4:           true,
			GA4Sessions:      30,
			GA4SessionsDelta: seodto.DeltaFact{Valid: true, Value: -40.0},
		}
		syncs := []seodto.TrafficSyncFact{{Provider: "gsc", Property: "sc-domain:example.com", Status: "error", SyncError: "timeout"}}
		got := computeTrafficHealth(kpi, syncs)
		// 100 - 15(site views) - 20(gsc clicks) - 10(pos worse) - 15(ga4 sess) - 15(sync err) = 25 -> risk
		if !got.Known || got.Score != 25 || got.Grade != seoenums.HealthRisk {
			t.Fatalf("期望 25 分 risk，实际 %+v", got)
		}
		for _, want := range []string{
			seoenums.FactorGSCClicksDrop,
			seoenums.FactorGSCPosWorse,
			seoenums.FactorGA4SessDrop,
			seoenums.FactorSiteViewsDrop,
			seoenums.FactorSyncError,
		} {
			if !slices.Contains(got.Factors, want) {
				t.Errorf("缺少异常因子 %q，实际 %v", want, got.Factors)
			}
		}
	})
}

func TestBuildTrafficCompareAndDelta(t *testing.T) {
	if d := pctDelta(50, 0, true); d.Valid {
		t.Fatalf("上一周期基数为 0 时不应生成有效百分比: %+v", d)
	}
	d := pctDelta(150, 100, true)
	if !d.Valid || math.Abs(d.Value-50.0) > 1e-6 {
		t.Fatalf("期望 +50%%，实际 %+v", d)
	}

	cmp := buildTrafficCompare(seodto.TrafficKPI{
		HasSite:      true,
		SiteViews:    300,
		SiteVisitors: 200,
		HasGSC:       true,
		GSCClicks:    50,
		HasGA4:       true,
		GA4Views:     200,
	})
	if !cmp.HasSiteVsGA4 || cmp.ViewsDiff != 100 || math.Abs(cmp.SiteToGA4Ratio-1.5) > 1e-6 {
		t.Fatalf("本站与 GA4 浏览比计算错误: %+v", cmp)
	}
	if !cmp.HasSearchShare || math.Abs(cmp.ClickVisitorShare-25.0) > 1e-6 {
		t.Fatalf("搜索点击占访客比计算错误: %+v", cmp)
	}
}

func TestBuildTrafficKPISparks(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	daily := map[string]map[string]map[string]float64{
		seoenums.ProviderGSC: {
			"2026-11-01": {"clicks": 10, "impressions": 100},
			"2026-11-03": {"clicks": 25, "impressions": 260},
		},
		seoenums.ProviderGA4: {
			"2026-11-01": {"sessions": 40, "totalUsers": 30},
			"2026-11-02": {"sessions": 55, "totalUsers": 44},
		},
	}
	site := &analyticscontract.SummaryResp{
		Daily: []analyticscontract.DailyCount{
			{Day: "2026-11-01", Views: 80, Visitors: 50},
			{Day: "2026-11-03", Views: 120, Visitors: 75},
		},
	}
	got := buildTrafficKPISparks(start, end, true, true, daily, site)
	if !slices.Equal(got.SiteViews, []int64{80, 0, 120}) || !slices.Equal(got.SiteVisitors, []int64{50, 0, 75}) {
		t.Fatalf("本站迷你趋势序列不符：%+v", got)
	}
	if !slices.Equal(got.GSCClicks, []float64{10, 0, 25}) || !slices.Equal(got.GSCImpressions, []float64{100, 0, 260}) {
		t.Fatalf("GSC 迷你趋势序列不符：%+v", got)
	}
	if !slices.Equal(got.GA4Sessions, []float64{40, 55, 0}) || !slices.Equal(got.GA4Users, []float64{30, 44, 0}) {
		t.Fatalf("GA4 迷你趋势序列不符：%+v", got)
	}
}
