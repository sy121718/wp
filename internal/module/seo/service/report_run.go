package seoservice

import (
	"context"
	"strings"
	"time"

	"go_wp/pkg/utils"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

const (
	reportRunListLimit = 20
	reportStaleAfter   = 15 * time.Minute
)

type reportParams struct {
	Limit          int    `json:"limit"`
	MinImpressions int    `json:"min_impressions"`
	URL            string `json:"url,omitempty"`
}

// ReportsPage 返回报告目录、最近运行与运行表单的默认值。
func (s *Service) ReportsPage(ctx context.Context, projectID string) (*seodto.ReportsPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	resp := &seodto.ReportsPageResp{
		Projects: projects, Selected: selected, Reports: ReportCatalog(),
		Runs: []seodto.ReportRunRow{}, Limit: 20, MinImpr: 100,
	}
	for _, card := range resp.Reports {
		if card.NeedsURL {
			resp.URLReports = append(resp.URLReports, card.ID)
		}
		if card.NeedsSearch {
			resp.SearchReports = append(resp.SearchReports, card.ID)
		}
	}
	if selected == "" {
		return resp, nil
	}
	resp.GoogleBound = s.googleBound(ctx, selected)
	_ = s.m.FailStaleReportRuns(ctx, selected, s.now().Add(-reportStaleAfter))
	runs, err := s.m.ListReportRuns(ctx, selected, reportRunListLimit)
	if err != nil {
		return nil, err
	}
	for i := range runs {
		resp.Runs = append(resp.Runs, reportRunRowOf(&runs[i]))
	}
	return resp, nil
}

// StartReport 创建报告批次并异步执行。
func (s *Service) StartReport(ctx context.Context, req *seodto.ReportRunReq) (int64, error) {
	if req == nil {
		return 0, seoenums.Err(seoenums.ErrReportInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	reportID := strings.TrimSpace(req.Report)
	card, ok := reportCardOf(reportID)
	if !isValidUUID(projectID) || !ok {
		return 0, seoenums.Err(seoenums.ErrReportInvalid)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = card.DefaultLimit
	}
	if limit > 100 {
		limit = 100
	}
	minImpressions := req.MinImpressions
	if minImpressions <= 0 {
		minImpressions = card.DefaultMinImpr
	}
	url := ""
	if card.NeedsURL {
		normalized, ok := normalizeHTTPURL(req.URL)
		if !ok {
			return 0, seoenums.Err(seoenums.ErrReportInvalid)
		}
		url = normalized
	}
	params := reportParams{Limit: limit, MinImpressions: minImpressions, URL: url}
	rawParams, err := json.Marshal(params)
	if err != nil {
		return 0, err
	}
	baseCtx, ok := s.beginBackgroundTask()
	if !ok {
		return 0, context.Canceled
	}
	// 先占并发槽位再写 DB，避免超限时遗留孤儿 queued 批次触发前端无限轮询。
	const maxConcurrentReports = 8
	s.reportMu.Lock()
	if len(s.reportCancels)+s.reportPending >= maxConcurrentReports {
		s.reportMu.Unlock()
		s.bgWg.Done()
		return 0, seoenums.Err(seoenums.ErrReportInvalid)
	}
	s.reportPending++
	s.reportMu.Unlock()

	_ = s.m.FailStaleReportRuns(ctx, projectID, s.now().Add(-reportStaleAfter))
	run := &seomodel.ReportRun{
		ReportID: reportID, Status: "queued", Params: seomodel.RawJSON(rawParams),
		StartedAt: s.now().UTC(),
	}
	if err := s.m.CreateReportRun(ctx, projectID, run); err != nil {
		s.reportMu.Lock()
		s.reportPending--
		s.reportMu.Unlock()
		s.bgWg.Done()
		return 0, err
	}
	runCtx, cancel := context.WithTimeout(baseCtx, 30*time.Minute)
	s.reportMu.Lock()
	s.reportPending--
	s.reportCancels[run.ID] = cancel
	s.reportMu.Unlock()
	go s.executeReport(runCtx, projectID, run, card, params)
	return run.ID, nil
}

func (s *Service) executeReport(ctx context.Context, projectID string, run *seomodel.ReportRun,
	card seodto.ReportCard, params reportParams) {
	defer s.bgWg.Done()
	defer func() {
		s.reportMu.Lock()
		cancel := s.reportCancels[run.ID]
		delete(s.reportCancels, run.ID)
		s.reportMu.Unlock()
		if cancel != nil {
			cancel()
		}
	}()
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Scene("seo.report").With("run", run.ID).Error(nil, "报告执行 panic")
			persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if _, werr := s.m.SetReportRunStatus(persistCtx, projectID, run.ID, "failed", "report_panic"); werr != nil {
				logger.Scene("seo.report").With("run", run.ID).Error(werr, "报告 panic 后回写失败态失败")
			}
		}
	}()
	if started, err := s.m.SetReportRunStatus(context.Background(), projectID, run.ID, "running", ""); err != nil || !started {
		return
	}
	output, findings, err := s.runReport(ctx, projectID, card.ID, params)
	finished := s.now().UTC()
	run.FinishedAt = &finished
	switch {
	case ctx.Err() != nil:
		run.Status = "cancelled"
		run.Error = "cancelled"
	case err != nil:
		logger.Scene("seo.report").With("run", run.ID).With("report", card.ID).Error(err, "报告执行失败")
		run.Status = "failed"
		run.Error = "report_failed"
	case output.Status == "complete":
		run.Status = "completed"
	case output.Status == "failed":
		run.Status = "failed"
		run.Error = "audit_failed"
	default:
		run.Status = "partial"
	}
	if err == nil || ctx.Err() != nil {
		writeReportOutput(run, output, findings)
	}
	if finishErr := s.m.FinishReportRun(context.Background(), projectID, run); finishErr != nil {
		logger.Scene("seo.report").With("run", run.ID).Error(finishErr, "报告结果落库失败")
	}
}

func writeReportOutput(run *seomodel.ReportRun, output seodto.ReportOutput, findings []seodto.ReportFinding) {
	if raw, err := json.Marshal(output); err == nil {
		run.Result = seomodel.RawJSON(raw)
	}
	if raw, err := json.Marshal(findings); err == nil {
		run.Findings = seomodel.RawJSON(raw)
	}
	if raw, err := json.Marshal(output.Caveats); err == nil {
		run.Caveats = seomodel.RawJSON(raw)
	}
	if raw, err := json.Marshal(output.Provenance); err == nil {
		run.Provenance = seomodel.RawJSON(raw)
	}
	if raw, err := json.Marshal(map[string]any{"source": output.Provenance.Source}); err == nil {
		run.Evidence = seomodel.RawJSON(raw)
	}
	if start, err := utils.ParseDateOnlyUTC(output.Provenance.RangeStart); err == nil {
		run.RangeStart = &start
	}
	if end, err := utils.ParseDateOnlyUTC(output.Provenance.RangeEnd); err == nil {
		run.RangeEnd = &end
	}
}

func (s *Service) runReport(ctx context.Context, projectID, reportID string,
	params reportParams) (seodto.ReportOutput, []seodto.ReportFinding, error) {
	if ctx.Err() != nil {
		return seodto.ReportOutput{Status: "empty"}, nil, ctx.Err()
	}
	switch reportID {
	case "search-performance-overview":
		return s.reportSearchOverview(ctx, projectID)
	case "quick-wins", "striking-distance", "second-page", "ctr-underperformers", "cannibalisation":
		source, err := s.loadReportSearch(ctx, projectID)
		if err != nil {
			return seodto.ReportOutput{}, nil, err
		}
		switch reportID {
		case "quick-wins":
			output, findings := reportQuickWins(source, params.Limit, params.MinImpressions)
			return output, findings, nil
		case "striking-distance":
			output, findings := reportStrikingDistance(source, params.Limit, params.MinImpressions)
			return output, findings, nil
		case "second-page":
			output, findings := reportSecondPage(source, params.Limit, params.MinImpressions)
			return output, findings, nil
		case "ctr-underperformers":
			output, findings := reportCTRUnderperformers(source, params.Limit, params.MinImpressions)
			return output, findings, nil
		default:
			output, findings := reportCannibalisation(source, params.Limit, params.MinImpressions)
			return output, findings, nil
		}
	case "index-coverage":
		return s.reportIndexCoverage(ctx, projectID, params.Limit)
	case "audit-page":
		output, findings := s.reportAuditPage(ctx, params.URL)
		return output, findings, nil
	default:
		return seodto.ReportOutput{}, nil, seoenums.Err(seoenums.ErrReportInvalid)
	}
}

// ReportRunDetail 返回单次报告运行；运行中的批次由页面轮询。
func (s *Service) ReportRunDetail(ctx context.Context, projectID string, runID int64) (*seodto.ReportRunDetailResp, error) {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) || runID <= 0 {
		return nil, seoenums.Err(seoenums.ErrReportInvalid)
	}
	run, err := s.m.ReportRunByID(ctx, projectID, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, seoenums.Err(seoenums.ErrReportMissing)
	}
	if isReportRunning(run.Status) && s.now().Sub(run.StartedAt) > reportStaleAfter {
		_ = s.m.FailStaleReportRuns(ctx, projectID, s.now().Add(-reportStaleAfter))
		run, err = s.m.ReportRunByID(ctx, projectID, runID)
		if err != nil || run == nil {
			return nil, seoenums.Err(seoenums.ErrReportMissing)
		}
	}
	card, _ := reportCardOf(run.ReportID)
	resp := &seodto.ReportRunDetailResp{
		ProjectID: projectID, ID: run.ID, ReportID: run.ReportID, TitleKey: card.TitleKey, TitleFallback: card.TitleFallback,
		Status: run.Status, StartedAt: run.StartedAt.Format("2006-01-02 15:04"),
		Warning: run.Warning, Error: run.Error, Running: isReportRunning(run.Status),
	}
	if run.FinishedAt != nil {
		resp.FinishedAt = run.FinishedAt.Format("2006-01-02 15:04")
	}
	if len(run.Result) > 0 {
		var output seodto.ReportOutput
		if err := json.Unmarshal(run.Result, &output); err == nil {
			resp.Output = output
			resp.HasResult = true
		} else {
			logger.Scene("seo.report").With("run", run.ID).Error(err, "报告结果无法解析")
		}
	}
	if len(run.Findings) > 0 {
		var findings []seodto.ReportFinding
		if err := json.Unmarshal(run.Findings, &findings); err == nil {
			resp.FindingCount = len(findings)
		}
	}
	resp.TaskCount = s.reportTaskCount(ctx, projectID, run.ID)
	return resp, nil
}

// CancelReport 取消排队或运行中的报告。
func (s *Service) CancelReport(ctx context.Context, projectID string, runID int64) error {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) || runID <= 0 {
		return seoenums.Err(seoenums.ErrReportInvalid)
	}
	run, err := s.m.ReportRunByID(ctx, projectID, runID)
	if err != nil {
		return err
	}
	if run == nil {
		return seoenums.Err(seoenums.ErrReportMissing)
	}
	if !isReportRunning(run.Status) {
		return seoenums.Err(seoenums.ErrReportInvalid)
	}
	cancelled, err := s.m.CancelReportRun(ctx, projectID, runID)
	if err != nil {
		return err
	}
	if !cancelled {
		return seoenums.Err(seoenums.ErrReportInvalid)
	}
	s.reportMu.Lock()
	cancel := s.reportCancels[runID]
	s.reportMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func isReportRunning(status string) bool {
	return status == "queued" || status == "running"
}

func reportRunRowOf(run *seomodel.ReportRun) seodto.ReportRunRow {
	card, _ := reportCardOf(run.ReportID)
	row := seodto.ReportRunRow{
		ID: run.ID, ReportID: run.ReportID, TitleKey: card.TitleKey, TitleFallback: card.TitleFallback,
		Status: run.Status, StartedAt: run.StartedAt.Format("2006-01-02 15:04"),
		Warning: run.Warning, Error: run.Error, Running: isReportRunning(run.Status),
		HasResult: len(run.Result) > 0,
	}
	if run.FinishedAt != nil {
		row.FinishedAt = run.FinishedAt.Format("2006-01-02 15:04")
	}
	return row
}
