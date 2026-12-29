package seodto

// GoogleSettingsQuery 是 Google 授权页的查询串。
type GoogleSettingsQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
}

// GoogleClientReq 是 Google OAuth 客户端配置表单。
type GoogleClientReq struct {
	ClientID     string `form:"client_id" binding:"required,max=200"`
	ClientSecret string `form:"client_secret" binding:"omitempty,max=400"`
}

// DataForSEOReq 是 DataForSEO 凭据表单。
type DataForSEOReq struct {
	Login    string `form:"login" binding:"required,max=200"`
	Password string `form:"password" binding:"omitempty,max=400"`
}

// OAuthCallbackReq 是 Google 回调查询串。
type OAuthCallbackReq struct {
	Code  string `form:"code"`
	State string `form:"state"`
	Error string `form:"error"`
}

// TrafficBindingsQuery 是工程属性绑定片段的查询串。
type TrafficBindingsQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
}

// TrafficBindingsReq 是工程 GSC/GA4 属性绑定表单；单站未传 project 时由服务端取默认工程。
type TrafficBindingsReq struct {
	Project     string `form:"project" binding:"omitempty,uuid"`
	GSCProperty string `form:"gsc_property" binding:"max=300"`
	GA4Property string `form:"ga4_property" binding:"max=100"`
}

// TrafficQuery 是流量总览与区块的查询串。
type TrafficQuery struct {
	Device  string `form:"device" binding:"omitempty,oneof=mobile desktop tablet"`
	Path    string `form:"path" binding:"omitempty,max=512"`
	Project string `form:"project" binding:"omitempty,uuid"`
	SiteID  string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	Days    int    `form:"days" binding:"omitempty,gte=1,lte=90"`
	View    string `form:"view" binding:"omitempty,max=32"`
	Page    string `form:"page" binding:"omitempty,max=16"`
	Limit   string `form:"limit" binding:"omitempty,max=16"`
}

// TrafficSyncReq 是触发同步的表单；单站未传 project 时由服务端取默认工程。
type TrafficSyncReq struct {
	Project string `form:"project" binding:"omitempty,uuid"`
	Days    int    `form:"days" binding:"omitempty,gte=1,lte=90"`
}

// IndexSnapshotReq 是 Page Indexing 快照导入表单。
// reasons 与 urls 是 JSON 文本：页面只交结构化事实，不在这里拼界面文案。
type IndexSnapshotReq struct {
	Project    string `form:"project" binding:"required,uuid"`
	ReportDate string `form:"report_date" binding:"required,max=10"`
	Indexed    *int   `form:"indexed" binding:"required,gte=0"`
	NotIndexed *int   `form:"not_indexed" binding:"required,gte=0"`
	Source     string `form:"source" binding:"omitempty,max=100"`
	Reasons    string `form:"reasons" binding:"required"`
	URLs       string `form:"urls" binding:"omitempty"`
}

// IndexingQuery 是索引收录页与抓取批次的查询串。
type IndexingQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
	SiteID  string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	Run     int64  `form:"run" binding:"omitempty,gte=0"`
}

// IndexReasonsQuery 是未收录原因区块的查询串。
type IndexReasonsQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
}

// IndexURLsQuery 是原因下钻 URL 的查询串。
type IndexURLsQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
	SiteID  string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	Reason  string `form:"reason" binding:"omitempty,max=200"`
	Page    int    `form:"page" binding:"omitempty,gte=1"`
}

// SitemapSyncReq 是 Sitemap 同步表单。
type SitemapSyncReq struct {
	Project string `form:"project" json:"project" binding:"required,uuid"`
	SiteID  string `form:"siteId" json:"siteId" binding:"required,uuid"`
	URL     string `form:"url" json:"url" binding:"required,max=2000"`
}

// CrawlStartReq 是发起受限抓取的表单。
type CrawlStartReq struct {
	Project  string `form:"project" binding:"required,uuid"`
	URL      string `form:"url" binding:"required,max=2000"`
	MaxPages int    `form:"max_pages" binding:"omitempty,gte=1,lte=20"`
	MaxDepth int    `form:"max_depth" binding:"omitempty,gte=0,lte=3"`
}

// CrawlCancelReq 是取消抓取批次的表单。
type CrawlCancelReq struct {
	Project string `form:"project" binding:"required,uuid"`
	RunID   int64  `form:"run_id" binding:"required,gte=1"`
}

// OpenAPIAuditQuery 是 Open API v1 查询站点收录与 SEO 诊断总览的查询参数。
type OpenAPIAuditQuery struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	Run       int64  `form:"run" binding:"omitempty,gte=0"`
}

// OpenAPISitemapSyncReq 是 Open API v1 同步 Sitemap 的 JSON 入参。
type OpenAPISitemapSyncReq struct {
	ProjectID string `json:"projectId" binding:"required,uuid"`
	SiteID    string `json:"siteId" binding:"required,uuid"`
	URL       string `json:"url" binding:"required,max=2000"`
}
