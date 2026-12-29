package contentdto

import (
	"strings"
)

// ArticleListQuery 是文章列表页的查询串参数。
type ArticleListQuery struct {
	ProjectID string `form:"projectId"`
	Keyword   string `form:"keyword"`

	// CategoryIDs 按文章的分类 id 多选筛选：contents.data 的 categoryId / categoryIds 任一命中即算。
	CategoryIDs []string `form:"categoryId"`

	// Status 是发布态筛选：published / draft；空值即不筛。
	Status string `form:"status"`

	// DateFrom / DateTo 是更新时间的日期区间（含端点），格式 YYYY-MM-DD。
	DateFrom string `form:"dateFrom"`
	DateTo   string `form:"dateTo"`

	Page  int `form:"page"`
	Limit int `form:"limit"`
}

type ArticleExportQuery struct {
	ArticleListQuery
	Format string   `form:"format"`
	Fields []string `form:"fields"`
	IDs    []string `form:"ids"`
}

// 文章发布态筛选值：列表页 Tab 与 service 层用同一对常量，避免字面量漂移。
// 三个取值之外一律按「不筛」处理，空串与 all 等价。
const (
	ArticleStatusAll         = "all"
	ArticleStatusPublished   = "published"
	ArticleStatusUnpublished = "unpublished"
)

// ArticleIDQuery 是文章页面按 id 读取单条内容的查询串参数。
type ArticleIDQuery struct {
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
	ID        string `form:"id"`
	ProjectID string `form:"projectId"`

	// Lang 是当前编辑语种：非主语言时编辑页锁定非本地化字段、只解锁可翻译槽位。
	Lang string `form:"lang"`
}

// Normalize 去掉 id 的首尾空白。
func (q *ArticleIDQuery) Normalize() {
	q.SiteID = strings.TrimSpace(q.SiteID)
	q.ID = strings.TrimSpace(q.ID)
	q.ProjectID = strings.TrimSpace(q.ProjectID)
	q.Lang = strings.TrimSpace(q.Lang)
}

type CreateReq struct {
	// 只有文章后台通过区块创建权限校验后才能设置。
	VisualBody         bool           `json:"-" form:"-"`
	ProjectID          string         `json:"projectId" form:"projectId" binding:"required,uuid"`
	EntityType         string         `json:"entityType" form:"entityType" binding:"required"`
	Slug               string         `json:"slug" form:"slug" binding:"required"`
	Data               map[string]any `json:"data" form:"data"`
	TargetSitesPresent string         `json:"targetSitesPresent" form:"targetSitesPresent"`
	TargetSiteIDs      []string       `json:"targetSiteIds" form:"targetSiteIds"`
}

type UpdateReq struct {
	// 只在正文切换操作中使用，模式和区块关联不能由普通内容字段覆盖。
	ArticleBodyMode string `json:"-" form:"-"`
	PatchArticle    bool   `json:"-" form:"-"`
	ProjectID       string `json:"projectId" form:"projectId" binding:"required,uuid"`
	ID              string `json:"id" form:"id" binding:"required"`
	// Data 只由服务端按表单事实重建，JSON 出口才需要它，表单入口不绑定。
	Data map[string]any `json:"data" form:"-"`
	// Slug 非空且与旧值不同时改路径；空串表示「只改 data」，既有调用方不受影响。
	Slug               string   `json:"slug" form:"slug"`
	TargetSitesPresent string   `json:"targetSitesPresent" form:"targetSitesPresent"`
	TargetSiteIDs      []string `json:"targetSiteIds" form:"targetSiteIds"`
}

type GetReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	ID        string `form:"id" binding:"required"`
}

type ListReq struct {
	ProjectID  string `form:"projectId" binding:"required,uuid"`
	EntityType string `form:"entityType"`
	Keyword    string `form:"keyword"`
	Limit      int    `form:"limit"`
	Offset     int    `form:"offset"`
}

// ListPageReq 是按页码读取内容列表的请求（Service 内完成总数统计与页码夹页）。
type ListPageReq struct {
	SelectedIDs []string `form:"-" json:"-"`
	ProjectID   string
	EntityType  string
	Keyword     string

	// CategoryID / CategoryIDs 按分类 id 匹配（data 的 categoryId / categoryIds 任一命中）。
	CategoryID  string
	CategoryIDs []string
	// Status 是发布态筛选（published / draft），PublishedIDs 是判定依据。
	Status string
	// PublishedIDs 是「在当前工程已有生效公开路径」的实体 id 集合；
	// 发布态属于发布侧事实，内容模块只按这份事实做包含 / 排除，不自己推导。
	PublishedIDs []string

	// DateFrom / DateTo 是更新时间日期区间（含端点，YYYY-MM-DD）。
	DateFrom string
	DateTo   string

	Page  int
	Limit int
}

type DeleteReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	ID        string `form:"id" binding:"required"`
}

// OpenAPIProjectQuery 是 Open API v1 按工程隔离查询或删除内容时的查询参数。
type OpenAPIProjectQuery struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
}

// OpenAPIArticleCreateReq 是 Open API v1 创建文章或内容实体的 JSON 入参。
type OpenAPIArticleCreateReq struct {
	ProjectID  string         `json:"projectId" binding:"required,uuid"`
	EntityType string         `json:"entityType"`
	Slug       string         `json:"slug" binding:"required"`
	Data       map[string]any `json:"data"`
}

// OpenAPIArticlePatchReq 是 Open API v1 更新内容实体的 JSON 入参。
type OpenAPIArticlePatchReq struct {
	ProjectID string         `json:"projectId" binding:"required,uuid"`
	Slug      string         `json:"slug"`
	Data      map[string]any `json:"data"`
}
