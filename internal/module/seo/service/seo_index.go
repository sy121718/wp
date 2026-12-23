package seoservice

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
)

const (
	indexReasonMax   = 100
	indexURLMax      = 5000
	indexURLPageSize = 50
	indexURLPageMax  = 200
)

type indexReasonInput struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

type indexURLInput struct {
	URL         string `json:"url"`
	State       string `json:"state"`
	Reason      string `json:"reason"`
	LastCrawled string `json:"last_crawled"`
}

// IndexingPage 汇总索引收录页壳的工程与当前选择。
func (s *Service) IndexingPage(ctx context.Context, projectID string, runID int64, siteID ...string) (*seodto.IndexingPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	resp := &seodto.IndexingPageResp{Projects: projects, Selected: selected, SelectedSiteID: firstTrimmed(siteID), Run: runID}
	if selected == "" {
		return resp, nil
	}
	summary, err := s.IndexSummary(ctx, selected)
	if err != nil {
		return nil, err
	}
	resp.Summary = summary
	reasons, err := s.IndexReasons(ctx, selected)
	if err != nil {
		return nil, err
	}
	resp.Reasons = reasons
	return resp, nil
}

// ImportIndexSnapshot 校验守恒关系后覆盖同报表日的快照。
func (s *Service) ImportIndexSnapshot(ctx context.Context, req *seodto.IndexSnapshotReq) error {
	if req == nil || !isValidUUID(req.Project) || req.Indexed == nil || req.NotIndexed == nil {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	reportDate, err := time.Parse("2006-01-02", strings.TrimSpace(req.ReportDate))
	if err != nil {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	today := s.now()
	if reportDate.After(today.AddDate(0, 0, 1)) {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	reasons, err := decodeIndexReasons(req.Reasons)
	if err != nil {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	reasonSum, err := validateIndexCounts(*req.Indexed, *req.NotIndexed, reasons)
	if err != nil {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	urls, err := decodeIndexURLs(req.URLs)
	if err != nil {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	var indexedEvidence, notIndexedEvidence int
	for _, item := range urls {
		switch item.State {
		case "indexed":
			indexedEvidence++
		case "not_indexed":
			notIndexedEvidence++
		}
	}
	if indexedEvidence > *req.Indexed || notIndexedEvidence > *req.NotIndexed {
		return seoenums.Err(seoenums.ErrIndexInvalid)
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	rawReasons, err := json.Marshal(reasons)
	if err != nil {
		return err
	}
	evidence, err := json.Marshal(map[string]any{
		"url_evidence_count": len(urls),
		"has_url_evidence":   len(urls) > 0,
	})
	if err != nil {
		return err
	}
	snapshot := &seomodel.IndexSnapshot{
		ObservedAt: s.now().UTC(),
		ReportDate: reportDate,
		Indexed:    *req.Indexed,
		NotIndexed: *req.NotIndexed,
		Total:      *req.Indexed + *req.NotIndexed,
		Reasons:    seomodel.RawJSON(rawReasons),
		ReasonSum:  reasonSum,
		Source:     source,
		Evidence:   seomodel.RawJSON(evidence),
	}
	return s.m.ReplaceIndexSnapshot(ctx, strings.TrimSpace(req.Project), snapshot, urls)
}

// IndexSummary 读取最近一份快照；缺失时明确返回 HasSnapshot=false。
func (s *Service) IndexSummary(ctx context.Context, projectID string) (*seodto.IndexSummaryResp, error) {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	snapshot, err := s.m.LatestIndexSnapshot(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return &seodto.IndexSummaryResp{}, nil
	}
	count, err := s.m.IndexURLCount(ctx, projectID, snapshot.ID)
	if err != nil {
		return nil, err
	}
	return &seodto.IndexSummaryResp{
		HasSnapshot: true,
		ReportDate:  snapshot.ReportDate.Format("2006-01-02"),
		ObservedAt:  snapshot.ObservedAt.Format("2006-01-02 15:04"),
		Source:      snapshot.Source,
		Indexed:     snapshot.Indexed,
		NotIndexed:  snapshot.NotIndexed,
		Total:       snapshot.Total,
		URLCount:    count,
	}, nil
}

// IndexReasons 读取最近快照的未收录原因分布。
func (s *Service) IndexReasons(ctx context.Context, projectID string) (*seodto.IndexReasonsResp, error) {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	snapshot, err := s.m.LatestIndexSnapshot(ctx, projectID)
	if err != nil {
		return nil, err
	}
	// 同 sitemap：面板里的导入 / 体检表单要提交 project，空 id 会被判 400。
	if snapshot == nil {
		return &seodto.IndexReasonsResp{ProjectID: projectID}, nil
	}
	var reasons []indexReasonInput
	if len(snapshot.Reasons) > 0 {
		if err := json.Unmarshal(snapshot.Reasons, &reasons); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(reasons, func(i, j int) bool {
		if reasons[i].Count != reasons[j].Count {
			return reasons[i].Count > reasons[j].Count
		}
		return reasons[i].Reason < reasons[j].Reason
	})
	rows := make([]seodto.IndexReasonRow, 0, len(reasons))
	for _, item := range reasons {
		share := 0.0
		if snapshot.NotIndexed > 0 {
			share = float64(item.Count) / float64(snapshot.NotIndexed) * 100
		}
		rows = append(rows, seodto.IndexReasonRow{
			Reason: item.Reason, Count: item.Count, Share: share,
		})
	}
	return &seodto.IndexReasonsResp{
		ProjectID: projectID, HasSnapshot: true, Rows: rows, Total: snapshot.NotIndexed,
	}, nil
}

// IndexURLs 分页读取某原因下的 URL 证据。
func (s *Service) IndexURLs(ctx context.Context, projectID, reason string, page int) (*seodto.IndexURLsResp, error) {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	snapshot, err := s.m.LatestIndexSnapshot(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return &seodto.IndexURLsResp{Reason: reason}, nil
	}
	paging := pagination.NormalizePaging(page, 0, indexURLPageSize, indexURLPageMax)
	rows, total, err := s.m.IndexURLs(ctx, projectID, snapshot.ID, strings.TrimSpace(reason),
		paging.Offset, paging.Size)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, paging.Page, paging.Size)
	if total > 0 && pg.Page != paging.Page {
		rows, _, err = s.m.IndexURLs(ctx, projectID, snapshot.ID, strings.TrimSpace(reason), pg.Start-1, paging.Size)
		if err != nil {
			return nil, err
		}
	}
	out := make([]seodto.IndexURLRow, 0, len(rows))
	for _, row := range rows {
		lastCrawled := ""
		if row.LastCrawled != nil {
			lastCrawled = row.LastCrawled.Format("2006-01-02")
		}
		out = append(out, seodto.IndexURLRow{
			URL: row.URL, State: row.State, Reason: row.Reason, LastCrawled: lastCrawled,
		})
	}
	return &seodto.IndexURLsResp{
		HasSnapshot: true, SnapshotID: snapshot.ID, Reason: strings.TrimSpace(reason),
		Rows: out, Total: total,
		Pagination: pg,
	}, nil
}

// validateIndexCounts 校验 indexed + not_indexed = total 以及原因计数与未收录守恒。
func validateIndexCounts(indexed, notIndexed int, reasons []indexReasonInput) (int, error) {
	if indexed < 0 || notIndexed < 0 {
		return 0, seoenums.Err(seoenums.ErrIndexInvalid)
	}
	total := 0
	for _, item := range reasons {
		if item.Count < 0 {
			return 0, seoenums.Err(seoenums.ErrIndexInvalid)
		}
		total += item.Count
	}
	if total != notIndexed {
		return 0, seoenums.Err(seoenums.ErrIndexInvalid)
	}
	return total, nil
}

func decodeIndexReasons(raw string) ([]indexReasonInput, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, seoenums.Err(seoenums.ErrIndexInvalid)
	}
	var reasons []indexReasonInput
	if err := json.Unmarshal([]byte(raw), &reasons); err != nil {
		return nil, err
	}
	if len(reasons) > indexReasonMax {
		return nil, seoenums.Err(seoenums.ErrIndexInvalid)
	}
	seen := make(map[string]bool, len(reasons))
	total := 0
	for i := range reasons {
		reasons[i].Reason = strings.TrimSpace(reasons[i].Reason)
		if reasons[i].Reason == "" || len(reasons[i].Reason) > 200 || reasons[i].Count < 0 {
			return nil, seoenums.Err(seoenums.ErrIndexInvalid)
		}
		if reasons[i].Count == 0 {
			continue
		}
		if seen[reasons[i].Reason] {
			return nil, seoenums.Err(seoenums.ErrIndexInvalid)
		}
		seen[reasons[i].Reason] = true
		total += reasons[i].Count
	}
	if total > 10_000_000 {
		return nil, seoenums.Err(seoenums.ErrIndexInvalid)
	}
	return reasons, nil
}

func decodeIndexURLs(raw string) ([]seomodel.IndexURL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var items []indexURLInput
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, err
	}
	if len(items) > indexURLMax {
		return nil, seoenums.Err(seoenums.ErrIndexInvalid)
	}
	seen := make(map[string]bool, len(items))
	out := make([]seomodel.IndexURL, 0, len(items))
	for _, item := range items {
		normalized, ok := normalizeHTTPURL(item.URL)
		if !ok || seen[normalized] {
			return nil, seoenums.Err(seoenums.ErrIndexInvalid)
		}
		seen[normalized] = true
		state := strings.TrimSpace(item.State)
		reason := strings.TrimSpace(item.Reason)
		if state != "indexed" && state != "not_indexed" {
			return nil, seoenums.Err(seoenums.ErrIndexInvalid)
		}
		if state == "indexed" {
			reason = ""
		}
		var lastCrawled *time.Time
		if strings.TrimSpace(item.LastCrawled) != "" {
			parsed, err := time.Parse("2006-01-02", strings.TrimSpace(item.LastCrawled))
			if err != nil {
				return nil, seoenums.Err(seoenums.ErrIndexInvalid)
			}
			lastCrawled = &parsed
		}
		out = append(out, seomodel.IndexURL{
			URL: normalized, State: state, Reason: reason, LastCrawled: lastCrawled,
		})
	}
	return out, nil
}

func normalizeHTTPURL(raw string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", false
	}
	parsed.Fragment = ""
	normalized := parsed.String()
	if len(normalized) > 2000 {
		return "", false
	}
	return normalized, true
}

// OpenAPIAudit 聚合站点收录摘要、Sitemap 与抓取诊断面板数据供 Open API v1 返回。
func (s *Service) OpenAPIAudit(ctx context.Context, projectID string, runID int64) (*seodto.OpenAPIAuditResp, error) {
	indexing, err := s.IndexSummary(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sitemap, err := s.SitemapPanel(ctx, projectID)
	if err != nil {
		return nil, err
	}
	crawl, err := s.CrawlPanel(ctx, projectID, runID)
	if err != nil {
		return nil, err
	}
	return &seodto.OpenAPIAuditResp{
		ProjectID: projectID,
		Indexing:  indexing,
		Sitemap:   sitemap,
		Crawl:     crawl,
	}, nil
}
