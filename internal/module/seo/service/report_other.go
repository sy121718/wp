package seoservice

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
)

func (s *Service) reportSearchOverview(ctx context.Context, projectID string) (seodto.ReportOutput, []seodto.ReportFinding, error) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: []seodto.ReportCaveat{}, Provenance: seodto.ReportProvenance{Source: "gsc_daily"},
	}
	collection, err := s.m.LatestCollection(ctx, projectID, seoenums.ProviderGSC, "daily")
	if err != nil {
		return output, nil, err
	}
	if collection == nil {
		output.Caveats = append(output.Caveats, caveat("rptNoGSC", "还没有每日采集批次，先同步流量数据。"))
		return output, nil, nil
	}
	output.Provenance = seodto.ReportProvenance{
		Source: "gsc_daily", CollectionID: collection.ID,
		RangeStart: collection.RangeStart.Format("2006-01-02"), RangeEnd: collection.RangeEnd.Format("2006-01-02"),
		ObservedAt: collection.ObservedAt.Format("2006-01-02 15:04"),
		Partial:    collection.Status != "complete",
	}
	rangeStart := collection.RangeStart
	rangeEnd := collection.RangeEnd
	length := int(math.Round(rangeEnd.Sub(rangeStart).Hours()/24)) + 1
	previousEnd := rangeStart.AddDate(0, 0, -1)
	previousStart := previousEnd.AddDate(0, 0, -(length - 1))
	previous, err := s.dailyTotals(ctx, projectID, previousStart, previousEnd)
	if err != nil {
		return output, nil, err
	}
	// 兼容旧版双周期 daily 批次（range_start 为上一周期起点、range_end 与明细批次相同）：按同尾日的明细批次拆窗。
	if previous.days == 0 && length >= 2 {
		for _, kind := range []string{"query_page", "query", "page"} {
			companion, cerr := s.m.LatestCollection(ctx, projectID, seoenums.ProviderGSC, kind)
			if cerr != nil || companion == nil {
				continue
			}
			if companion.RangeEnd.Equal(rangeEnd) && companion.RangeStart.After(rangeStart) && !companion.RangeStart.After(rangeEnd) {
				previousStart = rangeStart
				previousEnd = companion.RangeStart.AddDate(0, 0, -1)
				rangeStart = companion.RangeStart
				output.Provenance.RangeStart = rangeStart.Format("2006-01-02")
				previous, err = s.dailyTotals(ctx, projectID, previousStart, previousEnd)
				if err != nil {
					return output, nil, err
				}
				break
			}
		}
	}
	current, err := s.dailyTotals(ctx, projectID, rangeStart, rangeEnd)
	if err != nil {
		return output, nil, err
	}
	if current.days == 0 {
		output.Caveats = append(output.Caveats, caveat("rptNoGSC", "每日采集批次没有可用指标。"))
		return output, nil, nil
	}
	if previous.days == 0 {
		output.Caveats = append(output.Caveats, caveat("rptNoPrevious", "没有上一窗口的每日数据，无法给出变化对比。"))
	}
	if collection.Status != "complete" {
		output.Caveats = append(output.Caveats, caveat("rptPartial", "采集批次不是 complete，合计只覆盖已返回的行。"))
	}
	rows := []seodto.ReportRow{
		reportRow(reportKeyCell("rptColClicks", "点击"), reportTextCell(reportNumber(current.clicks)), reportTextCell(reportOptional(previous.days > 0, previous.clicks))),
		reportRow(reportKeyCell("rptColImpr", "曝光"), reportTextCell(reportNumber(current.impressions)), reportTextCell(reportOptional(previous.days > 0, previous.impressions))),
		reportRow(reportKeyCell("rptColCtr", "点击率"), reportTextCell(reportPercent(current.ctr())), reportTextCell(reportOptionalPercent(previous.days > 0, previous.ctr()))),
		reportRow(reportKeyCell("rptColPos", "平均排名"), reportTextCell(fmt.Sprintf("%.1f", current.position())), reportTextCell(reportOptionalPosition(previous.days > 0, previous.position()))),
	}
	output.Status = "complete"
	if output.Provenance.Partial || previous.days == 0 {
		output.Status = "partial"
	}
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumClicks", "点击", reportNumber(current.clicks)),
		reportMetric("rptSumImpr", "曝光", reportNumber(current.impressions)),
		reportMetric("rptSumCtr", "点击率", reportPercent(current.ctr())),
		reportMetric("rptSumPos", "平均排名", fmt.Sprintf("%.1f", current.position())),
	}
	output.Tables = []seodto.ReportTable{
		reportTable("rptTblOverview", "窗口指标",
			[]seodto.ReportColumn{
				reportColumn("rptColMetric", "指标"), reportColumn("rptColCurrent", "当前窗口"),
				reportColumn("rptColPrevious", "上一窗口"),
			}, rows),
		reportTable("rptTblNext", "下一步报告",
			[]seodto.ReportColumn{reportColumn("rptColReport", "报告")},
			[]seodto.ReportRow{
				reportRow(reportKeyCell("rptQuickWins", "首页 CTR 机会")),
				reportRow(reportKeyCell("rptStriking", "接近首页的查询")),
				reportRow(reportKeyCell("rptCannibal", "查询与 URL 重叠")),
			}),
	}
	return output, nil, nil
}

type reportDailyTotals struct {
	days         int
	clicks       float64
	impressions  float64
	positionSum  float64
	positionDays int
}

func (d reportDailyTotals) ctr() float64 {
	if d.impressions <= 0 {
		return 0
	}
	return d.clicks / d.impressions
}

func (d reportDailyTotals) position() float64 {
	if d.positionDays <= 0 || d.positionSum <= 0 {
		return 0
	}
	return d.positionSum / float64(d.positionDays)
}

func (s *Service) dailyTotals(ctx context.Context, projectID string, from, to time.Time) (reportDailyTotals, error) {
	rows, err := s.m.DailyMetrics(ctx, projectID, seoenums.ProviderGSC, from, to)
	if err != nil {
		return reportDailyTotals{}, err
	}
	out := reportDailyTotals{}
	days := map[string]bool{}
	for _, row := range rows {
		days[row.Day.Format("2006-01-02")] = true
		switch row.Metric {
		case "clicks":
			out.clicks += row.Value
		case "impressions":
			out.impressions += row.Value
		case "position":
			out.positionSum += row.Value
			out.positionDays++
		}
	}
	out.days = len(days)
	return out, nil
}

func reportOptional(ok bool, value float64) string {
	if !ok {
		return "—"
	}
	return reportNumber(value)
}

func reportOptionalPercent(ok bool, value float64) string {
	if !ok {
		return "—"
	}
	return reportPercent(value)
}

func reportOptionalPosition(ok bool, value float64) string {
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%.1f", value)
}

func (s *Service) reportIndexCoverage(ctx context.Context, projectID string, limit int) (seodto.ReportOutput, []seodto.ReportFinding, error) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: []seodto.ReportCaveat{}, Provenance: seodto.ReportProvenance{Source: "index_coverage"},
	}
	snapshot, err := s.m.LatestIndexSnapshot(ctx, projectID)
	if err != nil {
		return output, nil, err
	}
	sitemapRows, err := s.m.SitemapURLs(ctx, projectID, 5000)
	if err != nil {
		return output, nil, err
	}
	search, err := s.loadReportSearch(ctx, projectID)
	if err != nil {
		return output, nil, err
	}
	provenance := seodto.ReportProvenance{
		Source: "index_coverage", SitemapRows: len(sitemapRows),
	}
	if search.Collection != nil {
		provenance.CollectionID = search.Collection.ID
		provenance.RangeStart = search.Collection.RangeStart.Format("2006-01-02")
		provenance.RangeEnd = search.Collection.RangeEnd.Format("2006-01-02")
		provenance.ObservedAt = search.Collection.ObservedAt.Format("2006-01-02 15:04")
		provenance.RowCount = len(search.Rows)
		provenance.Partial = search.Collection.Status != "complete"
	}
	if snapshot != nil {
		provenance.SnapshotID = snapshot.ID
	}
	output.Provenance = provenance
	if snapshot == nil {
		output.Caveats = append(output.Caveats, caveat("rptNoSnapshot", "没有 Page Indexing 快照；这里不推断已收录数量。"))
	}
	if len(sitemapRows) == 0 {
		output.Caveats = append(output.Caveats, caveat("rptNoSitemap", "还没有 Sitemap URL，先同步 Sitemap。"))
	}
	if search.Collection == nil {
		output.Caveats = append(output.Caveats, caveat("rptNoGSC", "还没有 query+page 采集批次。"))
	}
	searchByURL := map[string]float64{}
	for _, row := range search.Rows {
		key := reportURLKey(row.URL)
		if key != "" {
			searchByURL[key] += row.Impressions
		}
	}
	sitemapSet := map[string]string{}
	for _, row := range sitemapRows {
		key := reportURLKey(row.URL)
		if key != "" {
			sitemapSet[key] = row.URL
		}
	}
	both, sitemapOnly, searchOnly := 0, 0, 0
	sitemapSamples := make([]string, 0)
	searchSamples := make([]string, 0)
	for key, raw := range sitemapSet {
		if _, ok := searchByURL[key]; ok {
			both++
			continue
		}
		sitemapOnly++
		if len(sitemapSamples) < 20 {
			sitemapSamples = append(sitemapSamples, raw)
		}
	}
	sampleLimit := limit
	if sampleLimit <= 0 {
		sampleLimit = 20
	}
	if sampleLimit > 100 {
		sampleLimit = 100
	}
	for key := range searchByURL {
		if _, ok := sitemapSet[key]; ok {
			continue
		}
		searchOnly++
		if len(searchSamples) < sampleLimit {
			searchSamples = append(searchSamples, key)
		}
	}
	if snapshot != nil {
		output.Summary = append(output.Summary,
			reportMetric("rptSumIndexed", "已收录", reportNumber(float64(snapshot.Indexed))),
			reportMetric("rptSumExcluded", "未收录", reportNumber(float64(snapshot.NotIndexed))),
			reportMetric("rptSumTotal", "总数", reportNumber(float64(snapshot.Total))),
		)
	}
	if len(sitemapRows) > 0 {
		output.Summary = append(output.Summary,
			reportMetric("rptSumSitemap", "Sitemap URL", reportNumber(float64(len(sitemapRows)))),
		)
	}
	if search.Collection != nil {
		output.Summary = append(output.Summary,
			reportMetric("rptSumSearch", "有搜索曝光的页面", reportNumber(float64(len(searchByURL)))),
		)
	}
	sort.Strings(sitemapSamples)
	sort.Strings(searchSamples)
	rows := []seodto.ReportRow{
		reportRow(reportKeyCell("rptGroupBoth", "两边都有"), reportTextCell(reportNumber(float64(both)))),
		reportRow(reportKeyCell("rptGrpSitemap", "只在 Sitemap"), reportTextCell(reportNumber(float64(sitemapOnly)))),
		reportRow(reportKeyCell("rptGrpSearch", "只在搜索曝光"), reportTextCell(reportNumber(float64(searchOnly)))),
	}
	output.Tables = []seodto.ReportTable{reportTable("rptTblCoverage", "URL 分组",
		[]seodto.ReportColumn{reportColumn("rptColGroup", "分组"), reportColumn("rptColCount", "数量")}, rows)}
	if len(sitemapSamples) > 0 {
		sampleRows := make([]seodto.ReportRow, 0, len(sitemapSamples))
		for _, sample := range sitemapSamples {
			sampleRows = append(sampleRows, reportRow(reportTextCell(sample)))
		}
		output.Tables = append(output.Tables, reportTable("rptTblSitemap", "只在 Sitemap 的示例",
			[]seodto.ReportColumn{reportColumn("rptColURL", "URL")}, sampleRows))
	}
	if len(searchSamples) > 0 {
		sampleRows := make([]seodto.ReportRow, 0, len(searchSamples))
		for _, sample := range searchSamples {
			sampleRows = append(sampleRows, reportRow(reportTextCell(sample)))
		}
		output.Tables = append(output.Tables, reportTable("rptTblSearch", "只在搜索曝光的示例",
			[]seodto.ReportColumn{reportColumn("rptColURL", "URL")}, sampleRows))
	}
	output.Status = "complete"
	if snapshot == nil || len(sitemapRows) == 0 || search.Collection == nil || provenance.Partial {
		output.Status = "partial"
	}
	output.Caveats = mergeCaveats(output.Caveats,
		caveat("rptCoverage", "Sitemap 里有 URL 不代表已收录，搜索曝光里没有行也不代表未收录。"))
	findings := make([]seodto.ReportFinding, 0, len(sitemapSamples)+len(searchSamples))
	for _, sample := range sitemapSamples {
		findings = append(findings, seodto.ReportFinding{
			Code: "index_sitemap_only", Severity: "low", URL: sample, Evidence: "sitemap_only",
		})
	}
	for _, sample := range searchSamples {
		findings = append(findings, seodto.ReportFinding{
			Code: "index_search_only", Severity: "low", URL: sample, Evidence: "search_only",
		})
	}
	return output, findings, nil
}

func reportURLKey(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host) + path
}

func (s *Service) reportAuditPage(ctx context.Context, startURL string) (seodto.ReportOutput, []seodto.ReportFinding) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: []seodto.ReportCaveat{}, Provenance: seodto.ReportProvenance{Source: "crawl"},
	}
	outcome := runCrawlEngine(ctx, s.fetchTarget, startURL, 1, 0, s.crawlDelay, s.crawlUserAgent, s.now)
	if len(outcome.Pages) == 0 {
		output.Caveats = append(output.Caveats, caveat("rptAuditBlocked", "没有抓到页面，可能是目标被拒绝或 robots 不可用。"))
		output.Status = "partial"
		if outcome.Status == "failed" {
			output.Status = "failed"
		}
		return output, nil
	}
	page := outcome.Pages[0]
	output.Provenance.RowCount = len(outcome.Pages)
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumStatus", "HTTP 状态", reportNumber(float64(page.StatusCode))),
		reportMetric("rptSumFinalURL", "最终 URL", page.FinalURL),
		reportMetric("rptSumTitle", "标题", page.Title),
		reportMetric("rptSumCanonical", "canonical", page.CanonicalURL),
		reportMetric("rptSumNoindex", "noindex", reportBool(page.NoIndex)),
		reportMetric("rptSumMs", "响应耗时", fmt.Sprintf("%d ms", page.ResponseMS)),
	}
	findings := make([]seodto.ReportFinding, 0, len(outcome.Findings))
	rows := make([]seodto.ReportRow, 0, len(outcome.Findings))
	for _, finding := range outcome.Findings {
		findings = append(findings, seodto.ReportFinding{
			Code: finding.RuleID, Severity: finding.Severity, URL: page.RequestedURL, Evidence: finding.Detail,
		})
		severityKey, severityFallback := reportSeverityCell(finding.Severity)
		rows = append(rows, reportRow(
			reportKeyCell(severityKey, severityFallback),
			reportKeyCell(finding.RuleID, "规则命中"), reportTextCell(finding.Detail),
		))
	}
	output.Status = "complete"
	switch outcome.Status {
	case "failed":
		output.Status = "failed"
	case "partial", "cancelled":
		output.Status = "partial"
	}
	if page.ErrorCode != "" {
		output.Caveats = append(output.Caveats, caveat("rptAuditBlocked", "页面抓取未完成："+page.ErrorCode))
	}
	output.Caveats = append(output.Caveats, caveat("rptAuditNote", "单页结果不能外推到全站；抓取版本不等于 Google 索引版本。"))
	if len(rows) == 0 {
		output.Caveats = append(output.Caveats, caveat("rptNoCandidates", "本次没有命中页面规则。"))
	}
	if len(rows) > 0 {
		output.Tables = []seodto.ReportTable{reportTable("rptTblAudit", "页面规则命中",
			[]seodto.ReportColumn{
				reportColumn("rptColSeverity", "严重度"), reportColumn("rptColRule", "规则"),
				reportColumn("rptColEvidence", "证据"),
			}, rows)}
	}
	return output, findings
}

func reportBool(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func reportSeverityCell(severity string) (string, string) {
	switch severity {
	case "high":
		return "trfSevHigh", "高"
	case "medium":
		return "trfSevMedium", "中"
	default:
		return "trfSevLow", "低"
	}
}
