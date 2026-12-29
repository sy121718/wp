package seoservice

import (
	"context"
	"errors"
	"math"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	analyticscontract "go_wp/internal/module/analytics/contract"
	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

const (
	trafficViewVitals    = "vitals"
	trafficViewTrails    = "trails"
	trafficViewQueries   = "queries"
	trafficViewPaths     = "paths"
	trafficViewReferrers = "referrers"
	trafficViewUA        = "ua"
	trafficViewLangs     = "langs"
)

func resolveTrafficViewMode(raw string) string {
	switch strings.TrimSpace(raw) {
	case trafficViewVitals:
		return trafficViewVitals
	case trafficViewTrails:
		return trafficViewTrails
	case trafficViewQueries:
		return trafficViewQueries
	case trafficViewPaths:
		return trafficViewPaths
	case trafficViewReferrers:
		return trafficViewReferrers
	case trafficViewUA:
		return trafficViewUA
	case trafficViewLangs:
		return trafficViewLangs
	default:
		return trafficViewPaths
	}
}

// ProjectOptions 返回工程下拉项。
func (s *Service) ProjectOptions(ctx context.Context) ([]seodto.ProjectOption, error) {
	if s.projects == nil {
		return nil, nil
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]seodto.ProjectOption, 0, len(list))
	for _, project := range list {
		out = append(out, seodto.ProjectOption{ID: project.ID, Name: project.Name})
	}
	return out, nil
}

// trafficSources 只加载一次工程连接，保证同一页各面板使用同一批绑定事实。
type trafficSources struct {
	gsc, ga4 bool
	sync     []seodto.TrafficSyncFact
}

func (s *Service) trafficSources(ctx context.Context, projectID string) (trafficSources, error) {
	bindings, err := s.Bindings(ctx, projectID)
	if err != nil {
		return trafficSources{}, err
	}
	var out trafficSources
	for _, b := range bindings {
		if strings.TrimSpace(b.Property) != "" {
			out.gsc = out.gsc || b.Provider == seoenums.ProviderGSC
			out.ga4 = out.ga4 || b.Provider == seoenums.ProviderGA4
		}
		out.sync = append(out.sync, seodto.TrafficSyncFact{Provider: b.Provider, Property: b.Property, Status: b.Status, LastSyncAt: b.LastSyncAt, SyncError: b.SyncError})
	}
	return out, nil
}

// TrafficSearchPage 汇总搜索表现子页壳的工程、当前选择与天数。
func (s *Service) TrafficSearchPage(ctx context.Context, projectID string, days int) (*seodto.TrafficPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	return &seodto.TrafficPageResp{
		Projects: projects,
		Selected: selected,
		Days:     clampSyncDays(days),
	}, nil
}

// TrafficSearchDashboard 汇总搜索表现页：工程/天数壳 + 四个维度排行，随页面一次渲染，
// 避免四个懒加载卡片在首绘后把网格撑开（CLS）。
func (s *Service) TrafficSearchDashboard(ctx context.Context, projectID string, days int) (*seodto.TrafficPageResp, error) {
	resp, err := s.TrafficSearchPage(ctx, projectID, days)
	if err != nil || resp.Selected == "" {
		return resp, err
	}
	for _, item := range []struct {
		kind string
		dst  **seodto.TrafficTopResp
	}{
		{"query", &resp.TopByQuery},
		{"page", &resp.TopByPage},
		{"country", &resp.TopByCountry},
		{"device", &resp.TopByDevice},
	} {
		rows, terr := s.TrafficTop(ctx, resp.Selected, item.kind, 10)
		if terr != nil {
			return nil, terr
		}
		*item.dst = &seodto.TrafficTopResp{Kind: item.kind, Rows: rows}
	}
	return resp, nil
}

// TrafficPage 汇总流量总览页壳及底部细分维度面板（搜索热词 + 本站路径/来源/设备/语言）。
func (s *Service) TrafficPage(ctx context.Context, req *seodto.TrafficQuery) (*seodto.TrafficPageResp, error) {
	var rawProject, rawSiteID, rawView, rawPage, rawLimit string
	var rawDays int
	if req != nil {
		rawProject = req.Project
		rawSiteID = strings.TrimSpace(req.SiteID)
		rawDays = req.Days
		rawView = req.View
		rawPage = req.Page
		rawLimit = req.Limit
	}
	resp, err := s.TrafficSearchPage(ctx, rawProject, rawDays)
	if err != nil {
		return nil, err
	}
	page, limit := pagination.ParsePageParams(rawPage, rawLimit)
	resp.Pagination = pagination.NewPage(0, page, limit)
	resp.ViewMode = resolveTrafficViewMode(rawView)
	if resp.Selected == "" {
		return resp, nil
	}

	// 性能报告只可查询工程列表内的工程，显式指定的站点不允许退回全工程。
	if resp.ViewMode == trafficViewVitals && !slices.ContainsFunc(resp.Projects, func(p seodto.ProjectOption) bool { return p.ID == resp.Selected }) {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	resp.Sites, resp.SelectedSiteID, err = s.siteOptions(ctx, resp.Selected, rawSiteID)
	if err != nil {
		return nil, err
	}
	if resp.ViewMode == trafficViewVitals {
		if rawSiteID != resp.SelectedSiteID {
			return nil, seoenums.Err(seoenums.ErrProjectBad)
		}
		if s.analytics == nil {
			return nil, errors.New("访客性能统计服务未装配")
		}
		sum, err := s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: resp.Selected, SiteID: resp.SelectedSiteID,
			VitalsOnly: true, VitalsDevice: req.Device, VitalsPath: req.Path,
		})
		if err != nil {
			return nil, err
		}
		if sum == nil {
			return nil, errors.New("访客性能统计未返回结果")
		}
		resp.Vitals = sum.Vitals
		resp.Days = sum.Vitals.Days
		return resp, nil
	}
	sources, err := s.trafficSources(ctx, resp.Selected)
	if err != nil {
		return nil, err
	}
	resp.GSCBound, resp.GA4Bound = sources.gsc, sources.ga4
	resp.GoogleBound = resp.GSCBound || resp.GA4Bound

	// 首屏三个区块随页面一起算好，避免子片段晚到把下方列表推下去（CLS）。
	kpi, err := s.trafficKPI(ctx, resp.Selected, resp.SelectedSiteID, resp.Days, sources)
	if err != nil {
		return nil, err
	}
	resp.KPI = kpi
	trend, err := s.trafficTrend(ctx, resp.Selected, resp.SelectedSiteID, resp.Days, sources)
	if err != nil {
		return nil, err
	}
	resp.Trend = trend
	if resp.GoogleBound {
		cmp, cerr := s.trafficPagesCompare(ctx, resp.Selected, resp.SelectedSiteID, resp.Days, 20, sources)
		if cerr != nil {
			return nil, cerr
		}
		resp.PagesCompare = cmp
	}

	topQueries, err := s.TrafficTop(ctx, resp.Selected, "query", 20)
	if err != nil {
		return nil, err
	}
	resp.TopQueries = topQueries
	if resp.ViewMode == trafficViewQueries && !resp.GSCBound && len(topQueries) == 0 {
		resp.ViewMode = trafficViewPaths
	}

	if s.analytics != nil {
		toDay := dateOnly(s.now().UTC())
		fromDay := toDay.AddDate(0, 0, -(resp.Days - 1))
		sum, serr := s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID:     resp.Selected,
			SiteID:        resp.SelectedSiteID,
			From:          fromDay.Format("2006-01-02"),
			To:            toDay.Format("2006-01-02"),
			IncludeTrails: true,
			PathPage:      page,
			PathLimit:     limit,
		})
		if serr != nil {
			return nil, serr
		}
		if sum != nil {
			resp.RangeFrom = sum.From
			resp.RangeTo = sum.To
			resp.SiteTotal = sum.Total
			resp.SiteVisitors = sum.Visitors
			resp.PathTotal = sum.PathTotal
			resp.RankLimit = sum.RankLimit
			resp.Paths = toSitePaths(sum.Paths)
			resp.Trails = sum.Trails
			resp.Referrers = toSiteRanks(sum.Referrers)
			resp.UAClasses = toSiteRanks(sum.UAClasses)
			resp.Langs = toSiteRanks(sum.Langs)
			resp.BreakdownUnavailable = sum.Total > 0 && sum.BreakdownSource == "detail" &&
				len(sum.Referrers)+len(sum.UAClasses)+len(sum.Langs) == 0
			resp.Pagination = pagination.NewPage(sum.PathTotal, page, limit)
		}
	}
	return resp, nil
}

// TrafficKPI 汇总对齐区间内的「本站检测访问 vs GSC/GA4」指标、上一周期环比、健康分与同步状态。
func (s *Service) TrafficKPI(ctx context.Context, projectID string, days int, siteID ...string) (*seodto.TrafficKPIResp, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	sid := firstTrimmed(siteID)
	if err := s.checkSite(ctx, resolved, sid); err != nil {
		return nil, err
	}
	sources, err := s.trafficSources(ctx, resolved)
	if err != nil {
		return nil, err
	}
	return s.trafficKPI(ctx, resolved, sid, days, sources)
}
func (s *Service) trafficKPI(ctx context.Context, resolved, sid string, days int, sources trafficSources) (*seodto.TrafficKPIResp, error) {
	days = clampSyncDays(days)
	gscBound, ga4Bound := sources.gsc, sources.ga4
	googleBound := gscBound || ga4Bound

	var start, end, prevStart, prevEnd time.Time
	todayUTC := dateOnly(s.now().UTC())
	if googleBound {
		start, end, prevStart, prevEnd = s.googleReportPeriods(days)
	} else {
		// 纯本站模式（未绑定 Google）：直接统计到今天 UTC，无需迁就 Google 滞后窗口。
		end = todayUTC
		start = end.AddDate(0, 0, -(days - 1))
		prevEnd = start.AddDate(0, 0, -1)
		prevStart = prevEnd.AddDate(0, 0, -(days - 1))
	}

	kpi := seodto.TrafficKPI{
		RangeStart: start.Format("2006-01-02"),
		RangeEnd:   end.Format("2006-01-02"),
		PrevStart:  prevStart.Format("2006-01-02"),
		PrevEnd:    prevEnd.Format("2006-01-02"),
		GSCBound:   gscBound,
		GA4Bound:   ga4Bound,
	}

	var daily map[string]map[string]map[string]float64
	if googleBound {
		var derr error
		daily, derr = s.dailySeriesRange(ctx, resolved, prevStart, end)
		if derr != nil {
			return nil, derr
		}
		currGSC := sumGSCWindow(daily[seoenums.ProviderGSC], start, end)
		prevGSC := sumGSCWindow(daily[seoenums.ProviderGSC], prevStart, prevEnd)
		kpi.HasGSC = currGSC.hasData
		kpi.GSCClicks = currGSC.clicks
		kpi.PrevGSCClicks = prevGSC.clicks
		kpi.GSCClicksDelta = pctDelta(currGSC.clicks, prevGSC.clicks, currGSC.hasData && prevGSC.hasData)
		kpi.GSCImpressions = currGSC.impressions
		kpi.PrevGSCImpressions = prevGSC.impressions
		kpi.GSCImprDelta = pctDelta(currGSC.impressions, prevGSC.impressions, currGSC.hasData && prevGSC.hasData)
		kpi.GSCCTR = currGSC.ctr
		kpi.PrevGSCCTR = prevGSC.ctr
		kpi.GSCCTRDelta = pctDelta(currGSC.ctr, prevGSC.ctr, currGSC.hasData && prevGSC.hasData)
		kpi.GSCPosition = currGSC.position
		kpi.PrevGSCPosition = prevGSC.position
		if currGSC.hasData && prevGSC.hasData && prevGSC.position > 0 && currGSC.position > 0 {
			kpi.GSCPositionDelta = seodto.DeltaFact{Valid: true, Value: prevGSC.position - currGSC.position}
		}

		currGA4 := sumGA4Window(daily[seoenums.ProviderGA4], start, end)
		prevGA4 := sumGA4Window(daily[seoenums.ProviderGA4], prevStart, prevEnd)
		kpi.HasGA4 = currGA4.hasData
		kpi.GA4Sessions = currGA4.sessions
		kpi.PrevGA4Sessions = prevGA4.sessions
		kpi.GA4SessionsDelta = pctDelta(currGA4.sessions, prevGA4.sessions, currGA4.hasData && prevGA4.hasData)
		kpi.GA4Users = currGA4.avgUsers
		kpi.PrevGA4Users = prevGA4.avgUsers
		kpi.GA4UsersDelta = pctDelta(currGA4.avgUsers, prevGA4.avgUsers, currGA4.hasData && prevGA4.hasData)
		kpi.GA4Views = currGA4.views
		kpi.GA4Engaged = currGA4.engaged
		kpi.GA4KeyEvents = currGA4.keyEvents
	}

	var currSite *analyticscontract.SummaryResp
	if s.analytics != nil {
		kpi.HasSite = true
		var serr error
		currSite, serr = s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: resolved,
			SiteID:    sid,
			From:      kpi.RangeStart,
			To:        kpi.RangeEnd,
			PathPage:  1,
			PathLimit: 1,
		})
		if serr != nil {
			return nil, serr
		}
		if currSite != nil {
			kpi.SiteViews = currSite.Total
			kpi.SiteVisitors = currSite.Visitors
			kpi.SitePathTotal = currSite.PathTotal
		}
		prevSite, perr := s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: resolved,
			SiteID:    sid,
			From:      kpi.PrevStart,
			To:        kpi.PrevEnd,
			PathPage:  1,
			PathLimit: 1,
		})
		if perr == nil && prevSite != nil {
			kpi.PrevSiteViews = prevSite.Total
			kpi.PrevSiteVisitors = prevSite.Visitors
			kpi.SiteViewsDelta = pctDelta(float64(kpi.SiteViews), float64(kpi.PrevSiteViews), true)
			kpi.SiteVisitorsDelta = pctDelta(float64(kpi.SiteVisitors), float64(kpi.PrevSiteVisitors), true)
		}

		if googleBound {
			recentStart := end.AddDate(0, 0, 1)
			if !recentStart.After(todayUTC) {
				recentSum, rerr := s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
					ProjectID: resolved,
					SiteID:    sid,
					From:      recentStart.Format("2006-01-02"),
					To:        todayUTC.Format("2006-01-02"),
					PathPage:  1,
					PathLimit: 1,
				})
				if rerr == nil && recentSum != nil {
					kpi.HasRecent = true
					kpi.RecentStart = recentStart.Format("2006-01-02")
					kpi.RecentEnd = todayUTC.Format("2006-01-02")
					kpi.RecentViews = recentSum.Total
					kpi.RecentUV = recentSum.Visitors
				}
			}
		}
	}

	googleConnected := false
	if conn, cerr := s.m.GetConnection(ctx, seoenums.ProviderGoogle); cerr == nil && conn != nil {
		if creds, lerr := s.loadGoogleCredentials(conn); lerr == nil && creds.RefreshToken != "" {
			googleConnected = true
		}
	}

	compare := buildTrafficCompare(kpi)
	health := computeTrafficHealth(kpi, sources.sync)
	spark := buildTrafficKPISparks(start, end, kpi.HasGSC, kpi.HasGA4, daily, currSite)
	return &seodto.TrafficKPIResp{
		Metrics:         kpi,
		Spark:           spark,
		Health:          health,
		Compare:         compare,
		GoogleConnected: googleConnected,
		Sync:            sources.sync,
	}, nil
}

func buildTrafficKPISparks(start, end time.Time, hasGSC, hasGA4 bool, daily map[string]map[string]map[string]float64, currSite *analyticscontract.SummaryResp) seodto.TrafficKPISparks {
	var spark seodto.TrafficKPISparks
	var siteByDay map[string]analyticscontract.DailyCount
	if currSite != nil && len(currSite.Daily) > 0 {
		siteByDay = make(map[string]analyticscontract.DailyCount, len(currSite.Daily))
		for _, d := range currSite.Daily {
			siteByDay[d.Day] = d
		}
	}
	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 0, 1) {
		day := cursor.Format("2006-01-02")
		if siteByDay != nil {
			d := siteByDay[day]
			spark.SiteViews = append(spark.SiteViews, d.Views)
			spark.SiteVisitors = append(spark.SiteVisitors, d.Visitors)
		}
		if hasGSC && daily != nil {
			m := daily[seoenums.ProviderGSC][day]
			spark.GSCClicks = append(spark.GSCClicks, m["clicks"])
			spark.GSCImpressions = append(spark.GSCImpressions, m["impressions"])
		}
		if hasGA4 && daily != nil {
			m := daily[seoenums.ProviderGA4][day]
			spark.GA4Sessions = append(spark.GA4Sessions, m["sessions"])
			spark.GA4Users = append(spark.GA4Users, m["totalUsers"])
		}
	}
	return spark
}

// TrafficTrend 返回同轴按天的「本站访问 vs GSC vs GA4」序列；
// 外部源在库内无该日记录时 GSCReady/GA4Ready 为 false，模板展示待出数/未接入而非伪造 0。
func (s *Service) TrafficTrend(ctx context.Context, projectID string, days int, siteID ...string) (*seodto.TrafficTrendResp, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	sid := firstTrimmed(siteID)
	if err := s.checkSite(ctx, resolved, sid); err != nil {
		return nil, err
	}
	sources, err := s.trafficSources(ctx, resolved)
	if err != nil {
		return nil, err
	}
	return s.trafficTrend(ctx, resolved, sid, days, sources)
}
func (s *Service) trafficTrend(ctx context.Context, resolved, sid string, days int, sources trafficSources) (*seodto.TrafficTrendResp, error) {
	days = clampSyncDays(days)
	gscBound, ga4Bound := sources.gsc, sources.ga4
	var start, trendEnd time.Time
	todayUTC := dateOnly(s.now().UTC())
	if gscBound || ga4Bound {
		var googleEnd time.Time
		start, googleEnd, _, _ = s.googleReportPeriods(days)
		trendEnd = googleEnd
		if todayUTC.After(trendEnd) && todayUTC.Sub(trendEnd) <= 7*24*time.Hour {
			trendEnd = todayUTC
		}
	} else {
		trendEnd = todayUTC
		start = trendEnd.AddDate(0, 0, -(days - 1))
	}

	daily := map[string]map[string]map[string]float64{
		seoenums.ProviderGSC: {},
		seoenums.ProviderGA4: {},
	}
	if gscBound || ga4Bound {
		var derr error
		daily, derr = s.dailySeriesRange(ctx, resolved, start, trendEnd)
		if derr != nil {
			return nil, derr
		}
	}

	siteByDay := map[string]analyticscontract.DailyCount{}
	hasSite := s.analytics != nil
	if hasSite {
		sum, serr := s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: resolved,
			SiteID:    sid,
			From:      start.Format("2006-01-02"),
			To:        trendEnd.Format("2006-01-02"),
			PathPage:  1,
			PathLimit: 1,
		})
		if serr != nil {
			return nil, serr
		}
		if sum != nil {
			for _, d := range sum.Daily {
				siteByDay[d.Day] = d
			}
		}
	}

	totalDays := int(trendEnd.Sub(start)/(24*time.Hour)) + 1
	points := make([]seodto.TrafficTrendPoint, 0, totalDays)
	for cursor := start; !cursor.After(trendEnd); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		g, gOK := daily[seoenums.ProviderGSC][key]
		a, aOK := daily[seoenums.ProviderGA4][key]
		siteRow := siteByDay[key]
		points = append(points, seodto.TrafficTrendPoint{
			Day:            key,
			HasSite:        hasSite,
			SiteViews:      siteRow.Views,
			SiteVisitors:   siteRow.Visitors,
			GSCReady:       gOK && len(g) > 0,
			GSCClicks:      g["clicks"],
			GSCImpressions: g["impressions"],
			GA4Ready:       aOK && len(a) > 0,
			GA4Sessions:    a["sessions"],
			GA4Users:       a["totalUsers"],
		})
	}
	return &seodto.TrafficTrendResp{
		Points:    points,
		TrendBars: buildTrafficTrendBars(points),
		HasSite:   hasSite,
		GSCBound:  gscBound,
		GA4Bound:  ga4Bound,
	}, nil
}

func buildTrafficTrendBars(points []seodto.TrafficTrendPoint) []utils.BarChartPoint {
	bars := make([]utils.BarChartPoint, 0, len(points))
	for _, p := range points {
		bars = append(bars, utils.BarChartPoint{
			Label:         p.Day,
			Value:         float64(p.SiteViews),
			ValueText:     strconv.FormatInt(p.SiteViews, 10),
			Secondary:     float64(p.SiteVisitors),
			SecondaryText: strconv.FormatInt(p.SiteVisitors, 10),
		})
	}
	return utils.LayoutBarChart(bars)
}

// TrafficPagesCompare 合并本站路径访问、GSC 页面表现与 GA4 落地页会话，按归一化路径同表对比。
func (s *Service) TrafficPagesCompare(ctx context.Context, projectID string, days, limit int, siteID ...string) (*seodto.TrafficPageCompareResp, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	sid := firstTrimmed(siteID)
	if err := s.checkSite(ctx, resolved, sid); err != nil {
		return nil, err
	}
	sources, err := s.trafficSources(ctx, resolved)
	if err != nil {
		return nil, err
	}
	return s.trafficPagesCompare(ctx, resolved, sid, days, limit, sources)
}
func (s *Service) trafficPagesCompare(ctx context.Context, resolved, sid string, days, limit int, sources trafficSources) (*seodto.TrafficPageCompareResp, error) {
	days = clampSyncDays(days)
	gscBound, ga4Bound := sources.gsc, sources.ga4
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	type pageAgg struct {
		row       seodto.TrafficPageCompareRow
		posWeight float64
	}
	merged := map[string]*pageAgg{}
	ensure := func(raw string) *pageAgg {
		p := normalizeComparePath(raw)
		if p == "" {
			return nil
		}
		item, ok := merged[p]
		if !ok {
			item = &pageAgg{row: seodto.TrafficPageCompareRow{Path: p}}
			merged[p] = item
		}
		return item
	}

	hasSite := s.analytics != nil
	if hasSite {
		start, end, _, _ := s.googleReportPeriods(days)
		toDay := dateOnly(s.now().UTC())
		if toDay.Before(end) {
			toDay = end
		}
		sum, serr := s.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: resolved,
			SiteID:    sid,
			From:      start.Format("2006-01-02"),
			To:        toDay.Format("2006-01-02"),
			PathPage:  1,
			PathLimit: 100,
		})
		if serr != nil {
			return nil, serr
		}
		if sum != nil {
			for _, p := range sum.Paths {
				if agg := ensure(p.Path); agg != nil {
					agg.row.HasSite = true
					agg.row.SiteViews += p.Views
					agg.row.SiteVisitors += p.Visitors
				}
			}
		}
	}

	gscPages, err := s.TrafficTop(ctx, resolved, "page", 100)
	if err != nil {
		return nil, err
	}
	for _, g := range gscPages {
		agg := ensure(g.Key)
		if agg == nil {
			continue
		}
		agg.row.HasGSC = true
		agg.row.GSCClicks += g.Clicks
		agg.row.GSCImpressions += g.Impressions
		agg.posWeight += g.Position * g.Impressions
	}

	ga4Landings, err := s.TrafficLanding(ctx, resolved, 100)
	if err != nil {
		return nil, err
	}
	for _, l := range ga4Landings {
		agg := ensure(l.Key)
		if agg == nil {
			continue
		}
		agg.row.HasGA4 = true
		agg.row.GA4Sessions += l.Sessions
		agg.row.GA4Users += l.Users
		agg.row.GA4KeyEvents += l.KeyEvents
	}

	rows := make([]seodto.TrafficPageCompareRow, 0, len(merged))
	for _, agg := range merged {
		if agg.row.GSCImpressions > 0 {
			agg.row.GSCCTR = agg.row.GSCClicks / agg.row.GSCImpressions
			agg.row.GSCPosition = agg.posWeight / agg.row.GSCImpressions
		}
		rows = append(rows, agg.row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		scoreI := float64(rows[i].SiteViews) + rows[i].GSCClicks + rows[i].GA4Sessions
		scoreJ := float64(rows[j].SiteViews) + rows[j].GSCClicks + rows[j].GA4Sessions
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return rows[i].Path < rows[j].Path
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return &seodto.TrafficPageCompareResp{
		Rows:     rows,
		HasSite:  hasSite,
		GSCBound: gscBound,
		GA4Bound: ga4Bound,
	}, nil
}

// TrafficTop 返回最新 GSC 查询/页面/国家/设备批次的前 N 行。
func (s *Service) TrafficTop(ctx context.Context, projectID, kind string, limit int) ([]seodto.TrafficTopRow, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	kind = strings.TrimSpace(kind)
	switch kind {
	case "query", "page", "country", "device":
	default:
		return nil, seoenums.Err(seoenums.ErrProviderInvalid)
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	collection, err := s.m.LatestCollection(ctx, resolved, seoenums.ProviderGSC, kind)
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, nil
	}
	rows, err := s.m.TopGSCRows(ctx, resolved, collection.ID, kind, limit)
	if err != nil {
		return nil, err
	}
	out := make([]seodto.TrafficTopRow, 0, len(rows))
	for _, row := range rows {
		key := ""
		switch kind {
		case "query":
			key = valueOfString(row.Query)
		case "page":
			key = valueOfString(row.Page)
		case "country":
			key = valueOfString(row.Country)
		case "device":
			key = valueOfString(row.Device)
		}
		if key == "" {
			continue
		}
		out = append(out, seodto.TrafficTopRow{
			Key: key, Clicks: valueOf(row.Clicks), Impressions: valueOf(row.Impressions),
			CTR: valueOf(row.CTR), Position: valueOf(row.Position),
		})
	}
	return out, nil
}

// TrafficLanding 返回最新 GA4 落地页批次的前 N 行。
func (s *Service) TrafficLanding(ctx context.Context, projectID string, limit int) ([]seodto.TrafficLandingRow, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	collection, err := s.m.LatestCollection(ctx, resolved, seoenums.ProviderGA4, "landing")
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, nil
	}
	rows, err := s.m.TopGA4LandingRows(ctx, resolved, collection.ID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]seodto.TrafficLandingRow, 0, len(rows))
	for _, row := range rows {
		key := ""
		var dims map[string]string
		if err := json.Unmarshal(row.Dimensions, &dims); err == nil {
			key = dims["landingPage"]
		}
		if key == "" {
			continue
		}
		var metrics map[string]float64
		_ = json.Unmarshal(row.Metrics, &metrics)
		out = append(out, seodto.TrafficLandingRow{
			Key:       key,
			Sessions:  metrics["sessions"],
			Users:     metrics["totalUsers"],
			Engaged:   metrics["engagedSessions"],
			KeyEvents: metrics["keyEvents"],
		})
	}
	return out, nil
}

func (s *Service) dailySeriesRange(ctx context.Context, projectID string, start, end time.Time) (map[string]map[string]map[string]float64, error) {
	series := map[string]map[string]map[string]float64{
		seoenums.ProviderGSC: {},
		seoenums.ProviderGA4: {},
	}
	for _, provider := range []string{seoenums.ProviderGSC, seoenums.ProviderGA4} {
		rows, err := s.m.DailyMetrics(ctx, projectID, provider, start, end)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			day := row.Day.Format("2006-01-02")
			if series[provider][day] == nil {
				series[provider][day] = map[string]float64{}
			}
			series[provider][day][row.Metric] = row.Value
		}
	}
	return series, nil
}

type gscWindowSum struct {
	hasData     bool
	clicks      float64
	impressions float64
	ctr         float64
	position    float64
}

func sumGSCWindow(byDay map[string]map[string]float64, start, end time.Time) gscWindowSum {
	var out gscWindowSum
	var posWeighted float64
	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 0, 1) {
		m, ok := byDay[cursor.Format("2006-01-02")]
		if !ok || len(m) == 0 {
			continue
		}
		out.hasData = true
		out.clicks += m["clicks"]
		out.impressions += m["impressions"]
		posWeighted += m["position"] * m["impressions"]
	}
	if out.impressions > 0 {
		out.ctr = out.clicks / out.impressions
		out.position = posWeighted / out.impressions
	}
	return out
}

type ga4WindowSum struct {
	hasData   bool
	sessions  float64
	avgUsers  float64
	views     float64
	engaged   float64
	keyEvents float64
}

func sumGA4Window(byDay map[string]map[string]float64, start, end time.Time) ga4WindowSum {
	var out ga4WindowSum
	var userDays int
	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 0, 1) {
		m, ok := byDay[cursor.Format("2006-01-02")]
		if !ok || len(m) == 0 {
			continue
		}
		out.hasData = true
		out.sessions += m["sessions"]
		out.views += m["screenPageViews"]
		out.engaged += m["engagedSessions"]
		out.keyEvents += m["keyEvents"]
		if u, uok := m["totalUsers"]; uok {
			out.avgUsers += u
			userDays++
		}
	}
	if userDays > 0 {
		out.avgUsers /= float64(userDays)
	}
	return out
}

func pctDelta(curr, prev float64, valid bool) seodto.DeltaFact {
	if !valid || prev <= 0 {
		return seodto.DeltaFact{}
	}
	return seodto.DeltaFact{Valid: true, Value: ((curr - prev) / prev) * 100}
}

func buildTrafficCompare(kpi seodto.TrafficKPI) seodto.TrafficCompareFact {
	var out seodto.TrafficCompareFact
	if kpi.HasSite && kpi.HasGA4 && kpi.GA4Views > 0 {
		out.HasSiteVsGA4 = true
		out.ViewsDiff = kpi.SiteViews - int64(math.Round(kpi.GA4Views))
		out.SiteToGA4Ratio = float64(kpi.SiteViews) / kpi.GA4Views
	}
	if kpi.HasSite && kpi.HasGSC && kpi.SiteVisitors > 0 {
		out.HasSearchShare = true
		out.ClickVisitorShare = (kpi.GSCClicks / float64(kpi.SiteVisitors)) * 100
	}
	return out
}

// computeTrafficHealth 按已启用数据源推导 0-100 相对健康度与结构化异常因子枚举。
// 未绑定 Google 属正常单源用法（类 WP 开箱即用），不作扣分或异常项。
func computeTrafficHealth(kpi seodto.TrafficKPI, syncs []seodto.TrafficSyncFact) seodto.TrafficHealthFact {
	if !kpi.HasGSC && !kpi.HasGA4 && kpi.SiteViews == 0 {
		return seodto.TrafficHealthFact{Grade: seoenums.HealthInsufficient}
	}
	score := 100
	var factors []string
	penalize := func(cond bool, pts int, code string) {
		if cond {
			score -= pts
			factors = append(factors, code)
		}
	}
	dropOver20 := func(delta seodto.DeltaFact) bool {
		return delta.Valid && delta.Value < -20.0
	}
	penalize(dropOver20(kpi.SiteViewsDelta), 15, seoenums.FactorSiteViewsDrop)
	if kpi.GSCBound {
		penalize(dropOver20(kpi.GSCClicksDelta), 20, seoenums.FactorGSCClicksDrop)
		penalize(dropOver20(kpi.GSCImprDelta), 10, seoenums.FactorGSCImprDrop)
		penalize(dropOver20(kpi.GSCCTRDelta), 10, seoenums.FactorGSCCTRDrop)
		penalize(kpi.PrevGSCPosition > 0 && kpi.GSCPosition > kpi.PrevGSCPosition*1.20, 10, seoenums.FactorGSCPosWorse)
	}
	if kpi.GA4Bound {
		penalize(dropOver20(kpi.GA4SessionsDelta), 15, seoenums.FactorGA4SessDrop)
	}

	if kpi.GSCBound || kpi.GA4Bound {
		hasSyncErr := false
		for _, s := range syncs {
			if strings.TrimSpace(s.Property) == "" {
				continue
			}
			if s.Status == "error" || strings.TrimSpace(s.SyncError) != "" {
				hasSyncErr = true
				break
			}
		}
		penalize(hasSyncErr, 15, seoenums.FactorSyncError)
	}

	if score < 0 {
		score = 0
	}
	grade := seoenums.HealthRisk
	switch {
	case score >= 85:
		grade = seoenums.HealthExcellent
	case score >= 70:
		grade = seoenums.HealthGood
	case score >= 50:
		grade = seoenums.HealthWatch
	}
	if len(factors) == 0 {
		factors = append(factors, seoenums.FactorHealthy)
	}
	return seodto.TrafficHealthFact{
		Known:   true,
		Score:   score,
		Grade:   grade,
		Factors: factors,
	}
}

// normalizeComparePath 将完整 URL 或相对路径归一化为站点路径（如 "/products/a" 或 "/"）。
func normalizeComparePath(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" || val == "(not set)" {
		return ""
	}
	if strings.HasPrefix(val, "http://") || strings.HasPrefix(val, "https://") {
		parsed, err := url.Parse(val)
		if err != nil {
			return ""
		}
		val = parsed.Path
	} else if idx := strings.IndexAny(val, "?#"); idx >= 0 {
		val = val[:idx]
	}
	if val == "" || !strings.HasPrefix(val, "/") {
		val = "/" + val
	}
	if len(val) > 1 {
		val = strings.TrimRight(val, "/")
		if val == "" {
			val = "/"
		}
	}
	return val
}

func toSitePaths(rows []analyticscontract.PathCount) []seodto.SitePathRow {
	out := make([]seodto.SitePathRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, seodto.SitePathRow{Path: r.Path, Views: r.Views, Visitors: r.Visitors})
	}
	return out
}

func toSiteRanks(rows []analyticscontract.RankCount) []seodto.SiteRankRow {
	out := make([]seodto.SiteRankRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, seodto.SiteRankRow{Value: r.Value, Views: r.Views, Visitors: r.Visitors})
	}
	return out
}

func valueOfString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func valueOf(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}
