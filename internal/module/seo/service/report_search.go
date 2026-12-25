package seoservice

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
)

type reportPair struct {
	Query       string
	URL         string
	Clicks      float64
	Impressions float64
	CTR         float64
	Position    float64
	HasClicks   bool
	HasImpr     bool
	HasCTR      bool
	HasPos      bool
}

type reportSearchSource struct {
	Rows           []reportPair
	Collection     *seomodel.Collection
	Invalid        int
	MissingMetrics int
	Capped         bool
}

var reportCTRBaseline = map[int]float64{
	1: 0.27, 2: 0.15, 3: 0.10, 4: 0.07, 5: 0.05,
	6: 0.035, 7: 0.025, 8: 0.02, 9: 0.015, 10: 0.012,
}

func (s *Service) loadReportSearch(ctx context.Context, projectID string) (*reportSearchSource, error) {
	collection, err := s.m.LatestCollection(ctx, projectID, seoenums.ProviderGSC, "query_page")
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return &reportSearchSource{}, nil
	}
	rows, err := s.m.GSCRowsLimited(ctx, projectID, collection.ID, 1001)
	if err != nil {
		return nil, err
	}
	source := &reportSearchSource{Collection: collection, Rows: make([]reportPair, 0, len(rows)), Capped: len(rows) >= 1000}
	for _, row := range rows {
		if row.Query == nil || row.Page == nil || strings.TrimSpace(*row.Query) == "" || strings.TrimSpace(*row.Page) == "" {
			source.Invalid++
			continue
		}
		pair := reportPair{
			Query: strings.TrimSpace(*row.Query), URL: strings.TrimSpace(*row.Page),
			HasClicks: row.Clicks != nil, HasImpr: row.Impressions != nil,
			HasCTR: row.CTR != nil, HasPos: row.Position != nil,
		}
		if row.Clicks != nil {
			pair.Clicks = *row.Clicks
		}
		if row.Impressions != nil {
			pair.Impressions = *row.Impressions
		}
		if row.CTR != nil {
			pair.CTR = *row.CTR
		}
		if row.Position != nil {
			pair.Position = *row.Position
		}
		if !pair.HasClicks || !pair.HasImpr || !pair.HasCTR || !pair.HasPos {
			source.MissingMetrics++
		}
		source.Rows = append(source.Rows, pair)
	}
	return source, nil
}

func reportTargetCTR(position float64) (float64, bool) {
	bucket := int(math.Round(position))
	if bucket < 1 {
		bucket = 1
	}
	if bucket > 10 {
		return 0, false
	}
	value, ok := reportCTRBaseline[bucket]
	return value, ok
}

func reportPositionProximity(position float64) float64 {
	value := (21 - position) / 10
	if value < 0.1 {
		value = 0.1
	}
	if value > 1 {
		value = 1
	}
	return value
}

func searchStatus(source *reportSearchSource) string {
	if source == nil || source.Collection == nil || source.Collection.Status != "complete" {
		return "partial"
	}
	return "complete"
}

func searchProvenance(source *reportSearchSource) seodto.ReportProvenance {
	if source == nil || source.Collection == nil {
		return seodto.ReportProvenance{Source: "gsc_query_page"}
	}
	c := source.Collection
	return seodto.ReportProvenance{
		Source: "gsc_query_page", CollectionID: c.ID,
		RangeStart: c.RangeStart.Format("2006-01-02"), RangeEnd: c.RangeEnd.Format("2006-01-02"),
		ObservedAt: c.ObservedAt.Format("2006-01-02 15:04"),
		RowCount:   len(source.Rows), Partial: c.Status != "complete",
	}
}

func searchCaveats(source *reportSearchSource) []seodto.ReportCaveat {
	caveats := make([]seodto.ReportCaveat, 0, 3)
	if source == nil || source.Collection == nil {
		return append(caveats, caveat("rptNoGSC", "还没有 query+page 采集批次，先同步流量数据。"))
	}
	if source.Collection.Status != "complete" {
		caveats = append(caveats, caveat("rptPartial", "采集批次不是 complete，结论只覆盖已返回的行。"))
	}
	if source.MissingMetrics > 0 || source.Invalid > 0 {
		caveats = append(caveats, caveat("rptNoMetrics", "部分行缺少查询、页面或指标，已跳过，不按 0 处理。"))
	}
	if source.Capped {
		caveats = append(caveats, caveat("rptCapped", "源行数达到采集上限，结论不是全量清单。"))
	}
	return caveats
}

func caveat(key, fallback string) seodto.ReportCaveat {
	return seodto.ReportCaveat{Key: key, Fallback: fallback}
}

func mergeCaveats(base []seodto.ReportCaveat, extra ...seodto.ReportCaveat) []seodto.ReportCaveat {
	out := append([]seodto.ReportCaveat{}, base...)
	seen := make(map[string]bool, len(out))
	for _, item := range out {
		seen[item.Key] = true
	}
	for _, item := range extra {
		if item.Key != "" && seen[item.Key] {
			continue
		}
		if item.Key != "" {
			seen[item.Key] = true
		}
		out = append(out, item)
	}
	return out
}

func reportMetric(key, fallback, value string) seodto.ReportMetric {
	return seodto.ReportMetric{LabelKey: key, LabelFallback: fallback, Value: value}
}

func reportColumn(key, fallback string) seodto.ReportColumn {
	return seodto.ReportColumn{LabelKey: key, LabelFallback: fallback}
}

func reportTextCell(value string) seodto.ReportCell {
	return seodto.ReportCell{Text: value}
}

func reportKeyCell(key, fallback string) seodto.ReportCell {
	return seodto.ReportCell{Key: key, Fallback: fallback}
}

func reportRow(cells ...seodto.ReportCell) seodto.ReportRow {
	return seodto.ReportRow{Cells: cells}
}

func reportTable(titleKey, titleFallback string, columns []seodto.ReportColumn, rows []seodto.ReportRow) seodto.ReportTable {
	return seodto.ReportTable{
		TitleKey: titleKey, TitleFallback: titleFallback, Columns: columns, Rows: rows,
	}
}

func reportNumber(value float64) string {
	if math.Abs(value-math.Round(value)) < 0.0001 {
		return fmt.Sprintf("%.0f", value)
	}
	return fmt.Sprintf("%.2f", value)
}

func reportPercent(value float64) string {
	return fmt.Sprintf("%.2f%%", value*100)
}

func reportLimit(value int) int {
	if value <= 0 {
		return 20
	}
	if value > 100 {
		return 100
	}
	return value
}

type quickWinItem struct {
	Pair       reportPair
	TargetCTR  float64
	ClickGap   float64
	FindingRef string
}

func analyzeQuickWins(rows []reportPair, limit, minImpressions int) ([]quickWinItem, int) {
	eligible := 0
	items := make([]quickWinItem, 0)
	for _, row := range rows {
		if !row.HasClicks || !row.HasImpr || !row.HasCTR || !row.HasPos {
			continue
		}
		if row.Position < 4 || row.Position > 10 || row.Impressions < float64(minImpressions) {
			continue
		}
		target, ok := reportTargetCTR(row.Position)
		if !ok || row.CTR >= target {
			continue
		}
		eligible++
		items = append(items, quickWinItem{
			Pair: row, TargetCTR: target,
			ClickGap: math.Max(0, target-row.CTR) * row.Impressions,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ClickGap != items[j].ClickGap {
			return items[i].ClickGap > items[j].ClickGap
		}
		if items[i].Pair.Impressions != items[j].Pair.Impressions {
			return items[i].Pair.Impressions > items[j].Pair.Impressions
		}
		if items[i].Pair.Query != items[j].Pair.Query {
			return items[i].Pair.Query < items[j].Pair.Query
		}
		return items[i].Pair.URL < items[j].Pair.URL
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, eligible
}

func reportQuickWins(source *reportSearchSource, limit, minImpressions int) (seodto.ReportOutput, []seodto.ReportFinding) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: searchCaveats(source), Provenance: searchProvenance(source),
	}
	if source == nil || source.Collection == nil {
		return output, nil
	}
	items, eligible := analyzeQuickWins(source.Rows, reportLimit(limit), minImpressions)
	if len(items) == 0 {
		output.Caveats = mergeCaveats(output.Caveats, caveat("rptNoCandidates", "当前窗口没有符合阈值的机会。"))
		output.Status = searchStatus(source)
		return output, nil
	}
	rows := make([]seodto.ReportRow, 0, len(items))
	findings := make([]seodto.ReportFinding, 0, len(items))
	totalGap := 0.0
	for _, item := range items {
		totalGap += item.ClickGap
		rows = append(rows, reportRow(
			reportTextCell(item.Pair.Query), reportTextCell(item.Pair.URL),
			reportTextCell(fmt.Sprintf("%.1f", item.Pair.Position)),
			reportTextCell(reportNumber(item.Pair.Clicks)), reportTextCell(reportNumber(item.Pair.Impressions)),
			reportTextCell(reportPercent(item.Pair.CTR)), reportTextCell(reportPercent(item.TargetCTR)),
			reportTextCell(reportNumber(item.ClickGap)),
		))
		findings = append(findings, seodto.ReportFinding{
			Code: "quick_win", Severity: "low", Query: item.Pair.Query, URL: item.Pair.URL,
			Score: item.ClickGap,
			Evidence: fmt.Sprintf("position=%.1f impressions=%.0f ctr=%.4f target=%.4f",
				item.Pair.Position, item.Pair.Impressions, item.Pair.CTR, item.TargetCTR),
		})
	}
	output.Status = searchStatus(source)
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumEligible", "候选数", reportNumber(float64(eligible))),
		reportMetric("rptSumReturned", "返回数", reportNumber(float64(len(items)))),
		reportMetric("rptSumGap", "点击缺口合计", reportNumber(totalGap)),
		reportMetric("rptSumMinImpr", "最小曝光", reportNumber(float64(minImpressions))),
	}
	output.Tables = []seodto.ReportTable{reportTable("rptTblQuickWins", "首页 CTR 机会",
		[]seodto.ReportColumn{
			reportColumn("rptColQuery", "查询"), reportColumn("rptColURL", "URL"),
			reportColumn("rptColPos", "平均位置"), reportColumn("rptColClicks", "点击"),
			reportColumn("rptColImpr", "曝光"), reportColumn("rptColCtr", "点击率"),
			reportColumn("rptColTarget", "目标 CTR"), reportColumn("rptColGap", "点击缺口"),
		}, rows)}
	output.Caveats = mergeCaveats(output.Caveats, caveat("rptBoundary", "位置与目标 CTR 是启发式阈值，不是排名或流量承诺。"))
	return output, findings
}

func reportCTRUnderperformers(source *reportSearchSource, limit, minImpressions int) (seodto.ReportOutput, []seodto.ReportFinding) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: searchCaveats(source), Provenance: searchProvenance(source),
	}
	if source == nil || source.Collection == nil {
		return output, nil
	}
	type item struct {
		pair        reportPair
		expectedCTR float64
		expected    float64
		gap         float64
	}
	items := make([]item, 0)
	eligible := 0
	for _, row := range source.Rows {
		if !row.HasClicks || !row.HasImpr || !row.HasCTR || !row.HasPos {
			continue
		}
		if row.Position <= 0 || row.Position >= 4 || row.Impressions < float64(minImpressions) {
			continue
		}
		target, ok := reportTargetCTR(row.Position)
		if !ok || row.CTR >= target*0.6 {
			continue
		}
		expected := target * row.Impressions
		eligible++
		items = append(items, item{pair: row, expectedCTR: target, expected: expected, gap: math.Max(0, expected-row.Clicks)})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].gap != items[j].gap {
			return items[i].gap > items[j].gap
		}
		return items[i].pair.Query < items[j].pair.Query
	})
	if len(items) > reportLimit(limit) {
		items = items[:reportLimit(limit)]
	}
	if len(items) == 0 {
		output.Caveats = mergeCaveats(output.Caveats, caveat("rptNoCandidates", "当前窗口没有符合阈值的机会。"))
		output.Status = searchStatus(source)
		return output, nil
	}
	rows := make([]seodto.ReportRow, 0, len(items))
	findings := make([]seodto.ReportFinding, 0, len(items))
	totalGap := 0.0
	for _, current := range items {
		totalGap += current.gap
		rows = append(rows, reportRow(
			reportTextCell(current.pair.Query), reportTextCell(current.pair.URL),
			reportTextCell(fmt.Sprintf("%.1f", current.pair.Position)),
			reportTextCell(reportPercent(current.pair.CTR)), reportTextCell(reportPercent(current.expectedCTR)),
			reportTextCell(reportNumber(current.pair.Impressions)), reportTextCell(reportNumber(current.gap)),
		))
		findings = append(findings, seodto.ReportFinding{
			Code: "ctr_underperformer", Severity: "low", Query: current.pair.Query, URL: current.pair.URL,
			Score: current.gap,
			Evidence: fmt.Sprintf("position=%.1f ctr=%.4f expected=%.4f impressions=%.0f",
				current.pair.Position, current.pair.CTR, current.expectedCTR, current.pair.Impressions),
		})
	}
	output.Status = searchStatus(source)
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumEligible", "候选数", reportNumber(float64(eligible))),
		reportMetric("rptSumReturned", "返回数", reportNumber(float64(len(items)))),
		reportMetric("rptSumGap", "点击缺口合计", reportNumber(totalGap)),
		reportMetric("rptSumMinImpr", "最小曝光", reportNumber(float64(minImpressions))),
	}
	output.Tables = []seodto.ReportTable{reportTable("rptTblCtrUnder", "CTR 低于基准",
		[]seodto.ReportColumn{
			reportColumn("rptColQuery", "查询"), reportColumn("rptColURL", "URL"),
			reportColumn("rptColPos", "平均位置"), reportColumn("rptColCtr", "点击率"),
			reportColumn("rptColTarget", "期望 CTR"), reportColumn("rptColImpr", "曝光"),
			reportColumn("rptColGap", "点击缺口"),
		}, rows)}
	output.Caveats = mergeCaveats(output.Caveats, caveat("rptBoundary", "位置低于 4、CTR 低于基准 0.6 倍才进入候选，属启发式阈值。"))
	return output, findings
}

func reportStrikingDistance(source *reportSearchSource, limit, minImpressions int) (seodto.ReportOutput, []seodto.ReportFinding) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: searchCaveats(source), Provenance: searchProvenance(source),
	}
	if source == nil || source.Collection == nil {
		return output, nil
	}
	type item struct {
		pair  reportPair
		score float64
	}
	items := make([]item, 0)
	for _, row := range source.Rows {
		if !row.HasImpr || !row.HasPos {
			continue
		}
		if row.Position <= 10 || row.Position > 20 || row.Impressions < float64(minImpressions) {
			continue
		}
		items = append(items, item{pair: row, score: row.Impressions * reportPositionProximity(row.Position)})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		if items[i].pair.Impressions != items[j].pair.Impressions {
			return items[i].pair.Impressions > items[j].pair.Impressions
		}
		return items[i].pair.Position < items[j].pair.Position
	})
	eligible := len(items)
	if len(items) > reportLimit(limit) {
		items = items[:reportLimit(limit)]
	}
	if len(items) == 0 {
		output.Caveats = mergeCaveats(output.Caveats, caveat("rptNoCandidates", "当前窗口没有符合阈值的机会。"))
		output.Status = searchStatus(source)
		return output, nil
	}
	rows := make([]seodto.ReportRow, 0, len(items))
	findings := make([]seodto.ReportFinding, 0, len(items))
	for _, current := range items {
		rows = append(rows, reportRow(
			reportTextCell(current.pair.Query), reportTextCell(current.pair.URL),
			reportTextCell(fmt.Sprintf("%.1f", current.pair.Position)),
			reportTextCell(reportNumber(current.pair.Impressions)), reportTextCell(reportNumber(current.pair.Clicks)),
			reportTextCell(reportNumber(current.score)),
		))
		findings = append(findings, seodto.ReportFinding{
			Code: "striking_distance", Severity: "low", Query: current.pair.Query, URL: current.pair.URL,
			Score: current.score, Evidence: fmt.Sprintf("position=%.1f impressions=%.0f", current.pair.Position, current.pair.Impressions),
		})
	}
	output.Status = searchStatus(source)
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumEligible", "候选数", reportNumber(float64(eligible))),
		reportMetric("rptSumReturned", "返回数", reportNumber(float64(len(items)))),
		reportMetric("rptSumMinImpr", "最小曝光", reportNumber(float64(minImpressions))),
	}
	output.Tables = []seodto.ReportTable{reportTable("rptTblStriking", "接近首页的查询",
		[]seodto.ReportColumn{
			reportColumn("rptColQuery", "查询"), reportColumn("rptColURL", "URL"),
			reportColumn("rptColPos", "平均位置"), reportColumn("rptColImpr", "曝光"),
			reportColumn("rptColClicks", "点击"), reportColumn("rptColScore", "优先级分数"),
		}, rows)}
	output.Caveats = mergeCaveats(output.Caveats, caveat("rptBoundary", "平均位置 10–20 是启发式边界，不是精确排名。"))
	return output, findings
}

func reportSecondPage(source *reportSearchSource, limit, minImpressions int) (seodto.ReportOutput, []seodto.ReportFinding) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: searchCaveats(source), Provenance: searchProvenance(source),
	}
	if source == nil || source.Collection == nil {
		return output, nil
	}
	type aggregate struct {
		url         string
		clicks      float64
		impressions float64
		weightedPos float64
		queryCount  int
		queries     map[string]bool
	}
	byURL := map[string]*aggregate{}
	for _, row := range source.Rows {
		if !row.HasClicks || !row.HasImpr || !row.HasPos {
			continue
		}
		if row.Position <= 10 || row.Position > 20 {
			continue
		}
		current := byURL[row.URL]
		if current == nil {
			current = &aggregate{url: row.URL, queries: map[string]bool{}}
			byURL[row.URL] = current
		}
		current.clicks += row.Clicks
		current.impressions += row.Impressions
		current.weightedPos += row.Position * row.Impressions
		current.queries[row.Query] = true
	}
	type item struct {
		aggregate
		position float64
		score    float64
	}
	items := make([]item, 0, len(byURL))
	for _, current := range byURL {
		if current.impressions < float64(minImpressions) || current.impressions <= 0 {
			continue
		}
		position := current.weightedPos / current.impressions
		items = append(items, item{
			aggregate: *current, position: position,
			score: current.impressions * reportPositionProximity(position),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		if items[i].impressions != items[j].impressions {
			return items[i].impressions > items[j].impressions
		}
		return items[i].url < items[j].url
	})
	eligible := len(items)
	if len(items) > reportLimit(limit) {
		items = items[:reportLimit(limit)]
	}
	if len(items) == 0 {
		output.Caveats = mergeCaveats(output.Caveats, caveat("rptNoCandidates", "当前窗口没有符合阈值的机会。"))
		output.Status = searchStatus(source)
		return output, nil
	}
	rows := make([]seodto.ReportRow, 0, len(items))
	findings := make([]seodto.ReportFinding, 0, len(items))
	for _, current := range items {
		ctr := 0.0
		if current.impressions > 0 {
			ctr = current.clicks / current.impressions
		}
		rows = append(rows, reportRow(
			reportTextCell(current.url), reportTextCell(reportNumber(float64(len(current.queries)))),
			reportTextCell(reportNumber(current.impressions)), reportTextCell(reportNumber(current.clicks)),
			reportTextCell(reportPercent(ctr)), reportTextCell(fmt.Sprintf("%.1f", current.position)),
			reportTextCell(reportNumber(current.score)),
		))
		findings = append(findings, seodto.ReportFinding{
			Code: "second_page", Severity: "low", URL: current.url, Score: current.score,
			Evidence: fmt.Sprintf("position=%.1f impressions=%.0f queries=%d", current.position, current.impressions, len(current.queries)),
		})
	}
	output.Status = searchStatus(source)
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumEligible", "候选页面", reportNumber(float64(eligible))),
		reportMetric("rptSumReturned", "返回页面", reportNumber(float64(len(items)))),
		reportMetric("rptSumMinImpr", "最小曝光", reportNumber(float64(minImpressions))),
	}
	output.Tables = []seodto.ReportTable{reportTable("rptTblSecond", "第二页机会",
		[]seodto.ReportColumn{
			reportColumn("rptColURL", "URL"), reportColumn("rptColQueries", "查询数"),
			reportColumn("rptColImpr", "曝光"), reportColumn("rptColClicks", "点击"),
			reportColumn("rptColCtr", "点击率"), reportColumn("rptColPos", "平均位置"),
			reportColumn("rptColScore", "优先级分数"),
		}, rows)}
	output.Caveats = mergeCaveats(output.Caveats, caveat("rptBoundary", "页面位置按曝光加权聚合；一个页面不等于一个搜索意图。"))
	return output, findings
}

func reportCannibalisation(source *reportSearchSource, limit, minImpressions int) (seodto.ReportOutput, []seodto.ReportFinding) {
	output := seodto.ReportOutput{
		Status: "empty", Summary: []seodto.ReportMetric{}, Tables: []seodto.ReportTable{},
		Caveats: searchCaveats(source), Provenance: searchProvenance(source),
	}
	if source == nil || source.Collection == nil {
		return output, nil
	}
	type pageAggregate struct {
		url         string
		clicks      float64
		impressions float64
		weightedPos float64
	}
	type queryGroup struct {
		query    string
		totalImp float64
		pages    map[string]*pageAggregate
		score    float64
		maxShare float64
		owner    string
	}
	groups := map[string]*queryGroup{}
	for _, row := range source.Rows {
		if !row.HasClicks || !row.HasImpr || !row.HasPos {
			continue
		}
		group := groups[row.Query]
		if group == nil {
			group = &queryGroup{query: row.Query, pages: map[string]*pageAggregate{}}
			groups[row.Query] = group
		}
		page := group.pages[row.URL]
		if page == nil {
			page = &pageAggregate{url: row.URL}
			group.pages[row.URL] = page
		}
		group.totalImp += row.Impressions
		page.clicks += row.Clicks
		page.impressions += row.Impressions
		page.weightedPos += row.Position * row.Impressions
	}
	eligibleGroups := make([]*queryGroup, 0)
	for _, group := range groups {
		if len(group.pages) < 2 || group.totalImp < float64(minImpressions) {
			continue
		}
		for _, page := range group.pages {
			if page.impressions > 0 {
				share := page.impressions / group.totalImp
				if share > group.maxShare {
					group.maxShare = share
					group.owner = page.url
				}
			}
		}
		group.score = group.totalImp * (1 - group.maxShare)
		eligibleGroups = append(eligibleGroups, group)
	}
	sort.SliceStable(eligibleGroups, func(i, j int) bool {
		if eligibleGroups[i].score != eligibleGroups[j].score {
			return eligibleGroups[i].score > eligibleGroups[j].score
		}
		if eligibleGroups[i].totalImp != eligibleGroups[j].totalImp {
			return eligibleGroups[i].totalImp > eligibleGroups[j].totalImp
		}
		return eligibleGroups[i].query < eligibleGroups[j].query
	})
	eligible := len(eligibleGroups)
	if len(eligibleGroups) > reportLimit(limit) {
		eligibleGroups = eligibleGroups[:reportLimit(limit)]
	}
	if len(eligibleGroups) == 0 {
		output.Caveats = mergeCaveats(output.Caveats, caveat("rptNoCandidates", "当前窗口没有多 URL 查询候选。"))
		output.Status = searchStatus(source)
		return output, nil
	}
	rows := make([]seodto.ReportRow, 0)
	findings := make([]seodto.ReportFinding, 0, len(eligibleGroups))
	for _, group := range eligibleGroups {
		urls := make([]string, 0, len(group.pages))
		for url := range group.pages {
			urls = append(urls, url)
		}
		sort.Strings(urls)
		for _, url := range urls {
			page := group.pages[url]
			share := 0.0
			position := 0.0
			if group.totalImp > 0 {
				share = page.impressions / group.totalImp
			}
			if page.impressions > 0 {
				position = page.weightedPos / page.impressions
			}
			rows = append(rows, reportRow(
				reportTextCell(group.query), reportTextCell(url),
				reportTextCell(reportNumber(page.impressions)), reportTextCell(reportPercent(share)),
				reportTextCell(reportNumber(page.clicks)), reportTextCell(fmt.Sprintf("%.1f", position)),
				reportTextCell(group.owner),
			))
		}
		findings = append(findings, seodto.ReportFinding{
			Code: "query_overlap", Severity: "low", Query: group.query, URL: group.owner,
			Score:    group.score,
			Evidence: fmt.Sprintf("pages=%d impressions=%.0f maxShare=%.4f", len(group.pages), group.totalImp, group.maxShare),
		})
	}
	output.Status = searchStatus(source)
	output.Summary = []seodto.ReportMetric{
		reportMetric("rptSumQueries", "重叠查询", reportNumber(float64(eligible))),
		reportMetric("rptSumReturned", "返回查询", reportNumber(float64(len(eligibleGroups)))),
		reportMetric("rptSumMinImpr", "最小曝光", reportNumber(float64(minImpressions))),
	}
	output.Tables = []seodto.ReportTable{reportTable("rptTblCannibal", "查询与 URL 重叠",
		[]seodto.ReportColumn{
			reportColumn("rptColQuery", "查询"), reportColumn("rptColURL", "URL"),
			reportColumn("rptColImpr", "曝光"), reportColumn("rptColShare", "曝光份额"),
			reportColumn("rptColClicks", "点击"), reportColumn("rptColPos", "平均位置"),
			reportColumn("rptColOwner", "建议主页面"),
		}, rows)}
	output.Caveats = mergeCaveats(output.Caveats, caveat("rptCannCaveat", "多 URL 只是复核候选，不能直接证明 cannibalisation；建议主页面按曝光机械选择。"))
	return output, findings
}
