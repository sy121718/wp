package seoservice

import (
	"context"
	"fmt"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	"go_wp/pkg/logger"
)

const (
	crawlPanelRuns     = 10
	crawlPanelFindings = 200
	crawlStaleAfter    = 15 * time.Minute
)

// StartCrawl 落一条排队批次并异步执行受限抓取。
func (s *Service) StartCrawl(ctx context.Context, projectID, rawURL string, maxPages, maxDepth int) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	startURL, ok := normalizeHTTPURL(rawURL)
	if !isValidUUID(projectID) || !ok {
		return 0, seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	if maxPages <= 0 {
		maxPages = crawlDefaultPages
	}
	if maxPages > 20 {
		maxPages = 20
	}
	if maxDepth < 0 {
		maxDepth = 0
	}
	if maxDepth > 3 {
		maxDepth = 3
	}
	baseCtx, ok := s.beginBackgroundTask()
	if !ok {
		return 0, context.Canceled
	}
	if err := s.m.FailStaleCrawlRuns(ctx, projectID, s.now().Add(-crawlStaleAfter)); err != nil {
		s.bgWg.Done()
		logger.Scene("seo.crawl").With("project", projectID).Error(err, "清理过期抓取任务失败")
		return 0, err
	}
	run := &seomodel.CrawlRun{
		StartURL: startURL, Status: "queued", MaxPages: maxPages, MaxDepth: maxDepth,
		StartedAt: s.now().UTC(), Evidence: seomodel.RawJSON(`{}`),
	}
	if err := s.m.CreateCrawlRunIfIdle(ctx, projectID, run); err != nil {
		s.bgWg.Done()
		return 0, err
	}
	runCtx, cancel := context.WithTimeout(baseCtx, 30*time.Minute)
	s.crawlMu.Lock()
	s.crawlCancels[run.ID] = cancel
	s.crawlMu.Unlock()
	go s.executeCrawl(runCtx, projectID, run, startURL, maxPages, maxDepth)
	return run.ID, nil
}

func (s *Service) executeCrawl(ctx context.Context, projectID string, run *seomodel.CrawlRun,
	startURL string, maxPages, maxDepth int) {
	defer s.bgWg.Done()
	defer func() {
		s.crawlMu.Lock()
		cancel := s.crawlCancels[run.ID]
		delete(s.crawlCancels, run.ID)
		s.crawlMu.Unlock()
		if cancel != nil {
			cancel()
		}
	}()
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Scene("seo.crawl").With("project", projectID).With("run", run.ID).
				Error(fmt.Errorf("panic recovered: %v", recovered), "抓取执行 panic")
			persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if _, werr := s.m.SetCrawlRunStatus(persistCtx, projectID, run.ID, "failed", "internal_error"); werr != nil {
				logger.Scene("seo.crawl").With("project", projectID).With("run", run.ID).
					Error(werr, "抓取 panic 后回写失败态失败")
			}
		}
	}()
	if started, err := s.m.SetCrawlRunStatus(context.Background(), projectID, run.ID, "running", ""); err != nil || !started {
		return
	}
	outcome := runCrawlEngine(ctx, s.fetchTarget, startURL, maxPages, maxDepth,
		s.crawlDelay, s.crawlUserAgent, s.now)
	if ctx.Err() != nil {
		outcome.Status = "cancelled"
	}
	finished := s.now().UTC()
	run.Status = outcome.Status
	run.Error = outcome.Error
	run.Evidence = seomodel.RawJSON(outcome.Evidence)
	run.FinishedAt = &finished

	pages := make([]seomodel.CrawlPage, 0, len(outcome.Pages))
	for _, page := range outcome.Pages {
		pages = append(pages, seomodel.CrawlPage{
			RequestedURL: page.RequestedURL, FinalURL: page.FinalURL,
			StatusCode: page.StatusCode, ContentType: page.ContentType,
			Title: page.Title, MetaDescription: page.MetaDescription,
			CanonicalURL: page.CanonicalURL, CanonicalStatus: page.CanonicalStatus,
			MetaRobots: page.MetaRobots, NoIndex: page.NoIndex, NoFollow: page.NoFollow,
			ResponseMS: page.ResponseMS, ErrorCode: page.ErrorCode, ErrorMessage: page.ErrorMessage,
			Evidence: seomodel.RawJSON(page.Evidence),
		})
	}
	links := make([]seomodel.CrawlLink, 0, len(outcome.Links))
	for _, link := range outcome.Links {
		links = append(links, seomodel.CrawlLink{
			FromRequestedURL: link.FromRequestedURL, ToURL: link.ToURL,
			Internal: link.Internal, Anchor: link.Anchor,
		})
	}
	findings := make([]seomodel.RuleFinding, 0, len(outcome.Findings))
	for _, finding := range outcome.Findings {
		findings = append(findings, seomodel.RuleFinding{
			PageRequestedURL: finding.PageRequestedURL, URL: finding.PageRequestedURL,
			RuleID: finding.RuleID, Category: finding.Category,
			Severity: finding.Severity, Detail: finding.Detail,
		})
	}
	if err := s.m.SaveCrawlResult(context.Background(), projectID, run, pages, links, findings); err != nil {
		logger.Scene("seo.crawl").With("project", projectID).With("run", run.ID).
			Error(err, "保存抓取结果失败")
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if _, werr := s.m.SetCrawlRunStatus(persistCtx, projectID, run.ID, "failed", "save_failed"); werr != nil {
			logger.Scene("seo.crawl").With("project", projectID).With("run", run.ID).
				Error(werr, "保存抓取结果失败后回写失败态失败")
		}
	}
}

// CrawlPanel 返回批次列表与选中批次的规则证据。
func (s *Service) CrawlPanel(ctx context.Context, projectID string, runID int64) (*seodto.CrawlPanelResp, error) {
	return s.crawlPanel(ctx, projectID, runID, true)
}

// 后台查看时沿用过期批次清理，开放接口的审计只读取已有证据。
func (s *Service) crawlPanel(ctx context.Context, projectID string, runID int64, markStale bool) (*seodto.CrawlPanelResp, error) {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	runs, err := s.m.ListCrawlRuns(ctx, projectID, crawlPanelRuns)
	if err != nil {
		return nil, err
	}
	selected, err := s.selectedCrawlRun(ctx, projectID, runID, runs)
	if err != nil {
		return nil, err
	}
	if markStale && selected != nil && isCrawlRunning(selected.Status) &&
		s.now().Sub(selected.StartedAt) > crawlStaleAfter {
		_ = s.m.FailStaleCrawlRuns(ctx, projectID, s.now().Add(-crawlStaleAfter))
		runs, err = s.m.ListCrawlRuns(ctx, projectID, crawlPanelRuns)
		if err != nil {
			return nil, err
		}
		selected, err = s.selectedCrawlRun(ctx, projectID, runID, runs)
		if err != nil {
			return nil, err
		}
	}
	resp := &seodto.CrawlPanelResp{ProjectID: projectID}
	for i := range runs {
		resp.Runs = append(resp.Runs, crawlRunRowOf(&runs[i]))
	}
	if selected == nil {
		return resp, nil
	}
	resp.HasRun = true
	resp.SelectedRun = crawlRunRowOf(selected)
	resp.Running = isCrawlRunning(selected.Status)
	findings, err := s.m.CrawlFindings(ctx, projectID, selected.ID, crawlPanelFindings)
	if err != nil {
		return nil, err
	}
	for _, finding := range findings {
		resp.Findings = append(resp.Findings, seodto.CrawlFindingRow{
			RuleID: finding.RuleID, Category: finding.Category,
			Severity: finding.Severity, URL: finding.URL, Detail: finding.Detail,
		})
	}
	resp.HasFindings = len(resp.Findings) > 0
	return resp, nil
}

// CancelCrawl 取消排队中或运行中的抓取批次。
func (s *Service) CancelCrawl(ctx context.Context, projectID string, runID int64) error {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) || runID <= 0 {
		return seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	run, err := s.m.CrawlRunByID(ctx, projectID, runID)
	if err != nil {
		return err
	}
	if run == nil {
		return seoenums.Err(seoenums.ErrCrawlMissing)
	}
	if !isCrawlRunning(run.Status) {
		return seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	cancelled, err := s.m.CancelCrawlRun(ctx, projectID, runID)
	if err != nil {
		return err
	}
	if !cancelled {
		return seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	s.crawlMu.Lock()
	cancel := s.crawlCancels[runID]
	s.crawlMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (s *Service) selectedCrawlRun(ctx context.Context, projectID string, runID int64,
	runs []seomodel.CrawlRun) (*seomodel.CrawlRun, error) {
	if runID > 0 {
		selected, err := s.m.CrawlRunByID(ctx, projectID, runID)
		if err != nil {
			return nil, err
		}
		if selected == nil {
			return nil, seoenums.Err(seoenums.ErrCrawlMissing)
		}
		return selected, nil
	}
	if len(runs) == 0 {
		return nil, nil
	}
	return &runs[0], nil
}

func isCrawlRunning(status string) bool {
	return status == "queued" || status == "running"
}

func crawlRunRowOf(run *seomodel.CrawlRun) seodto.CrawlRunRow {
	row := seodto.CrawlRunRow{
		CanCancel: isCrawlRunning(run.Status),
		ID:        run.ID, Status: run.Status, StartURL: run.StartURL,
		PagesFetched: run.PagesFetched, FindingsCount: run.FindingsCount,
		StartedAt: run.StartedAt.Format("2006-01-02 15:04"), Error: run.Error,
	}
	if run.FinishedAt != nil {
		row.FinishedAt = run.FinishedAt.Format("2006-01-02 15:04")
	}
	return row
}
