package contentmodel

import (
	"context"
	"sort"
	"strings"
	"time"

	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameContents = "contents"

// 内容查询只读取业务列，meta、item 中的操作记录仅由历史接口按页读取。
const contentColumns = "id, project_id, entity_type, slug, revision, data, create_time, update_time"

type Entity struct {
	ID         string          `gorm:"column:id;primaryKey"`
	ProjectID  string          `gorm:"column:project_id;not null"`
	EntityType string          `gorm:"column:entity_type;not null"`
	Slug       string          `gorm:"column:slug;not null"`
	Revision   int64           `gorm:"column:revision;not null"`
	Data       json.RawMessage `gorm:"column:data;type:jsonb;not null"`
	CreatedAt  time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt  time.Time       `gorm:"column:update_time;not null"`
}

func (Entity) TableName() string { return tableNameContents }

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

// scoped 在工程作用域事务里执行一次表访问。
//
// contents 开了 FORCE ROW LEVEL SECURITY + project_isolation：没有 app.project_id
// 时策略把所有行藏起来（表现为「表是空的」而不是报错）。所以每个入口都必须先
// 进作用域事务，WHERE project_id = ? 只是让计划器有等值条件，不是隔离手段。
func (m *Model) scoped(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

// Create 插入一行：工程由实体自身携带。
func (m *Model) Create(ctx context.Context, e *Entity) error {
	return m.scoped(ctx, e.ProjectID, func(tx *gorm.DB) error {
		return m.CreateTx(ctx, tx, e)
	})
}

// CreateTx 在调用方工程作用域事务内写入内容实体。
func (m *Model) CreateTx(ctx context.Context, tx *gorm.DB, e *Entity) error {
	return tx.WithContext(ctx).Create(e).Error
}

// ListAllByType 返回工程内某类型的全部内容行。
//
// 分类树与批量场景需要全量：走 List 的话空 Limit 会被收敛成 20 条，
// 「第 21 个分类」与它的父指向都会凭空消失。
func (m *Model) ListAllByType(ctx context.Context, projectID, entityType string) (list []*Entity, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Entity{}).Select(contentColumns).
			Where("project_id = ? AND entity_type = ?", projectID, entityType).
			Order("create_time ASC, id ASC").
			Find(&list).Error
	})
	return list, err
}

// LockArticleCategoriesTx 在当前工程锁定分类树的现有节点。
func (m *Model) LockArticleCategoriesTx(ctx context.Context, tx *gorm.DB, projectID, entityType string) ([]*Entity, error) {
	var rows []*Entity
	err := tx.WithContext(ctx).Select(contentColumns).Model(&Entity{}).Where("project_id = ? AND entity_type = ?", projectID, entityType).
		Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

func (m *Model) Get(ctx context.Context, projectID, id string) (e *Entity, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var row Entity
		if err := tx.Select(contentColumns).Where("id = ? AND project_id = ?", id, projectID).First(&row).Error; err != nil {
			return err
		}
		e = &row
		return nil
	})
	return e, err
}

func (m *Model) GetBySlug(ctx context.Context, projectID, entityType, slug string) (e *Entity, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var row Entity
		if err := tx.Select(contentColumns).Where("project_id = ? AND entity_type = ? AND slug = ?", projectID, entityType, slug).
			First(&row).Error; err != nil {
			return err
		}
		e = &row
		return nil
	})
	return e, err
}

// ListDistinctCategories 返回工程下已有文章用过的去重分类列表（按字母/字典序）。
func (m *Model) ListDistinctCategories(ctx context.Context, projectID string) ([]string, error) {
	var cats []string
	err := m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Entity{}).
			Where("project_id = ? AND entity_type = ? AND btrim(COALESCE(data->>'category', '')) <> ''", projectID, "article").
			Distinct("btrim(data->>'category')").
			Order("btrim(data->>'category') ASC").
			Pluck("btrim(data->>'category')", &cats).Error
	})
	return cats, err
}

// CountArticlesByCategoryID 按分类 ID 聚合当前工程下的文章数（以 categoryIds 为真源，仅在为空时兜底遗留单值 categoryId）。
func (m *Model) CountArticlesByCategoryID(ctx context.Context, projectID string) (map[string]int, error) {
	out := make(map[string]int)
	if strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	type countRow struct {
		CID string `gorm:"column:cid"`
		Cnt int    `gorm:"column:cnt"`
	}
	err := m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var arrayRows []countRow
		if err := tx.WithContext(ctx).
			Table("contents, LATERAL jsonb_array_elements_text(contents.data -> 'categoryIds') AS elem").
			Select("btrim(elem) AS cid, COUNT(DISTINCT contents.id) AS cnt").
			Where("contents.project_id = ? AND contents.entity_type = ? AND jsonb_typeof(contents.data -> 'categoryIds') = 'array' AND jsonb_array_length(contents.data -> 'categoryIds') > 0 AND btrim(elem) <> ''", projectID, "article").
			Group("btrim(elem)").
			Scan(&arrayRows).Error; err != nil {
			return err
		}
		var legacyRows []countRow
		if err := tx.WithContext(ctx).Model(&Entity{}).
			Select("btrim(data ->> 'categoryId') AS cid, COUNT(*) AS cnt").
			Where("project_id = ? AND entity_type = ? AND (jsonb_typeof(data -> 'categoryIds') IS DISTINCT FROM 'array' OR jsonb_array_length(data -> 'categoryIds') = 0) AND btrim(COALESCE(data ->> 'categoryId', '')) <> ''", projectID, "article").
			Group("btrim(data ->> 'categoryId')").
			Scan(&legacyRows).Error; err != nil {
			return err
		}
		for _, r := range arrayRows {
			if r.CID != "" && r.Cnt > 0 {
				out[r.CID] += r.Cnt
			}
		}
		for _, r := range legacyRows {
			if r.CID != "" && r.Cnt > 0 {
				out[r.CID] += r.Cnt
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CountArticleCategoryRefsTx 在调用方工程作用域事务内一次性统计候选分类 ID 各自被引用的文章数。
func (m *Model) CountArticleCategoryRefsTx(ctx context.Context, tx *gorm.DB, projectID string, catIDs []string) (map[string]int64, error) {
	out := make(map[string]int64)
	ids := utils.MergeTrimmed("", catIDs)
	if len(ids) == 0 || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	clauses := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids)*2)
	for _, cid := range ids {
		clauses = append(clauses, "((jsonb_typeof(data -> 'categoryIds') = 'array' AND (data -> 'categoryIds') @> jsonb_build_array(?::text)) OR ((jsonb_typeof(data -> 'categoryIds') IS DISTINCT FROM 'array' OR jsonb_array_length(data -> 'categoryIds') = 0) AND (data ->> 'categoryId') = ?::text))")
		args = append(args, cid, cid)
	}
	type refRow struct {
		CategoryIDs json.RawMessage `gorm:"column:category_ids"`
		CategoryID  string          `gorm:"column:category_id"`
	}
	var rows []refRow
	if err := tx.WithContext(ctx).Model(&Entity{}).
		Select("data -> 'categoryIds' AS category_ids, COALESCE(data ->> 'categoryId', '') AS category_id").
		Where("project_id = ? AND entity_type = ?", projectID, "article").
		Where("("+strings.Join(clauses, " OR ")+")", args...).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	target := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		target[id] = struct{}{}
	}
	for _, r := range rows {
		var rowIDs []string
		if len(r.CategoryIDs) > 0 && string(r.CategoryIDs) != "null" {
			if err := json.Unmarshal(r.CategoryIDs, &rowIDs); err != nil {
				var rawItems []any
				if err2 := json.Unmarshal(r.CategoryIDs, &rawItems); err2 != nil {
					return nil, err
				}
				for _, item := range rawItems {
					if s, ok := item.(string); ok {
						rowIDs = append(rowIDs, s)
					}
				}
			}
		}
		seenRow := make(map[string]struct{}, len(rowIDs)+1)
		if len(rowIDs) > 0 {
			for _, id := range rowIDs {
				id = strings.TrimSpace(id)
				if _, want := target[id]; !want {
					continue
				}
				if _, dup := seenRow[id]; dup {
					continue
				}
				seenRow[id] = struct{}{}
				out[id]++
			}
			continue
		}
		if id := strings.TrimSpace(r.CategoryID); id != "" {
			if _, want := target[id]; want {
				out[id]++
			}
		}
	}
	return out, nil
}

// ArticleListFilter 是文章（及同构内容类型）列表的筛选事实。
//
// 发布时间 / 分类都属于「内容以外的判定依据」：分类来自 data 内的 id 数组，
// 发布态来自发布侧算好的 id 集合 —— 这里只做包含 / 排除，不在本模块推导发布语义。
type ArticleListFilter struct {
	SelectedIDs []string
	Keyword     string

	// CategoryID / CategoryIDs 非空时按 data 的 categoryId / categoryIds 任一命中筛选。
	CategoryID  string
	CategoryIDs []string

	// Status 是 published / unpublished；PublishedIDs 是当前工程已发布的实体 id。
	// 值非法或为空即不筛。
	Status       string
	PublishedIDs []string

	// UpdatedFrom / UpdatedTo 是更新时间区间，零值表示该端不限；UpdatedTo 含当日。
	UpdatedFrom time.Time
	UpdatedTo   time.Time
}

func contentListQuery(tx *gorm.DB, projectID, entityType string, f ArticleListFilter) *gorm.DB {
	q := tx.Model(&Entity{}).Where("project_id = ?", projectID)
	if entityType != "" {
		q = q.Where("entity_type = ?", entityType)
	}
	if f.Keyword != "" {
		pattern := "%" + database.EscapeLikePattern(f.Keyword) + "%"
		q = q.Where("(title ILIKE ? ESCAPE '\\' OR slug ILIKE ? ESCAPE '\\')", pattern, pattern)
	}
	if len(f.SelectedIDs) > 0 {
		q = q.Where("id IN ?", f.SelectedIDs)
	}
	catIDs := f.CategoryIDs
	if len(catIDs) == 0 && f.CategoryID != "" {
		catIDs = []string{f.CategoryID}
	}
	if len(catIDs) > 0 {
		clauses := make([]string, 0, len(catIDs))
		args := make([]any, 0, len(catIDs)*3)
		for _, cid := range catIDs {
			clauses = append(clauses, "((data ->> 'categoryId') = ?::text OR (jsonb_typeof(data -> 'categoryId') = 'array' AND (data -> 'categoryId') @> jsonb_build_array(?::text)) OR (jsonb_typeof(data -> 'categoryIds') = 'array' AND (data -> 'categoryIds') @> jsonb_build_array(?::text)))")
			args = append(args, cid, cid, cid)
		}
		q = q.Where("("+strings.Join(clauses, " OR ")+")", args...)
	}
	if !f.UpdatedFrom.IsZero() {
		q = q.Where("update_time >= ?", f.UpdatedFrom)
	}
	if !f.UpdatedTo.IsZero() {
		q = q.Where("update_time < ?", f.UpdatedTo)
	}
	// 发布态只按发布侧给出的 id 集合裁剪；集合为空时两种筛选都要给出确定结果，
	// 不能退化成「不筛」—— 那会让「已发布」Tab 显示全部草稿。
	switch f.Status {
	case "published":
		if len(f.PublishedIDs) == 0 {
			return q.Where("1 = 0")
		}
		q = q.Where("id IN ?", f.PublishedIDs)
	case "unpublished":
		if len(f.PublishedIDs) > 0 {
			q = q.Where("id NOT IN ?", f.PublishedIDs)
		}
	}
	return q
}

func (m *Model) List(ctx context.Context, projectID, entityType string, filter ArticleListFilter, limit, offset int) (list []*Entity, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		q := contentListQuery(tx, projectID, entityType, filter).Order("update_time DESC, id DESC")
		if limit > 0 {
			q = q.Limit(limit).Offset(offset)
		}
		return q.Select(contentColumns).Find(&list).Error
	})
	return list, err
}

func (m *Model) Count(ctx context.Context, projectID, entityType string, filter ArticleListFilter) (n int64, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return contentListQuery(tx, projectID, entityType, filter).Count(&n).Error
	})
	return n, err
}

func (m *Model) Save(ctx context.Context, e *Entity) error {
	return m.scoped(ctx, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&Entity{}).Where("id = ? AND project_id = ?", e.ID, e.ProjectID).Updates(map[string]any{
			"revision":    e.Revision,
			"data":        e.Data,
			"update_time": e.UpdatedAt,
		}).Error
	})
}

func (m *Model) Delete(ctx context.Context, projectID, id string) error {
	return m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("id = ? AND project_id = ?", id, projectID).Delete(&Entity{}).Error
	})
}

const maxSearchLimit = 50

func (m *Model) SearchArticles(ctx context.Context, projectID, entityType, keyword string, allowedIDs []string, limit int) (list []*Entity, err error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	if limit <= 0 || limit > maxSearchLimit {
		limit = maxSearchLimit
	}
	pattern := "%" + database.EscapeLikePattern(keyword) + "%"
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&Entity{}).Select(contentColumns).
			Where("project_id = ? AND entity_type = ?", projectID, entityType).
			Where("(title ILIKE ? ESCAPE '\\' OR data->>'excerpt' ILIKE ? ESCAPE '\\')", pattern, pattern)
		if len(allowedIDs) > 0 {
			q = q.Where("id IN ?", allowedIDs)
		}
		return q.Order("update_time DESC, id DESC").
			Limit(limit).
			Find(&list).Error
	})
	return list, err
}

// ArticleOptionRow 是文章选择器要的四列：标题直接取 title 生成列，
// 与搜索条件同源，也就不必把整篇 data 拉回来只为读一个标题。
type ArticleOptionRow struct {
	ID        string    `gorm:"column:id"`
	Slug      string    `gorm:"column:slug"`
	Title     string    `gorm:"column:title"`
	UpdatedAt time.Time `gorm:"column:update_time"`
}

// articleOptionDefaultLimit 是选择器默认一屏的条数。
const articleOptionDefaultLimit = 20

// ArticleOptions 供编辑器文章选择器按标题模糊匹配。
//
// 只匹配 title 生成列：idx_contents_title_trgm 的 gin_trgm 索引就建在它上面；
// 不像公开搜索那样连带扫 data->>'excerpt' —— 选择器是按标题挑文章。
func (m *Model) ArticleOptions(ctx context.Context, projectID, entityType, keyword string, limit int) (list []*ArticleOptionRow, err error) {
	if limit <= 0 {
		limit = articleOptionDefaultLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&Entity{}).
			Select("id", "slug", "title", "update_time").
			Where("project_id = ? AND entity_type = ?", projectID, entityType)
		if keyword = strings.TrimSpace(keyword); keyword != "" {
			q = q.Where("title ILIKE ? ESCAPE '\\'", "%"+database.EscapeLikePattern(keyword)+"%")
		}
		return q.Order("update_time DESC, id DESC").Limit(limit).Find(&list).Error
	})
	return list, err
}

// NavigationOptions 只读导航来源投影，兼顾分类的 name 与文章的 title。
func (m *Model) NavigationOptions(ctx context.Context, projectID, entityType string, ids []string, limit int) (list []*ArticleOptionRow, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		q := contentListQuery(tx, projectID, entityType, ArticleListFilter{SelectedIDs: ids}).
			Select("id, slug, COALESCE(NULLIF(BTRIM(title), ''), data->>'name', '') AS title, update_time").
			Order("update_time DESC, id DESC")
		return q.Limit(limit).Find(&list).Error
	})
	return list, err
}

// ArticlesByIDs 按 id 批量回填选择器已有条目。
// 顺序由调用方自己的列表决定（选择器的顺序就是展示顺序），这里按更新时间倒序返回。
func (m *Model) ArticlesByIDs(ctx context.Context, projectID, entityType string, ids []string) (list []*ArticleOptionRow, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Entity{}).
			Select("id", "slug", "title", "update_time").
			Where("project_id = ? AND entity_type = ?", projectID, entityType).
			Where("id IN ?", ids).
			Order("update_time DESC, id DESC").
			Find(&list).Error
	})
	return list, err
}

const collectionItemLimit = 100

type CollectionItem struct {
	ID        string          `gorm:"column:id"`
	Slug      string          `gorm:"column:slug"`
	Revision  int64           `gorm:"column:revision"`
	CreatedAt time.Time       `gorm:"column:create_time"`
	UpdatedAt time.Time       `gorm:"column:update_time"`
	Fields    json.RawMessage `gorm:"column:fields"`
}

func (m *Model) ListForCollection(ctx context.Context, projectID, entityType string, fields []string, filter map[string]string, offset, limit int) (list []*CollectionItem, err error) {
	if limit <= 0 {
		limit = collectionItemLimit
	}
	if offset < 0 {
		offset = 0
	}
	parts := make([]string, 0, len(fields))
	args := make([]any, 0, len(fields)*2+2)
	for _, f := range fields {

		parts = append(parts, "?::text, data->?::text")
		args = append(args, f, f)
	}
	projection := "id, slug, revision, create_time, update_time, jsonb_strip_nulls(jsonb_build_object(" +
		strings.Join(parts, ", ") + ")) AS fields"
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		q := collectionQuery(tx, projectID, entityType, filter).Select(projection, args...)
		return q.Order("update_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return list, err
}

func (m *Model) CountForCollection(ctx context.Context, projectID, entityType string, filter map[string]string) (total int64, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return collectionQuery(tx, projectID, entityType, filter).Count(&total).Error
	})
	return total, err
}

var pluralFilterFields = map[string]string{
	"categoryId":   "categoryIds",
	"categorySlug": "categorySlugs",
	"category":     "categories",
}

func collectionQuery(tx *gorm.DB, projectID, entityType string, filter map[string]string) *gorm.DB {
	q := tx.Table(tableNameContents).Where("project_id = ?", projectID)
	if entityType != "" {
		q = q.Where("entity_type = ?", entityType)
	}

	keys := make([]string, 0, len(filter))
	for k := range filter {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		// 标量按等值、数组按包含；分类字段额外匹配对应的多选数组（categoryIds/categorySlugs/categories）。
		if plural := pluralFilterFields[k]; plural != "" {
			q = q.Where(
				"((data ->> ?::text) = ?::text OR (jsonb_typeof(data -> ?::text) = 'array' AND (data -> ?::text) @> jsonb_build_array(?::text)) OR (jsonb_typeof(data -> ?::text) = 'array' AND (data -> ?::text) @> jsonb_build_array(?::text)))",
				k, filter[k], k, k, filter[k], plural, plural, filter[k])
			continue
		}
		q = q.Where(
			"((data ->> ?::text) = ?::text OR (jsonb_typeof(data -> ?::text) = 'array' AND (data -> ?::text) @> jsonb_build_array(?::text)))",
			k, filter[k], k, k, filter[k])
	}
	return q
}

// Transaction 在工程作用域事务里执行一批写：批量删除要么全成要么全败，
// 且必须与读同一作用域（contents 是 FORCE RLS 表）。
func (m *Model) Transaction(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return m.scoped(ctx, projectID, fn)
}

// GetTx 在调用方的事务里按 id 读一行；批量删除要在同一事务里先确认目标存在。
func (m *Model) GetTx(ctx context.Context, tx *gorm.DB, projectID, id string) (e *Entity, err error) {
	var row Entity
	if err = tx.WithContext(ctx).Select(contentColumns).Where("id = ? AND project_id = ?", id, projectID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ListByIDsTx 在调用方事务内一次读取多条内容实体，消除翻译中心循环 N+1。
func (m *Model) ListByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) ([]*Entity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []*Entity
	if err := tx.WithContext(ctx).Select(contentColumns).Where("project_id = ? AND id IN ?", projectID, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// DeleteTx 在调用方的事务里按 id 删除一行。
func (m *Model) DeleteTx(ctx context.Context, tx *gorm.DB, projectID, id string) error {
	return tx.WithContext(ctx).Where("id = ? AND project_id = ?", id, projectID).Delete(&Entity{}).Error
}

// LockTx 锁定当前版本，供部分更新在同一事务内读取、合并、写回。
func (m *Model) LockTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*Entity, error) {
	var row Entity
	if err := tx.WithContext(ctx).Select(contentColumns).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND project_id = ?", id, projectID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateDataInTx 写入已锁定行并递增版本。
func (m *Model) UpdateDataInTx(ctx context.Context, tx *gorm.DB, projectID, id string, data json.RawMessage,
	slug string, updatedAt time.Time) (revision int64, rows int64, err error) {
	patch := map[string]any{
		"revision":    gorm.Expr("revision + 1"),
		"data":        data,
		"update_time": updatedAt,
	}
	if slug = strings.TrimSpace(slug); slug != "" {
		patch["slug"] = slug
	}
	res := tx.WithContext(ctx).Model(&Entity{}).Where("id = ? AND project_id = ?", id, projectID).Updates(patch)
	if res.Error != nil {
		return 0, 0, res.Error
	}
	rows = res.RowsAffected
	if err = tx.WithContext(ctx).Model(&Entity{}).Where("id = ? AND project_id = ?", id, projectID).
		Pluck("revision", &revision).Error; err != nil {
		return 0, 0, err
	}
	return revision, rows, nil
}

// FindNeighbors 按 create_time 与 id 顺序查紧邻的上一篇/下一篇同类型内容。
func (m *Model) FindNeighbors(ctx context.Context, projectID, entityType, id string, createdAt time.Time) (prev, next *Entity, err error) {
	if m == nil || m.db == nil || strings.TrimSpace(id) == "" {
		return nil, nil, nil
	}
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var pRow, nRow Entity
		perr := tx.Model(&Entity{}).Select(contentColumns).
			Where("project_id = ? AND entity_type = ? AND id <> ? AND (create_time < ? OR (create_time = ? AND id < ?))",
				projectID, entityType, id, createdAt, createdAt, id).
			Order("create_time DESC, id DESC").
			Limit(1).
			Take(&pRow).Error
		if perr == nil {
			prev = &pRow
		} else if !isNotFoundErr(perr) {
			return perr
		}
		nerr := tx.Model(&Entity{}).Select(contentColumns).
			Where("project_id = ? AND entity_type = ? AND id <> ? AND (create_time > ? OR (create_time = ? AND id > ?))",
				projectID, entityType, id, createdAt, createdAt, id).
			Order("create_time ASC, id ASC").
			Limit(1).
			Take(&nRow).Error
		if nerr == nil {
			next = &nRow
		} else if !isNotFoundErr(nerr) {
			return nerr
		}
		return nil
	})
	return prev, next, err
}

func isNotFoundErr(err error) bool {
	return err == gorm.ErrRecordNotFound
}

// ArticleBodyRef 仅保留反查所需的实体标识和标题。
type ArticleBodyRef struct {
	ID    string
	Title string
}

// ListArticleBodyRefs 切回富文本会保留区块关联，反查不按当前正文模式过滤。
func (m *Model) ListArticleBodyRefs(ctx context.Context, projectID, blockID string) (rows []ArticleBodyRef, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var lookupErr error
		rows, lookupErr = m.ListArticleBodyRefsTx(ctx, tx, projectID, blockID)
		return lookupErr
	})
	return rows, err
}

// ListArticleBodyRefsTx 由区块保存和引用反查共用，使用调用方的工程事务。
func (m *Model) ListArticleBodyRefsTx(ctx context.Context, tx *gorm.DB, projectID, blockID string) (rows []ArticleBodyRef, err error) {
	err = tx.WithContext(ctx).Model(&Entity{}).Select("id", "title").
		Where("project_id = ? AND entity_type = ? AND data->>'bodyBlockId' IS NOT NULL AND btrim(data->>'bodyBlockId') = ?", projectID, "article", blockID).
		Order("id").Scan(&rows).Error
	return rows, err
}
