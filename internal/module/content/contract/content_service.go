package contentcontract

import (
	"context"
	"sort"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/publish"
)

const EntityTypeArticleCategory = "article_category"

type ListReq = contentdto.ListReq

var fieldWhitelist = map[string][]string{

	"article": {
		"id", "slug", "title", "body", "bodyMode", "bodyBlockId", "excerpt", "featuredImage", "featuredImageAlt",
		"seoTitle", "seoDescription", "focusKeyword",
		"category", "categoryId", "categorySlug",
		"categories", "categoryIds", "categorySlugs",
		"tags", "author", "authorAvatar", "authorBio",
		"publishedAt", "updatedAt", "readingMinutes", "wordCount", "toc",
		"prevPost", "nextPost",
	},
	"article_category": {
		"id", "slug", "title", "description", "featuredImage", "featuredImageAlt",
		"sortOrder", "seoTitle", "seoDescription",
		// parentId 是分类层级：空串表示顶级分类，非空必须指向同工程的另一条分类。
		"parentId",
	},
}

var translatableFields = map[string]map[string]bool{
	"article": {
		"title":            true,
		"body":             true,
		"excerpt":          true,
		"featuredImageAlt": true,
		"authorBio":        true,
	},
	"article_category": {
		"title":            true,
		"description":      true,
		"featuredImageAlt": true,
	},
}

var richTextFields = map[string]bool{"body": true}

func IsRichTextField(_, field string) bool {
	return richTextFields[field]
}

func IsTranslatableField(entityType, field string) bool {
	return translatableFields[entityType][field]
}

func TranslatableFields(entityType string) []string {
	set := translatableFields[entityType]
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func EntityTypes() []string {
	out := make([]string, 0, len(fieldWhitelist))
	for t := range fieldWhitelist {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func IsValidType(t string) bool {
	_, ok := fieldWhitelist[t]
	return ok
}

func IsValidField(entityType, field string) bool {
	for _, f := range fieldWhitelist[entityType] {
		if f == field {
			return true
		}
	}
	return false
}

func ContentTypes() []string {
	out := make([]string, 0, len(fieldWhitelist))
	for t := range fieldWhitelist {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func AllFields() []string {
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	for _, fields := range fieldWhitelist {
		for _, f := range fields {
			if seen[f] {
				continue
			}
			seen[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func FieldWhitelist(entityType string) []string {
	fields := fieldWhitelist[entityType]
	out := make([]string, len(fields))
	copy(out, fields)
	return out
}

// collectionFilters 是集合源可用的过滤键：按 data 字段等值匹配（数组值按包含判断）。
var collectionFilters = map[string][]source.CollectionFilter{
	EntityTypeArticle:         {{Key: "category"}, {Key: "categoryId"}, {Key: "categorySlug"}},
	EntityTypeArticleCategory: {},
}

// collectionOrderBy 是集合目录声明的排序键；实际取数顺序固定为 update_time DESC，
// 这里只告诉编辑器有哪些可选顺序（与 CollectionQuery 不带排序字段的现状一致）。
var collectionOrderBy = map[string][]string{
	EntityTypeArticle:         {"newest", "oldest"},
	EntityTypeArticleCategory: {"newest", "oldest"},
}

// CollectionFilters 返回该内容类型的过滤键拷贝，调用方篡改不影响定义。
func CollectionFilters(entityType string) []source.CollectionFilter {
	defs := collectionFilters[entityType]
	out := make([]source.CollectionFilter, 0, len(defs))
	for _, f := range defs {
		copied := source.CollectionFilter{Key: f.Key, Prefix: f.Prefix}
		if len(f.Enum) > 0 {
			copied.Enum = make([]string, len(f.Enum))
			copy(copied.Enum, f.Enum)
		}
		out = append(out, copied)
	}
	return out
}

// CollectionOrderBy 返回该内容类型的排序键拷贝。
func CollectionOrderBy(entityType string) []string {
	keys := collectionOrderBy[entityType]
	out := make([]string, len(keys))
	copy(out, keys)
	return out
}

var collectionExcludedFields = map[string]bool{
	"body":         true,
	"focusKeyword": true,
	"toc":          true,
	"prevPost":     true,
	"nextPost":     true,
}

func CollectionFieldWhitelist(entityType string) []string {
	fields := fieldWhitelist[entityType]
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if collectionExcludedFields[f] {
			continue
		}
		out = append(out, f)
	}
	return out
}

func IsCollectionField(entityType, field string) bool {
	if !IsValidField(entityType, field) {
		return false
	}
	return !collectionExcludedFields[field]
}

type ContentService interface {
	ContentDataSource

	Create(ctx context.Context, req *contentdto.CreateReq) (res *contentdto.ContentResp, err error)

	Update(ctx context.Context, req *contentdto.UpdateReq) (res *contentdto.ContentResp, err error)

	Get(ctx context.Context, req *contentdto.GetReq) (res *contentdto.ContentResp, err error)

	List(ctx context.Context, req *contentdto.ListReq) (list []*contentdto.ContentResp, err error)

	ListPage(ctx context.Context, req *contentdto.ListPageReq) (res *contentdto.ListPageResp, err error)

	// CountPage 与 ListPage 共用同一套筛选事实，供发布态 Tab 的角标使用。
	CountPage(ctx context.Context, req *contentdto.ListPageReq) (n int64, err error)

	// ArticleCategoryTreeOrder 交分类的父子树序与层级；ArticleCategoryCounts 交每类文章数。
	ArticleCategoryTreeOrder(ctx context.Context, projectID, keyword string) ([]contentdto.ArticleCategoryNode, error)
	ArticleCategoryCounts(ctx context.Context, projectID string) (map[string]int, error)

	// ListAllArticleCategories 交全部分类行（不被列表页每页条数截断）；
	// ArticleCategoryParentOptions 交「上级分类」候选（已排除自身与后代）。
	ListAllArticleCategories(ctx context.Context, projectID string) ([]*contentdto.ContentResp, error)
	ArticleCategoryParentOptions(ctx context.Context, projectID, excludeID string) ([]contentdto.ArticleCategoryParentOption, error)

	Count(ctx context.Context, req *contentdto.ListReq) (n int64, err error)

	Delete(ctx context.Context, req *contentdto.DeleteReq) (err error)

	// ArticlePublishInputs 一次取齐发布、下线所需文章，拒绝缺失和非文章实体。
	ArticlePublishInputs(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) ([]*contentdto.ContentResp, error)

	// BulkDeleteArticles 在一个事务里删除多篇文章：任一失败整批回滚。
	BulkDeleteArticles(ctx context.Context, projectID string, ids []string) error

	// BulkUpdateArticleCategory 在一个事务里批量改文章分类（categoryID 为空表示清空分类）。
	BulkUpdateArticleCategory(ctx context.Context, projectID string, ids []string, categoryID string) error

	// BulkDeleteArticleCategories 批量删除文章分类：同选父子时按深度自底向上删干净；仍有未选中子分类或正被文章引用时整批拒绝。
	BulkDeleteArticleCategories(ctx context.Context, projectID string, ids []string) error

	ResolverFor(ctx context.Context, entityType, entityID string) (r source.ContentResolver, err error)

	RegisterEntityTypes(reg source.EntitySourceRegistry) error

	// GetContentSettings / SaveContentSettings 文章设置（列表默认每页条数）。
	GetContentSettings(ctx context.Context, projectID string) (*contentdto.ContentSettingsResp, error)
	SaveContentSettings(ctx context.Context, projectID string, in *contentdto.ContentSettingsResp, operatorID, operatorName string) error
}

type DependencyInvalidator interface {
	Invalidate(ctx context.Context, kind, key string)
	InvalidateBatch(ctx context.Context, keys []publish.DepKey)
}
