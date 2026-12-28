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
	CanView       bool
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
	KeywordActions, TargetActions, DeviceActions []string
	Result                                       *ResearchResultResp
	Projects                                     []ProjectOption
	Selected                                     string
	Actions                                      []ResearchActionCard
	Runs                                         []ResearchRunRow
	Limit                                        int
	Country                                      string
	Language                                     string

	// DataForSEOReady 表示 DataForSEO 凭据已配置（未配置时拉取必然失败，页面直接引导去配置）。
	DataForSEOReady bool
}

// ResearchResultResp 是新建或复用批次的结果。
type ResearchResultResp struct {
	CanView                               bool
	ProjectID                             string
	Reused                                bool
	Country, Language, Device, ObservedAt string
	RunID                                 int64
	Action                                string
	TitleKey                              string
	TitleFallback                         string
	Status                                string
	Cost                                  string
	CostKnown                             bool
	Currency                              string
	DurationMS                            int
	Artifacts                             int
	Output                                ReportOutput
}

// OpenAPIResearchResp 只含规范化指标与来源事实，不输出凭据、请求参数原文或提供方响应。
type OpenAPIResearchResp struct {
	ID         int64               `json:"id"`
	ProjectID  string              `json:"projectId"`
	Action     string              `json:"action"`
	Status     string              `json:"status"`
	Country    string              `json:"country"`
	Language   string              `json:"language"`
	Device     string              `json:"device"`
	ObservedAt string              `json:"observedAt"`
	Cost       string              `json:"cost"`
	CostKnown  bool                `json:"costKnown"`
	Currency   string              `json:"currency"`
	Total      int                 `json:"total"`
	Truncated  bool                `json:"truncated"`
	Rows       []map[string]string `json:"rows"`
}
