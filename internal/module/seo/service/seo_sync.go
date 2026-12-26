package seoservice

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go_wp/pkg/utils"

	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

const (
	defaultSyncDays = 28
	maxSyncDays     = 90
)

type gscAPIResponse struct {
	Rows []struct {
		Keys        []string `json:"keys"`
		Clicks      *float64 `json:"clicks"`
		Impressions *float64 `json:"impressions"`
		CTR         *float64 `json:"ctr"`
		Position    *float64 `json:"position"`
	} `json:"rows"`
}

type ga4APIResponse struct {
	Rows []struct {
		DimensionValues []struct {
			Value string `json:"value"`
		} `json:"dimensionValues"`
		MetricValues []struct {
			Value string `json:"value"`
		} `json:"metricValues"`
	} `json:"rows"`
}

// SyncProject 同步一个工程的 GSC/GA4 绑定；返回第一个失败原因。
// 按天指标同步覆盖当前周期与上一周期（2*days），以支持双周期环比计算。
func (s *Service) SyncProject(ctx context.Context, projectID string, days int) error {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if resolved == "" {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	days = clampSyncDays(days)
	bindings, err := s.Bindings(ctx, resolved)
	if err != nil {
		return err
	}
	props := map[string]string{}
	for _, row := range bindings {
		props[row.Provider] = strings.TrimSpace(row.Property)
	}
	if props[seoenums.ProviderGSC] == "" && props[seoenums.ProviderGA4] == "" {
		return nil
	}
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return err
	}
	if conn == nil {
		return seoenums.Err(seoenums.ErrNotConnected)
	}
	creds, err := s.loadGoogleCredentials(conn)
	if err != nil {
		return err
	}
	if creds.RefreshToken == "" {
		return seoenums.Err(seoenums.ErrNotConnected)
	}
	token, err := s.googleAccessToken(ctx, conn, creds)
	if err != nil {
		return err
	}
	start, end, prevStart, _ := s.googleReportPeriods(days)
	var firstErr error
	if props[seoenums.ProviderGSC] != "" {
		if _, err := s.syncGSC(ctx, token, resolved, props[seoenums.ProviderGSC], prevStart, start, end); err != nil {
			firstErr = err
		}
	}
	if props[seoenums.ProviderGA4] != "" {
		if err := s.syncGA4(ctx, token, resolved, props[seoenums.ProviderGA4], prevStart, start, end); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SyncAll 遍历工程列表，逐个同步已绑定工程；单个失败不阻塞其它工程。
func (s *Service) SyncAll(ctx context.Context, days int) {
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		logger.Scene("seo").Error(err, "读取工程列表失败，跳过本轮流量同步")
		return
	}
	for _, project := range projects {
		if err := s.SyncProject(ctx, project.ID, days); err != nil {
			logger.Scene("seo").With("project", project.ID).Error(err, "流量同步失败")
		}
	}
}

func (s *Service) syncGSC(ctx context.Context, token, projectID, property string, dailyStart, start, end time.Time) (bool, error) {
	s.markSync(ctx, projectID, seoenums.ProviderGSC, "running", "")
	daily, raw, err := s.gscFetch(ctx, token, property, "date", dailyStart, end, 1000)
	if err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGSC, err.Error())
		return false, fmt.Errorf("GSC 搜索表现读取失败: %w", err)
	}
	metrics, rows := gscDaily(daily)
	// daily 批次对外对齐当前周期 [start, end]，而 seo_daily_metrics 完整保存双周期 [dailyStart, end] 供环比。
	if err := s.storeGSCCollection(ctx, projectID, "daily", []string{"date"}, start, end, rows, raw); err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGSC, err.Error())
		return false, err
	}
	if err := s.m.UpsertDailyMetrics(ctx, projectID, metrics); err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGSC, err.Error())
		return false, err
	}

	partial := false
	pairResp, pairRaw, pairErr := s.gscFetchDimensions(ctx, token, property, []string{"query", "page"}, start, end, 1000)
	if pairErr != nil {
		partial = true
	} else if err := s.storeGSCCollection(ctx, projectID, "query_page", []string{"query", "page"},
		start, end, gscPairRows(pairResp), pairRaw); err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGSC, err.Error())
		return false, err
	}
	for _, detail := range []struct{ kind, dimension string }{
		{"query", "query"}, {"page", "page"}, {"country", "country"}, {"device", "device"},
	} {
		resp, raw, err := s.gscFetch(ctx, token, property, detail.dimension, start, end, 100)
		if err != nil {
			partial = true
			continue
		}
		rows := gscDetailRows(resp, detail.dimension)
		if err := s.storeGSCCollection(ctx, projectID, detail.kind, []string{detail.dimension}, start, end, rows, raw); err != nil {
			s.markSyncError(ctx, projectID, seoenums.ProviderGSC, err.Error())
			return false, err
		}
	}

	status := "complete"
	if partial {
		status = "partial"
	}
	if err := s.markSync(ctx, projectID, seoenums.ProviderGSC, status, ""); err != nil {
		return partial, err
	}
	return partial, nil
}

func (s *Service) syncGA4(ctx context.Context, token, projectID, property string, dailyStart, start, end time.Time) error {
	s.markSync(ctx, projectID, seoenums.ProviderGA4, "running", "")
	property = strings.TrimPrefix(strings.TrimSpace(property), "properties/")
	daily, raw, err := s.ga4Fetch(ctx, token, property, []string{"date"},
		[]string{"sessions", "totalUsers", "screenPageViews", "engagedSessions", "keyEvents"}, dailyStart, end, 1000)
	if err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGA4, err.Error())
		return fmt.Errorf("GA4 流量读取失败: %w", err)
	}
	metrics, rows := ga4Daily(daily, property)
	if err := s.storeGA4Collection(ctx, projectID, "daily", []string{"date"}, start, end, rows, raw); err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGA4, err.Error())
		return err
	}
	if err := s.m.UpsertDailyMetrics(ctx, projectID, metrics); err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGA4, err.Error())
		return err
	}

	landing, raw, err := s.ga4Fetch(ctx, token, property, []string{"landingPage"},
		[]string{"sessions", "totalUsers", "engagedSessions", "keyEvents"}, start, end, 100)
	if err != nil {
		return s.markSync(ctx, projectID, seoenums.ProviderGA4, "partial", "")
	}
	rows = ga4LandingRows(landing, property)
	if err := s.storeGA4Collection(ctx, projectID, "landing", []string{"landingPage"}, start, end, rows, raw); err != nil {
		s.markSyncError(ctx, projectID, seoenums.ProviderGA4, err.Error())
		return err
	}
	return s.markSync(ctx, projectID, seoenums.ProviderGA4, "complete", "")
}

func (s *Service) gscFetch(ctx context.Context, token, property, dimension string, start, end time.Time, limit int) (gscAPIResponse, []byte, error) {
	return s.gscFetchDimensions(ctx, token, property, []string{dimension}, start, end, limit)
}

func (s *Service) gscFetchDimensions(ctx context.Context, token, property string,
	dimensions []string, start, end time.Time, limit int) (gscAPIResponse, []byte, error) {
	body := map[string]any{
		"startDate":  start.Format("2006-01-02"),
		"endDate":    end.Format("2006-01-02"),
		"dimensions": dimensions,
		"rowLimit":   limit,
		"type":       "web",
		"dataState":  "final",
	}
	endpoint := strings.TrimRight(s.gscSearchURL, "/") + "/" + url.PathEscape(property) + "/searchAnalytics/query"
	raw, err := s.postGoogleJSON(ctx, endpoint, token, body)
	if err != nil {
		return gscAPIResponse{}, nil, err
	}
	var resp gscAPIResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return gscAPIResponse{}, nil, err
	}
	return resp, raw, nil
}

func gscPairRows(resp gscAPIResponse) []seomodel.GSCRow {
	rows := make([]seomodel.GSCRow, 0, len(resp.Rows))
	for i, item := range resp.Rows {
		if len(item.Keys) < 2 {
			continue
		}
		query, page := item.Keys[0], item.Keys[1]
		rows = append(rows, seomodel.GSCRow{
			RowIndex: i, SearchType: "web", DataState: "final",
			Query: &query, Page: &page,
			Clicks: item.Clicks, Impressions: item.Impressions,
			CTR: item.CTR, Position: item.Position,
			Dimensions: seomodel.RawJSON(`["query","page"]`),
			Keys:       seomodel.RawJSON(mustJSON(item.Keys)),
		})
	}
	return rows
}

func (s *Service) ga4Fetch(ctx context.Context, token, property string,
	dimensions, metrics []string, start, end time.Time, limit int) (ga4APIResponse, []byte, error) {
	dims := make([]map[string]string, 0, len(dimensions))
	for _, name := range dimensions {
		dims = append(dims, map[string]string{"name": name})
	}
	mets := make([]map[string]string, 0, len(metrics))
	for _, name := range metrics {
		mets = append(mets, map[string]string{"name": name})
	}
	body := map[string]any{
		"dateRanges": []map[string]string{{
			"startDate": start.Format("2006-01-02"),
			"endDate":   end.Format("2006-01-02"),
		}},
		"dimensions": dims,
		"metrics":    mets,
		"limit":      limit,
	}
	endpoint := strings.TrimRight(s.ga4ReportURL, "/") + "/" + url.PathEscape(property) + ":runReport"
	raw, err := s.postGoogleJSON(ctx, endpoint, token, body)
	if err != nil {
		return ga4APIResponse{}, nil, err
	}
	var resp ga4APIResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return ga4APIResponse{}, nil, err
	}
	return resp, raw, nil
}

func (s *Service) postGoogleJSON(ctx context.Context, endpoint, token string, body any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, seoenums.Err(seoenums.ErrOAuthFail)
	}
	return out, nil
}

func (s *Service) storeGSCCollection(ctx context.Context, projectID, kind string, dims []string,
	start, end time.Time, rows []seomodel.GSCRow, raw []byte) error {
	dimsJSON, _ := json.Marshal(dims)
	status := "complete"
	if len(rows) == 0 {
		status = "empty"
	}
	return s.m.ReplaceCollection(ctx, projectID, &seomodel.Collection{
		ProjectID: projectID, Provider: seoenums.ProviderGSC, Kind: kind, Source: "google", Status: status,
		RangeStart: start, RangeEnd: end,
		Dimensions: seomodel.RawJSON(dimsJSON), Warnings: seomodel.RawJSON(`[]`),
		ObservedAt: s.now(), RowCount: len(rows),
	}, rows, nil, raw)
}

func (s *Service) storeGA4Collection(ctx context.Context, projectID, kind string, dims []string,
	start, end time.Time, rows []seomodel.GA4Row, raw []byte) error {
	dimsJSON, _ := json.Marshal(dims)
	status := "complete"
	if len(rows) == 0 {
		status = "empty"
	}
	return s.m.ReplaceCollection(ctx, projectID, &seomodel.Collection{
		ProjectID: projectID, Provider: seoenums.ProviderGA4, Kind: kind, Source: "google", Status: status,
		RangeStart: start, RangeEnd: end,
		Dimensions: seomodel.RawJSON(dimsJSON), Warnings: seomodel.RawJSON(`[]`),
		ObservedAt: s.now(), RowCount: len(rows),
	}, nil, rows, raw)
}

func gscDaily(resp gscAPIResponse) ([]seomodel.DailyMetric, []seomodel.GSCRow) {
	metrics := make([]seomodel.DailyMetric, 0, len(resp.Rows)*4)
	rows := make([]seomodel.GSCRow, 0, len(resp.Rows))
	for i, row := range resp.Rows {
		if len(row.Keys) == 0 {
			continue
		}
		day, err := utils.ParseDateOnlyUTC(row.Keys[0])
		if err != nil {
			continue
		}
		addMetric := func(key string, value *float64) {
			if value != nil {
				metrics = append(metrics, seomodel.DailyMetric{Provider: seoenums.ProviderGSC, Day: day, Metric: key, Value: *value})
			}
		}
		addMetric("clicks", row.Clicks)
		addMetric("impressions", row.Impressions)
		addMetric("ctr", row.CTR)
		addMetric("position", row.Position)
		keys, _ := json.Marshal(row.Keys)
		rows = append(rows, seomodel.GSCRow{
			RowIndex: i, SearchType: "web", DataState: "final",
			Clicks: row.Clicks, Impressions: row.Impressions, CTR: row.CTR, Position: row.Position,
			Dimensions: seomodel.RawJSON(`["date"]`), Keys: seomodel.RawJSON(keys),
		})
	}
	return metrics, rows
}

func gscDetailRows(resp gscAPIResponse, dimension string) []seomodel.GSCRow {
	rows := make([]seomodel.GSCRow, 0, len(resp.Rows))
	dims, _ := json.Marshal([]string{dimension})
	for i, row := range resp.Rows {
		if len(row.Keys) == 0 {
			continue
		}
		value := row.Keys[0]
		keys, _ := json.Marshal(row.Keys)
		item := seomodel.GSCRow{
			RowIndex: i, SearchType: "web", DataState: "final",
			Clicks: row.Clicks, Impressions: row.Impressions, CTR: row.CTR, Position: row.Position,
			Dimensions: seomodel.RawJSON(dims), Keys: seomodel.RawJSON(keys),
		}
		switch dimension {
		case "query":
			item.Query = &value
		case "page":
			item.Page = &value
		case "country":
			item.Country = &value
		case "device":
			item.Device = &value
		}
		rows = append(rows, item)
	}
	return rows
}

func ga4Daily(resp ga4APIResponse, property string) ([]seomodel.DailyMetric, []seomodel.GA4Row) {
	metrics := make([]seomodel.DailyMetric, 0, len(resp.Rows)*5)
	rows := make([]seomodel.GA4Row, 0, len(resp.Rows))
	for i, row := range resp.Rows {
		if len(row.DimensionValues) == 0 {
			continue
		}
		day, err := parseGA4Date(row.DimensionValues[0].Value)
		if err != nil {
			continue
		}
		values := make(map[string]any)
		for j, name := range []string{"sessions", "totalUsers", "screenPageViews", "engagedSessions", "keyEvents"} {
			if j >= len(row.MetricValues) || strings.TrimSpace(row.MetricValues[j].Value) == "" {
				continue
			}
			var value float64
			if _, err := fmt.Sscan(row.MetricValues[j].Value, &value); err != nil {
				continue
			}
			values[name] = value
			metrics = append(metrics, seomodel.DailyMetric{Provider: seoenums.ProviderGA4, Day: day, Metric: name, Value: value})
		}
		dimensions, _ := json.Marshal(map[string]string{"date": row.DimensionValues[0].Value})
		metricJSON, _ := json.Marshal(values)
		rows = append(rows, seomodel.GA4Row{
			RowIndex: i, PropertyID: property,
			Dimensions: seomodel.RawJSON(dimensions), Metrics: seomodel.RawJSON(metricJSON),
		})
	}
	return metrics, rows
}

func ga4LandingRows(resp ga4APIResponse, property string) []seomodel.GA4Row {
	rows := make([]seomodel.GA4Row, 0, len(resp.Rows))
	for i, row := range resp.Rows {
		if len(row.DimensionValues) == 0 {
			continue
		}
		values := make(map[string]any)
		for j, name := range []string{"sessions", "totalUsers", "engagedSessions", "keyEvents"} {
			if j >= len(row.MetricValues) || strings.TrimSpace(row.MetricValues[j].Value) == "" {
				continue
			}
			var value float64
			if _, err := fmt.Sscan(row.MetricValues[j].Value, &value); err != nil {
				continue
			}
			values[name] = value
		}
		dimensions, _ := json.Marshal(map[string]string{"landingPage": row.DimensionValues[0].Value})
		metricJSON, _ := json.Marshal(values)
		rows = append(rows, seomodel.GA4Row{
			RowIndex: i, PropertyID: property,
			Dimensions: seomodel.RawJSON(dimensions), Metrics: seomodel.RawJSON(metricJSON),
		})
	}
	return rows
}

func parseGA4Date(raw string) (time.Time, error) {
	v := strings.TrimSpace(raw)
	if day, err := time.Parse("20060102", v); err == nil {
		return day, nil
	}
	return utils.ParseDateOnlyUTC(v)
}

func (s *Service) markSync(ctx context.Context, projectID, provider, status, errMsg string) error {
	writeCtx := ctx
	if status == "error" {
		var cancel context.CancelFunc
		writeCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
	}
	if err := s.m.UpdateBindingSync(writeCtx, projectID, provider, status, truncate(errMsg, 500), s.now()); err != nil {
		logger.Scene("seo.sync").With("project", projectID).With("provider", provider).With("status", status).
			Error(err, "更新第三方流量同步状态失败")
		return err
	}
	return nil
}

// markSyncError 用脱离取消信号的短超时上下文落库失败态，防止请求取消后 sync_status 永久卡在 running。
func (s *Service) markSyncError(ctx context.Context, projectID, provider, errMsg string) {
	_ = s.markSync(ctx, projectID, provider, "error", errMsg)
}

// googleReportPeriods 返回按 Google PT 时区对齐到昨天的当前周期 [start, end] 与上一周期 [prevStart, prevEnd]。
func (s *Service) googleReportPeriods(days int) (start, end, prevStart, prevEnd time.Time) {
	days = clampSyncDays(days)
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		loc = time.UTC
	}
	end = dateOnly(s.now().In(loc).AddDate(0, 0, -1))
	start = end.AddDate(0, 0, -(days - 1))
	prevEnd = start.AddDate(0, 0, -1)
	prevStart = prevEnd.AddDate(0, 0, -(days - 1))
	return start, end, prevStart, prevEnd
}

func (s *Service) googleReportRange(days int) (time.Time, time.Time) {
	start, end, _, _ := s.googleReportPeriods(days)
	return start, end
}

func clampSyncDays(days int) int {
	if days <= 0 {
		return defaultSyncDays
	}
	if days > maxSyncDays {
		return maxSyncDays
	}
	return days
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
