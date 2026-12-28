package seodto

import projectcontract "go_wp/internal/module/project/contract"

// ReportCard 是报告目录的一项。
type ReportCard struct {
	ID             string
	Category       string
	TitleKey       string
	TitleFallback  string
	DescKey        string
	DescFallback   string
	NeedsURL       bool
	NeedsSearch    bool
	DefaultLimit   int
	DefaultMinImpr int
}

// ReportRunRow 是最近报告批次的展示事实。
type ReportRunRow struct {
	ID            int64
	ReportID      string
	TitleKey      string
	TitleFallback string
	Status        string
	StartedAt     string
	FinishedAt    string
	Warning       string
	Error         string
	Running       bool
	HasResult     bool
}

// ReportsPageResp 是报告目录页的数据。
type ReportsPageResp struct {
	Projects                  []ProjectOption
	Sites                     []projectcontract.SiteResp
	Selected                  string
	SelectedSiteID            string
	Reports                   []ReportCard
	Runs                      []ReportRunRow
	Limit                     int
	MinImpr                   int
	URLReports, SearchReports []string

	// GoogleBound 表示该工程已绑定 GSC 或 GA4（未绑定时报告只能跑站内信号）。
	GoogleBound bool
}

// ReportMetric 是一条摘要指标；Value 由服务端按报告口径格式化。
type ReportMetric struct {
	LabelKey      string `json:"labelKey"`
	LabelFallback string `json:"labelFallback"`
	Value         string `json:"value"`
}

// ReportColumn 是结果表的一列。
type ReportColumn struct {
	LabelKey      string `json:"labelKey"`
	LabelFallback string `json:"labelFallback"`
}

// ReportCell 是结果表单元格；Key 非空时模板按 key 取词，否则显示 Text。
type ReportCell struct {
	Text     string `json:"text,omitempty"`
	Key      string `json:"key,omitempty"`
	Fallback string `json:"fallback,omitempty"`
}

// ReportRow 是结果表一行。
type ReportRow struct {
	Cells []ReportCell `json:"cells"`
}

// ReportTable 是报告中的一张结果表。
type ReportTable struct {
	TitleKey      string         `json:"titleKey"`
	TitleFallback string         `json:"titleFallback"`
	Columns       []ReportColumn `json:"columns"`
	Rows          []ReportRow    `json:"rows"`
}

// ReportCaveat 是报告口径与数据限制。
type ReportCaveat struct {
	Key      string `json:"key"`
	Fallback string `json:"fallback"`
}

// ReportProvenance 是报告的数据来源事实。
type ReportProvenance struct {
	Source       string `json:"source,omitempty"`
	CollectionID int64  `json:"collectionId,omitempty"`
	RangeStart   string `json:"rangeStart,omitempty"`
	RangeEnd     string `json:"rangeEnd,omitempty"`
	ObservedAt   string `json:"observedAt,omitempty"`
	RowCount     int    `json:"rowCount,omitempty"`
	Partial      bool   `json:"partial,omitempty"`
	SnapshotID   int64  `json:"snapshotId,omitempty"`
	SitemapRows  int    `json:"sitemapRows,omitempty"`
}

// ReportOutput 是落库并在页面展示的报告结果。
type ReportOutput struct {
	Status     string           `json:"status"`
	Summary    []ReportMetric   `json:"summary"`
	Tables     []ReportTable    `json:"tables"`
	Caveats    []ReportCaveat   `json:"caveats"`
	Provenance ReportProvenance `json:"provenance"`
}

// ReportFinding 是可追溯的报告发现；结果页之外仍保留逐条证据。
type ReportFinding struct {
	Code     string  `json:"code"`
	Severity string  `json:"severity"`
	Query    string  `json:"query,omitempty"`
	URL      string  `json:"url,omitempty"`
	Score    float64 `json:"score,omitempty"`
	Evidence string  `json:"evidence,omitempty"`
}

// ReportRunDetailResp 是单次报告运行的展示事实。
type ReportRunDetailResp struct {
	ProjectID     string
	ID            int64
	ReportID      string
	TitleKey      string
	TitleFallback string
	Status        string
	StartedAt     string
	FinishedAt    string
	Warning       string
	Error         string
	Running       bool
	HasResult     bool
	FindingCount  int
	TaskCount     int64
	Output        ReportOutput
}
