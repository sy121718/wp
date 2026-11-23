package seoservice

import (
	"context"
	"sort"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	json "go_wp/pkg/jsonx"
)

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

// TrafficPage 汇总流量总览页壳的工程、当前选择与天数。
func (s *Service) TrafficPage(ctx context.Context, projectID string, days int) (*seodto.TrafficPageResp, error) {
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	if days <= 0 {
		days = defaultSyncDays
	}
	if days > maxSyncDays {
		days = maxSyncDays
	}
	return &seodto.TrafficPageResp{Projects: projects, Selected: selected, Days: days}, nil
}

// TrafficKPI 汇总区间内的 GSC/GA4 指标与同步状态。
func (s *Service) TrafficKPI(ctx context.Context, projectID string, days int) (*seodto.TrafficKPI, []seodto.TrafficSyncFact, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	daily, _, _, err := s.dailySeries(ctx, projectID, days)
	if err != nil {
		return nil, nil, err
	}
	kpi := &seodto.TrafficKPI{}
	var clicks, impressions, positionWeighted float64
	var userDays int
	for _, metrics := range daily[seoenums.ProviderGSC] {
		kpi.HasGSC = true
		clicks += metrics["clicks"]
		impressions += metrics["impressions"]
		positionWeighted += metrics["position"] * metrics["impressions"]
	}
	if impressions > 0 {
		kpi.GSCCTR = clicks / impressions
		kpi.GSCPosition = positionWeighted / impressions
	}
	kpi.GSCClicks = clicks
	kpi.GSCImpressions = impressions

	for _, metrics := range daily[seoenums.ProviderGA4] {
		kpi.HasGA4 = true
		kpi.GA4Sessions += metrics["sessions"]
		kpi.GA4Views += metrics["screenPageViews"]
		if _, ok := metrics["totalUsers"]; ok {
			kpi.GA4Users += metrics["totalUsers"]
			userDays++
		}
	}
	if userDays > 0 {
		kpi.GA4Users /= float64(userDays)
	}

	bindings, err := s.Bindings(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	syncFacts := make([]seodto.TrafficSyncFact, 0, len(bindings))
	for _, row := range bindings {
		syncFacts = append(syncFacts, seodto.TrafficSyncFact{
			Provider: row.Provider, Status: row.Status,
			LastSyncAt: row.LastSyncAt, SyncError: row.SyncError,
		})
	}
	return kpi, syncFacts, nil
}

// TrafficTrend 返回按天的 GSC/GA4 序列；缺失天补零仅用于图形，不改变库内事实。
func (s *Service) TrafficTrend(ctx context.Context, projectID string, days int) ([]seodto.TrafficTrendPoint, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	daily, start, end, err := s.dailySeries(ctx, projectID, days)
	if err != nil {
		return nil, err
	}
	points := make([]seodto.TrafficTrendPoint, 0, days)
	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		g := daily[seoenums.ProviderGSC][key]
		a := daily[seoenums.ProviderGA4][key]
		points = append(points, seodto.TrafficTrendPoint{
			Day: key, GSCClicks: g["clicks"], GSCImpressions: g["impressions"],
			GA4Sessions: a["sessions"], GA4Users: a["totalUsers"],
		})
	}
	return points, nil
}

// TrafficTop 返回最新 GSC 查询/页面批次的前 N 行。
func (s *Service) TrafficTop(ctx context.Context, projectID, kind string, limit int) ([]seodto.TrafficTopRow, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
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
	collection, err := s.m.LatestCollection(ctx, projectID, seoenums.ProviderGSC, kind)
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, nil
	}
	rows, err := s.m.GSCRows(ctx, projectID, collection.ID)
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
	sort.SliceStable(out, func(i, j int) bool { return out[i].Clicks > out[j].Clicks })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Service) dailySeries(ctx context.Context, projectID string, days int) (map[string]map[string]map[string]float64, time.Time, time.Time, error) {
	start, end := s.googleReportRange(days)
	series := map[string]map[string]map[string]float64{
		seoenums.ProviderGSC: {},
		seoenums.ProviderGA4: {},
	}
	for _, provider := range []string{seoenums.ProviderGSC, seoenums.ProviderGA4} {
		rows, err := s.m.DailyMetrics(ctx, projectID, provider, start, end)
		if err != nil {
			return nil, start, end, err
		}
		for _, row := range rows {
			day := row.Day.Format("2006-01-02")
			if series[provider][day] == nil {
				series[provider][day] = map[string]float64{}
			}
			series[provider][day][row.Metric] = row.Value
		}
	}
	return series, start, end, nil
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

// TrafficLanding 返回最新 GA4 落地页批次的前 N 行。
func (s *Service) TrafficLanding(ctx context.Context, projectID string, limit int) ([]seodto.TrafficLandingRow, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	collection, err := s.m.LatestCollection(ctx, projectID, seoenums.ProviderGA4, "landing")
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, nil
	}
	rows, err := s.m.GA4Rows(ctx, projectID, collection.ID)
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
			Key: key, Sessions: metrics["sessions"], Users: metrics["totalUsers"],
		})
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
