package skilldto

import "mime/multipart"

// SkillPageQuery 是 Skills 页的工程查询串。
type SkillPageQuery struct {
	Project    string `form:"project" binding:"omitempty,uuid"`
	Repository string `form:"repository" binding:"max=512"`
}

// SkillToggleReq 是启停技能的请求。
type SkillToggleReq struct {
	Project string `form:"project" binding:"omitempty,uuid"`
	Skill   string `form:"skill" binding:"required,max=100"`
	Enabled string `form:"enabled" binding:"required,oneof=true false"`
}

// SkillRunReq 是运行技能的请求；分析技能也接受纯文本。
type SkillRunReq struct {
	Project string `form:"project" binding:"omitempty,uuid"`
	Skill   string `form:"skill" binding:"required,max=100"`
	Params  string `form:"params" binding:"omitempty,max=32000"`
}

// AnalysisInput 只接收本次已授权的材料。URL 是出处，无网络抓取或自动扩展。
type AnalysisInput struct {
	Query    string           `json:"query"`
	Text     string           `json:"text,omitempty"`
	Audience string           `json:"audience,omitempty"`
	Market   string           `json:"market,omitempty"`
	Limit    int              `json:"limit,omitempty"`
	Keywords []string         `json:"keywords,omitempty"`
	Pages    []AnalysisPage   `json:"pages,omitempty"`
	Sources  []AnalysisSource `json:"sources,omitempty"`
	SERP     []AnalysisSample `json:"serp,omitempty"`
	Metrics  []AnalysisMetric `json:"metrics,omitempty"`
}

type AnalysisPage struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Coverage string `json:"coverage,omitempty"`
}

type AnalysisSource struct {
	URL     string `json:"url,omitempty"`
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`
}

type AnalysisSample struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Snippet  string `json:"snippet,omitempty"`
	Position *int   `json:"position,omitempty"`
}

// 空值表示没有此信号，零值表示来源明确上报了零。
type AnalysisMetric struct {
	Keyword     string   `json:"keyword"`
	Source      string   `json:"source"`
	Volume      *int64   `json:"volume,omitempty"`
	Difficulty  *float64 `json:"difficulty,omitempty"`
	Clicks      *int64   `json:"clicks,omitempty"`
	Impressions *int64   `json:"impressions,omitempty"`
}

type RepositoryPreviewReq struct {
	Project    string                  `form:"project" binding:"omitempty,uuid"`
	Repository string                  `form:"repository" binding:"required,max=512"`
	Archive    []*multipart.FileHeader `form:"archive" binding:"max=1"`
}

type RepositoryActivateReq struct {
	Project    string `form:"project" binding:"omitempty,uuid"`
	Skill      string `form:"skill" binding:"required,max=100"`
	Version    string `form:"version" binding:"required,uuid"`
	Generation string `form:"generation" binding:"omitempty,uuid"`
}
