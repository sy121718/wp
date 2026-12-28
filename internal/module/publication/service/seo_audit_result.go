package pubservice

type AuditResult struct {
	Routing     RoutingAudit      `json:"routing"`
	Scanned     int               `json:"scanned"`
	Count       int               `json:"count"`
	Issues      []AuditIssue      `json:"issues"`
	Coverage    AuditCoverage     `json:"coverage"`
	Inbound     []InboundPage     `json:"inbound"`
	Performance PerformanceReport `json:"performance"`
}

type AuditCoverage struct {
	Available   bool   `json:"available"`
	Expected    int    `json:"expected"`
	Scanned     int    `json:"scanned"`
	Indexable   int    `json:"indexable"`
	Restricted  int    `json:"restricted"`
	Limit       int    `json:"limit"`
	Complete    bool   `json:"complete"`
	TruncatedBy string `json:"truncatedBy,omitempty"`
}

type InboundPage struct {
	Path         string   `json:"path"`
	Title        string   `json:"title"`
	Inbound      int      `json:"inbound"`
	InboundKnown bool     `json:"inboundKnown"`
	Home         bool     `json:"home"`
	Orphan       bool     `json:"orphan"`
	Depth        int      `json:"depth"`
	DepthKnown   bool     `json:"depthKnown"`
	Unreachable  bool     `json:"unreachable"`
	Island       bool     `json:"island"`
	Sources      []string `json:"sources"`
}

type PerformanceReport struct {
	Pages                []PerformancePage  `json:"pages"`
	Assets               []PerformanceAsset `json:"assets"`
	JSBytes              int64              `json:"jsBytes"`
	CSSBytes             int64              `json:"cssBytes"`
	ImageBytes           int64              `json:"imageBytes"`
	Unknown              int                `json:"unknown"`
	DependenciesComplete bool               `json:"dependenciesComplete"`
	InlineResources      int                `json:"inlineResources"`
	ResponsiveSets       int                `json:"responsiveSets"`
}

type PerformancePage struct {
	Path                 string             `json:"path"`
	HTMLBytes            int64              `json:"htmlBytes"`
	JSBytes              int64              `json:"jsBytes"`
	CSSBytes             int64              `json:"cssBytes"`
	ImageBytes           int64              `json:"imageBytes"`
	Unknown              int                `json:"unknown"`
	BlockingScripts      int                `json:"blockingScripts"`
	DeferredScripts      int                `json:"deferredScripts"`
	LazyImages           int                `json:"lazyImages"`
	EagerImages          int                `json:"eagerImages"`
	HighPriorityImages   int                `json:"highPriorityImages"`
	DynamicImports       int                `json:"dynamicImports"`
	DependenciesComplete bool               `json:"dependenciesComplete"`
	Assets               []PerformanceAsset `json:"assets"`
	InlineResources      int                `json:"inlineResources"`
	ResponsiveSets       int                `json:"responsiveSets"`
	OmittedResources     int                `json:"omittedResources"`
}

type PerformanceAsset struct {
	URL                  string `json:"url"`
	Kind                 string `json:"kind"`
	Bytes                int64  `json:"bytes"`
	SizeKnown            bool   `json:"sizeKnown"`
	State                string `json:"state"`
	Loading              string `json:"loading"`
	Parent               string `json:"parent,omitempty"`
	DependenciesComplete bool   `json:"dependenciesComplete"`
	DynamicCandidate     bool   `json:"dynamicCandidate"`
}

type AuditIssue struct {
	Path   string           `json:"path"`
	Item   string           `json:"item"`
	Level  string           `json:"level"`
	Params AuditIssueParams `json:"params"`
}

type AuditIssueParams struct {
	Title string   `json:"title,omitempty"`
	Src   string   `json:"src,omitempty"`
	Href  string   `json:"href,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

func newAuditResult(scanned int, issues []AuditIssue) AuditResult {
	if issues == nil {
		issues = []AuditIssue{}
	}
	return AuditResult{Scanned: scanned, Count: len(issues), Issues: issues}
}

// RoutingAudit 的未知结果与确认问题分开，不把外部或未读目标当作成功。
type RoutingAudit struct {
	Available                             bool   `json:"available"`
	Reason                                string `json:"reason,omitempty"`
	Redirects, Canonicals, Unknown, Count int
	Complete                              bool
	Findings                              []RoutingFinding
}
type RoutingFinding struct {
	Source, Lang, Kind, Code, Target string
	Declared                         []string
	Chain                            []RoutingHop
	Unknown                          bool
}
type RoutingHop struct {
	From, Target, Kind string
	Status             int
}
