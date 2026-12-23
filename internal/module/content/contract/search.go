package contentcontract

import "context"

const EntityTypeArticle = "article"

type ArticleSearchHit struct {
	ID      string
	Slug    string
	Title   string
	Excerpt string
}

type SearchPort interface {
	// SearchArticles 在指定工程内检索文章；allowedIDs 非空时先按该集合裁剪再截断，
	// 避免大量未发布草稿挤掉已发布结果。
	SearchArticles(ctx context.Context, projectID, keyword string, allowedIDs []string, limit int) (hits []*ArticleSearchHit, err error)
}

// EntitySearchHit 是外部已发布实体向公开搜索提交的单条候选命中（AGENTS.md 不变量 9）。
type EntitySearchHit struct {
	ID       string
	Title    string
	Subtitle string
}

// EntitySearchSource 是公开搜索聚合外部实体的只读数据源端口，
// 由上层或业务模块提供适配器并在组合根登记，content 不直接依赖业务模块包。
type EntitySearchSource interface {
	EntityKind() string
	SearchPublishedEntities(ctx context.Context, projectID, keyword string, limit int) ([]*EntitySearchHit, error)
}
