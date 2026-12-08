package seodto

// ResearchActionCard 是关键词研究动作目录项。
type ResearchActionCard struct {
	ID            string
	TitleKey      string
	TitleFallback string
	DescKey       string
	DescFallback  string
	NeedsKeywords bool
	NeedsTarget   bool
	NeedsDevice   bool
}

// ResearchRunRow 是最近研究拉取的一行。
type ResearchRunRow struct {
	ID            int64
	Action        string
	TitleKey      string
	TitleFallback string
	Status        string
	Cost          string
	CostKnown     bool
	Currency      string
	StartedAt     string
	Error         string
}

// ResearchPageResp 是关键词研究页的数据。
type ResearchPageResp struct {
	Projects []ProjectOption
	Selected string
	Actions  []ResearchActionCard
	Runs     []ResearchRunRow
	Limit    int
	Country  string
	Language string

	// DataForSEOReady 表示 DataForSEO 凭据已配置（未配置时拉取必然失败，页面直接引导去配置）。
	DataForSEOReady bool
}

// ResearchResultResp 是一次直接拉取的结果。
type ResearchResultResp struct {
	RunID         int64
	Action        string
	TitleKey      string
	TitleFallback string
	Status        string
	Cost          string
	CostKnown     bool
	Currency      string
	DurationMS    int
	Artifacts     int
	Output        ReportOutput
}
