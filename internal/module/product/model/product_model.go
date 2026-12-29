package productmodel

import (
	"context"
	json "go_wp/pkg/jsonx"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/database"
	"go_wp/pkg/rls"
)

type ProductEntity struct {
	ID          string          `gorm:"column:id;primaryKey"`
	ProjectID   string          `gorm:"column:project_id;not null"`
	Name        string          `gorm:"column:name;not null"`
	Subtitle    string          `gorm:"column:subtitle;not null"`
	Description json.RawMessage `gorm:"column:description;type:jsonb;not null"`
	Slug        string          `gorm:"column:slug;not null"`
	Status      string          `gorm:"column:status;not null"`

	SKUCode string `gorm:"column:sku_code;not null"`

	PublishedAt    *time.Time      `gorm:"column:published_at"`
	Sort           int             `gorm:"column:sort;not null"`
	Unit           string          `gorm:"column:unit;not null"`
	Weight         *float64        `gorm:"column:weight"`
	SEOTitle       string          `gorm:"column:seo_title;not null"`
	SEODescription string          `gorm:"column:seo_description;not null"`
	Images         json.RawMessage `gorm:"column:images;type:jsonb;not null"`

	ImageAlts json.RawMessage `gorm:"column:images_alt;type:jsonb;not null"`

	AttributeIDs json.RawMessage `gorm:"column:attribute_ids;type:jsonb;not null"`
	CategoryIDs  json.RawMessage `gorm:"column:category_ids;type:jsonb;not null"`

	PrimaryCategoryID *string         `gorm:"column:primary_category_id"`
	TagIDs            json.RawMessage `gorm:"column:tag_ids;type:jsonb;not null"`

	Ratings []ProductRatingEntity `gorm:"foreignKey:ProductID;references:ID"`

	RatingAvg   *float64 `gorm:"column:rating_avg;->"`
	RatingCount *int     `gorm:"column:rating_count;->"`

	MinPrice     *float64        `gorm:"column:min_price;->"`
	RelatedIDs   json.RawMessage `gorm:"column:related_ids;type:jsonb;not null"`
	BrandID      *string         `gorm:"column:brand_id"`
	ExtraBlockID *string         `gorm:"column:extra_block_id"`

	DefaultPrice        *float64        `gorm:"column:default_price"`
	DefaultComparePrice *float64        `gorm:"column:default_compare_price"`
	DefaultImage        string          `gorm:"column:default_image;not null"`
	ProductType         string          `gorm:"column:product_type;not null"`
	CustomAttributes    json.RawMessage `gorm:"column:custom_attributes;type:jsonb;not null"`
	BundleConfig        json.RawMessage `gorm:"column:bundle_config;type:jsonb;not null"`
	Metadata            json.RawMessage `gorm:"column:metadata;type:jsonb;not null"`
	CreatedAt           time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt           time.Time       `gorm:"column:update_time;not null"`
}

func (ProductEntity) TableName() string { return "products" }

type VariantEntity struct {
	ID           string          `gorm:"column:id;primaryKey"`
	ProductID    string          `gorm:"column:product_id;not null"`
	SKUCode      string          `gorm:"column:sku_code;not null"`
	Barcode      string          `gorm:"column:barcode;not null"`
	Price        float64         `gorm:"column:price;not null"`
	ComparePrice *float64        `gorm:"column:compare_price"`
	Image        string          `gorm:"column:image;not null"`
	OptionValues json.RawMessage `gorm:"column:option_values;type:jsonb;not null"`
	Enabled      bool            `gorm:"column:enabled;not null"`
	Sort         int             `gorm:"column:sort;not null"`
	Metadata     json.RawMessage `gorm:"column:metadata;type:jsonb;not null"`

	SKULines   json.RawMessage `gorm:"column:sku_lines;type:jsonb;not null"`
	StockLimit *int            `gorm:"column:stock_limit"`
	CreatedAt  time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt  time.Time       `gorm:"column:update_time;not null"`
}

func (e *ProductEntity) BeforeCreate(tx *gorm.DB) error {
	if e.ProductType == "" {
		e.ProductType = "variable"
	}
	if len(e.CustomAttributes) == 0 {
		e.CustomAttributes = json.RawMessage("[]")
	}
	if len(e.BundleConfig) == 0 {
		e.BundleConfig = json.RawMessage("{}")
	}
	return nil
}

func (VariantEntity) TableName() string { return "product_variants" }

func (e *VariantEntity) BeforeCreate(tx *gorm.DB) error {
	if len(e.SKULines) == 0 {
		e.SKULines = json.RawMessage("[]")
	}
	return nil
}

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) ProjectTransaction(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

// productRows 仅查询商品实体映射的持久列。Omit 排除统计别名后由 GORM
// 枚举其余字段，避免 SELECT * 连同私有历史一并读回。
func productRows(ctx context.Context, tx *gorm.DB) *gorm.DB {
	return tx.WithContext(ctx).Model(&ProductEntity{}).Omit("rating_avg", "rating_count", "min_price")
}

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return productRows(ctx, m.db)
}

func (m *Model) VariantDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&VariantEntity{})
}

func (m *Model) CreateWithVariants(ctx context.Context, e *ProductEntity, variants []*VariantEntity) (err error) {

	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return m.CreateWithVariantsTx(ctx, tx, e, variants)
	})
}

func (m *Model) CreateWithVariantsTx(ctx context.Context, tx *gorm.DB, e *ProductEntity, variants []*VariantEntity) (err error) {
	if err = tx.WithContext(ctx).Create(e).Error; err != nil {
		return err
	}
	for _, v := range variants {
		if v == nil {
			continue
		}
		if err = tx.WithContext(ctx).Create(v).Error; err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) Get(ctx context.Context, id, projectID string) (e *ProductEntity, err error) {
	e = &ProductEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return productRows(ctx, tx).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	})
	return e, err
}

func (m *Model) ListByIDs(ctx context.Context, ids []string, projectID string) (list []*ProductEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return productRows(ctx, tx).Where("project_id = ? AND id IN ?", projectID, ids).Find(&list).Error
	})
	return list, err
}

const productStatusFactColumns = "id, project_id, status"

const productNameFactColumns = "id, project_id, name, status"

const productPublicOptionColumns = "id, project_id, name, status, attribute_ids"

func (m *Model) ListStatusFactsByIDs(ctx context.Context, ids []string, projectID string) (list []*ProductEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select(productStatusFactColumns).
			Where("project_id = ? AND id IN ?", projectID, ids).Find(&list).Error
	})
	return list, err
}

const productSummaryColumns = "id, project_id, name, slug"

func (m *Model) GetSummaryFacts(ctx context.Context, id, projectID string) (e *ProductEntity, err error) {
	e = &ProductEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select(productSummaryColumns).
			Where("project_id = ? AND id = ?", projectID, id).First(e).Error
	})
	return e, err
}

const productRefColumns = "id, project_id, status"

const productIDFactColumns = "id, project_id"

func (m *Model) ListIDFactsByIDs(ctx context.Context, ids []string, projectID string) (list []*ProductEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for start := 0; start < len(ids); start += idBatchSize {
			end := min(start+idBatchSize, len(ids))
			var chunk []*ProductEntity
			if qerr := tx.WithContext(ctx).Model(&ProductEntity{}).
				Select(productIDFactColumns).
				Where("project_id = ? AND id IN ?", projectID, ids[start:end]).
				Find(&chunk).Error; qerr != nil {
				return qerr
			}
			list = append(list, chunk...)
		}
		return nil
	})
	return list, err
}

func (m *Model) GetRefFacts(ctx context.Context, id, projectID string) (e *ProductEntity, err error) {
	e = &ProductEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select(productRefColumns).
			Where("project_id = ? AND id = ?", projectID, id).First(e).Error
	})
	return e, err
}

func (m *Model) GetPublicOptionFacts(ctx context.Context, id, projectID string) (e *ProductEntity, err error) {
	e = &ProductEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select(productPublicOptionColumns).
			Where("project_id = ? AND id = ?", projectID, id).First(e).Error
	})
	return e, err
}

func (m *Model) ListNameFactsByIDs(ctx context.Context, ids []string, projectID string) (list []*ProductEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select(productNameFactColumns).
			Where("project_id = ? AND id IN ?", projectID, ids).Find(&list).Error
	})
	return list, err
}

func (m *Model) SlugExists(ctx context.Context, projectID, slug, excludeID string) (exists bool, err error) {

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&ProductEntity{}).
			Where("project_id = ? AND slug = ?", projectID, slug)
		if excludeID != "" {
			q = q.Where("id <> ?", excludeID)
		}
		var n int64
		if cerr := q.Count(&n).Error; cerr != nil {
			return cerr
		}
		exists = n > 0
		return nil
	})
	return exists, err
}

func (m *Model) SKUCodeExists(ctx context.Context, projectID, skuCode, excludeID string) (exists bool, err error) {
	code := strings.TrimSpace(skuCode)
	if code == "" {
		return false, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&ProductEntity{}).
			Where("project_id = ? AND sku_code = ?", projectID, code)
		if excludeID != "" {
			q = q.Where("id <> ?", excludeID)
		}
		var n int64
		if cerr := q.Count(&n).Error; cerr != nil {
			return cerr
		}
		exists = n > 0
		return nil
	})
	return exists, err
}

// ProductListFilter 收敛商品列表的过滤条件：关键词、状态、分类、品牌、标签与可见范围。
//
// 列表页、状态 Tab 计数与我的商品共用同一份条件构造，避免各写一遍 WHERE 之后
// 出现「列表里有、计数里没有」的口径分叉。
type ProductListFilter struct {
	Order           string
	PublishedSiteID string
	ProjectID       string
	Keyword         string
	Status          string
	Statuses        []string
	CategoryID      string
	CategoryIDs     []string
	BrandID         string
	BrandIDs        []string
	TagID           string
	TagIDs          []string
	// AttrKey / AttrValue 按变体选项筛商品（product_variants.option_values 的 key → value）。
	AttrKey   string
	AttrValue string
	IDs       []string
}

// apply 把过滤条件落到查询上；IDs 为 nil 表示不限范围，非 nil 的空切片表示范围为空。
func (f ProductListFilter) apply(q *gorm.DB) *gorm.DB {
	q = q.Where("project_id = ?", f.ProjectID)
	if f.PublishedSiteID != "" {
		available := sitePublicProductQuery(q.Session(&gorm.Session{NewDB: true}), f.ProjectID, f.PublishedSiteID)
		q = q.Where("id IN (?)", available.Select("i.entity_id"))
	}
	q = productKeywordFilter(q, f.Keyword)
	if len(f.Statuses) > 0 {
		q = q.Where("status IN ?", f.Statuses)
	} else if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if len(f.CategoryIDs) > 0 {
		q = whereJsonbAnyOrAll(q, "category_ids", f.CategoryIDs, false)
	} else if f.CategoryID != "" {
		q = q.Where("category_ids @> ?::jsonb", string(mustJSONList(f.CategoryID)))
	}
	if len(f.TagIDs) > 0 {
		q = whereJsonbAnyOrAll(q, "tag_ids", f.TagIDs, false)
	} else if f.TagID != "" {
		q = q.Where("tag_ids @> ?::jsonb", string(mustJSONList(f.TagID)))
	}
	if len(f.BrandIDs) > 0 {
		q = q.Where("brand_id IN ?", f.BrandIDs)
	} else if f.BrandID != "" {
		q = q.Where("brand_id = ?", f.BrandID)
	}
	if f.AttrKey != "" && f.AttrValue != "" {
		q = q.Where("EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = products.id AND v.option_values ->> ? = ?)",
			f.AttrKey, f.AttrValue)
	}
	if f.IDs != nil {
		q = q.Where("id IN ?", f.IDs)
	}
	return q
}

// mustJSONList 产出单元素 JSON 数组字面量；分类/标签列存 jsonb 数组，用 @> 命中包含关系。
func mustJSONList(id string) []byte {
	out, err := json.Marshal([]string{id})
	if err != nil {
		return []byte("[]")
	}
	return out
}

func (m *Model) List(ctx context.Context, f ProductListFilter, limit, offset int) (list []*ProductEntity, err error) {
	if f.IDs != nil && len(f.IDs) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		const columns = "id, project_id, name, slug, sku_code, product_type, status, images, images_alt, attribute_ids, category_ids, primary_category_id, brand_id, tag_ids, sort, default_image, default_price, create_time, update_time"
		q := f.apply(tx.WithContext(ctx).Model(&ProductEntity{}))
		if f.Order == "priceAsc" || f.Order == "priceDesc" {
			// 后台价格区间包括停用规格，按同一范围的最低价分页。
			q = orderCollectionQuery(q.Select(columns+", "+minVariantPrice+") AS min_price"), CollectionFilter{Order: f.Order})
		} else {
			q = q.Select(columns).Order("sort ASC, create_time DESC, id ASC")
		}
		if limit > 0 {
			q = q.Limit(limit)
		}
		if offset > 0 {
			q = q.Offset(offset)
		}
		return q.Find(&list).Error
	})
	return list, err
}

// PublishedSinceIDs 返回上架时刻（缺省取创建时间）不早于 since 的在售商品 ID（新品标口径）。
func (m *Model) PublishedSinceIDs(ctx context.Context, projectID string, since time.Time) ([]string, error) {
	ids := make([]string, 0, 16)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Where("project_id = ? AND status = ? AND COALESCE(published_at, create_time) >= ?",
				projectID, "published", since).
			Pluck("id", &ids).Error
	})
	return ids, err
}

// CountByStatus 按状态聚合同一筛选条件下的商品数：状态 Tab 的角标数据源。
func (m *Model) CountByStatus(ctx context.Context, f ProductListFilter) (counts map[string]int64, err error) {
	counts = map[string]int64{}
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		var rows []struct {
			Status string
			Total  int64
		}
		q := tx.WithContext(ctx).Model(&ProductEntity{}).Select("status, count(*) AS total")
		if err := f.apply(q).Group("status").Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			counts[r.Status] = r.Total
		}
		return nil
	})
	return counts, err
}

// ProductStatusIDRow 是商品 ID 与状态的轻量投影（概览统计库存聚合用）。
type ProductStatusIDRow struct {
	ID     string `gorm:"column:id"`
	Status string `gorm:"column:status"`
}

// ListProductStatusIDs 按工程读取商品 ID 与状态的轻量投影（上限 limit）。
func (m *Model) ListProductStatusIDs(ctx context.Context, projectID string, limit int) ([]ProductStatusIDRow, error) {
	var rows []ProductStatusIDRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&ProductEntity{}).
			Select("id, status").
			Where("project_id = ?", projectID).
			Order("sort ASC, create_time DESC, id ASC")
		if limit > 0 {
			q = q.Limit(limit)
		}
		return q.Scan(&rows).Error
	})
	return rows, err
}

const idBatchSize = 500

type CollectionFilter struct {
	IDs        []string
	Order      string
	Keyword    string
	ProjectID  string
	SiteID     string
	Status     string
	CategoryID string
	BrandID    string
	TagID      string

	CategoryIDs []string
	CategoryAll bool
	BrandIDs    []string
	BrandAll    bool

	TagIDs []string

	TagAll bool

	OnSale bool

	MinRating *float64

	MinPriceCents *int64
	MaxPriceCents *int64

	Options map[string][]string
}

func sortedOptionKeys(options map[string][]string) []string {
	if len(options) == 0 {
		return nil
	}
	keys := make([]string, 0, len(options))
	for k := range options {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func whereJsonbAnyOrAll(q *gorm.DB, column string, ids []string, all bool) *gorm.DB {
	join := " OR "
	if all {
		join = " AND "
	}
	conds := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		cond := column + " @> jsonb_build_array(?::text)"
		if column == "category_ids" {
			cond = "(primary_category_id = ? OR " + cond + ")"
			args = append(args, id)
		}
		conds = append(conds, cond)
		args = append(args, id)
	}
	return q.Where("("+strings.Join(conds, join)+")", args...)
}

const collectionBaseColumns = "id, project_id, name, subtitle, description, slug, status, sort, unit, " +
	"images, images_alt, attribute_ids, category_ids, tag_ids, brand_id, related_ids, " +
	"default_image, published_at, create_time, update_time"

const minVariantPrice = "(SELECT MIN(v.price) FROM product_variants v WHERE v.product_id = products.id"
const collectionMinPriceSubquery = minVariantPrice + " AND v.enabled) AS min_price"

const collectionRatingSubqueries = "(SELECT AVG(r.score) FROM product_ratings r WHERE r.product_id = products.id) AS rating_avg, " +
	"(SELECT COUNT(*)::int FROM product_ratings r WHERE r.product_id = products.id) AS rating_count"

const collectionSelectColumns = collectionBaseColumns + ", " + collectionMinPriceSubquery + ", " + collectionRatingSubqueries

// collectionSelectFor 按排序口径最小化相关子查询：未按价格/评分排序时不扫描 variants/ratings。
func collectionSelectFor(order string) string {
	switch order {
	case "priceAsc", "priceDesc":
		return collectionBaseColumns + ", " + collectionMinPriceSubquery
	case "ratingDesc":
		return collectionBaseColumns + ", " + collectionRatingSubqueries
	default:
		return collectionBaseColumns
	}
}

func (m *Model) collectionQuery(tx *gorm.DB, ctx context.Context, f CollectionFilter) *gorm.DB {

	q := tx.WithContext(ctx).Model(&ProductEntity{}).Select(collectionSelectFor(f.Order))
	if f.ProjectID != "" {
		q = q.Where("project_id = ?", f.ProjectID)
	}
	if f.IDs != nil {

		q = q.Where("products.id = ANY((?::text[])::uuid[])", database.TextArray(f.IDs))
	}
	if f.Keyword != "" {
		pattern := literalKeywordPattern(f.Keyword)
		q = q.Where("(name ILIKE ? ESCAPE '\\' OR subtitle ILIKE ? ESCAPE '\\')", pattern, pattern)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}

	if len(f.BrandIDs) > 1 && f.BrandAll {
		for _, id := range f.BrandIDs {
			q = q.Where("brand_id = ?", id)
		}
	} else if len(f.BrandIDs) > 0 {
		q = q.Where("brand_id IN ?", f.BrandIDs)
	} else if f.BrandID != "" {
		q = q.Where("brand_id = ?", f.BrandID)
	}

	if len(f.CategoryIDs) > 0 {
		q = whereJsonbAnyOrAll(q, "category_ids", f.CategoryIDs, f.CategoryAll)
	} else if f.CategoryID != "" {
		q = whereJsonbAnyOrAll(q, "category_ids", []string{f.CategoryID}, false)
	}
	if len(f.TagIDs) > 0 {
		q = whereJsonbAnyOrAll(q, "tag_ids", f.TagIDs, f.TagAll)
	} else if f.TagID != "" {
		q = q.Where("tag_ids @> jsonb_build_array(?::text)", f.TagID)
	}

	// 颜色、尺码、价格和优惠必须能在同一条启用规格上同时满足。
	if f.MinPriceCents != nil || f.MaxPriceCents != nil || f.OnSale || len(f.Options) > 0 {
		variant := tx.WithContext(ctx).Table("product_variants v").Select("1").
			Where("v.product_id = products.id AND v.enabled")
		if f.MinPriceCents != nil {
			variant = variant.Where("v.price >= ?::numeric / 100", *f.MinPriceCents)
		}
		if f.MaxPriceCents != nil {
			variant = variant.Where("v.price <= ?::numeric / 100", *f.MaxPriceCents)
		}
		if f.OnSale {
			variant = variant.Where("v.compare_price > v.price")
		}
		for _, key := range sortedOptionKeys(f.Options) {
			var alternatives []string
			var args []any
			for _, value := range f.Options[key] {
				alternatives = append(alternatives, "v.option_values @> jsonb_build_object(?::text, ?::text)")
				args = append(args, key, value)
			}
			variant = variant.Where("("+strings.Join(alternatives, " OR ")+")", args...)
		}
		q = q.Where("EXISTS (?)", variant)
	}

	if f.MinRating != nil {

		rated := tx.WithContext(ctx).Model(&ProductRatingEntity{}).
			Select("product_id").Group("product_id").Having("AVG(score) >= ?", *f.MinRating)
		q = q.Where("products.id IN (?)", rated)
	}

	return q
}

func (m *Model) ListForCollection(ctx context.Context, f CollectionFilter, limit, offset int) (list []*ProductEntity, err error) {

	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := orderCollectionQuery(m.collectionQuery(tx, ctx, f), f)
		if limit > 0 {
			q = q.Limit(limit).Offset(offset)
		}
		if ferr := q.Find(&list).Error; ferr != nil {
			return ferr
		}
		return hydrateCollectionStatsTx(tx, list, f.Order)
	})
	return list, err
}

// hydrateCollectionStatsTx 对已分页的结果集做按页批量聚合回填（替代主查询里的逐行相关子查询）。
func hydrateCollectionStatsTx(tx *gorm.DB, list []*ProductEntity, order string) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, 0, len(list))
	byID := make(map[string]*ProductEntity, len(list))
	for _, p := range list {
		if p == nil || p.ID == "" {
			continue
		}
		ids = append(ids, p.ID)
		byID[p.ID] = p
	}
	if len(ids) == 0 {
		return nil
	}
	if order != "priceAsc" && order != "priceDesc" {
		var rows []struct {
			ProductID string   `gorm:"column:product_id"`
			MinPrice  *float64 `gorm:"column:min_price"`
		}
		if err := tx.Table("product_variants").
			Select("product_id, MIN(price) AS min_price").
			Where("product_id IN ? AND enabled", ids).
			Group("product_id").
			Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			if p := byID[r.ProductID]; p != nil {
				p.MinPrice = r.MinPrice
			}
		}
	}
	if order != "ratingDesc" {
		var rows []struct {
			ProductID   string   `gorm:"column:product_id"`
			RatingAvg   *float64 `gorm:"column:rating_avg"`
			RatingCount int      `gorm:"column:rating_count"`
		}
		if err := tx.Table("product_ratings").
			Select("product_id, AVG(score) AS rating_avg, COUNT(*)::int AS rating_count").
			Where("product_id IN ?", ids).
			Group("product_id").
			Scan(&rows).Error; err != nil {
			return err
		}
		for _, p := range list {
			if p != nil && p.RatingCount == nil {
				z := 0
				p.RatingCount = &z
			}
		}
		for _, r := range rows {
			if p := byID[r.ProductID]; p != nil {
				p.RatingAvg = r.RatingAvg
				c := r.RatingCount
				p.RatingCount = &c
			}
		}
	}
	return nil
}

func orderCollectionQuery(q *gorm.DB, f CollectionFilter) *gorm.DB {
	// 指定商品保留作者顺序，在数据库分页前完成排序。全部 ID 使用一个绑定数组。
	if len(f.IDs) > 0 && (f.Order == "" || f.Order == "default") {
		return q.Order(clause.OrderBy{Expression: clause.Expr{
			SQL: "array_position((?::text[])::uuid[], products.id)", Vars: []any{database.TextArray(f.IDs)},
		}})
	}
	switch f.Order {
	case "newest":
		return q.Order("create_time DESC, id ASC")
	case "oldest":
		return q.Order("create_time ASC, id ASC")
	case "priceAsc":
		return q.Order("min_price ASC NULLS LAST, id ASC")
	case "priceDesc":
		return q.Order("min_price DESC NULLS LAST, id ASC")
	case "ratingDesc":
		return q.Order("rating_avg DESC NULLS LAST, id ASC")
	default:
		return q.Order("sort ASC, create_time ASC, id ASC")
	}
}

func (m *Model) CountForCollection(ctx context.Context, f CollectionFilter) (n int64, err error) {

	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return m.collectionQuery(tx, ctx, f).Count(&n).Error
	})
	return n, err
}

func productKeywordFilter(q *gorm.DB, keyword string) *gorm.DB {
	if keyword == "" {
		return q
	}
	pattern := literalKeywordPattern(keyword)
	return q.Where(`(name ILIKE ? ESCAPE '\' OR sku_code ILIKE ? ESCAPE '\')`, pattern, pattern)
}

// 商品模块唯一的 LIKE 关键词构造点，用户输入一律按字面量处理。
func literalKeywordPattern(keyword string) string {
	return "%" + database.EscapeLikePattern(keyword) + "%"
}

func (m *Model) Count(ctx context.Context, f ProductListFilter) (n int64, err error) {
	if f.IDs != nil && len(f.IDs) == 0 {
		return 0, nil
	}
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return f.apply(tx.WithContext(ctx).Model(&ProductEntity{})).Count(&n).Error
	})
	return n, err
}

func (m *Model) Update(ctx context.Context, e *ProductEntity) (err error) {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return m.UpdateTx(ctx, tx, e)
	})
}

func (m *Model) UpdateTx(ctx context.Context, tx *gorm.DB, e *ProductEntity) (err error) {
	return tx.WithContext(ctx).Model(&ProductEntity{}).Where("id = ?", e.ID).Save(e).Error
}

func (m *Model) PatchDescriptionTx(ctx context.Context, tx *gorm.DB, product *ProductEntity) error {
	result := tx.WithContext(ctx).Model(&ProductEntity{}).
		Where("project_id = ? AND id = ?", product.ProjectID, product.ID).
		Select("Description", "UpdatedAt").Updates(product)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ListDescriptionBlockRefs 还要覆盖切回富文本后保留的区块。
func (m *Model) ListDescriptionBlockRefs(ctx context.Context, projectID, blockID string) ([]ProductEntity, error) {
	var products []ProductEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return descriptionBlockProducts(tx, projectID, blockID).Select("id", "name").Find(&products).Error
	})
	return products, err
}

func (m *Model) Delete(ctx context.Context, id, projectID string) (err error) {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.DeleteTx(ctx, tx, id)
	})
}

func (m *Model) DeleteTx(ctx context.Context, tx *gorm.DB, id string) (err error) {
	return tx.WithContext(ctx).Model(&ProductEntity{}).Where("id = ?", id).Delete(&ProductEntity{}).Error
}

// HasPriceAdjustmentItemsTx 检查商品或其变体是否被调价历史明细引用（外键 RESTRICT）。
func (m *Model) HasPriceAdjustmentItemsTx(ctx context.Context, tx *gorm.DB, productIDs []string) (bool, error) {
	if len(productIDs) == 0 {
		return false, nil
	}
	var count int64
	if err := tx.WithContext(ctx).Table("product_price_adjustment_items").
		Where("product_id IN ?", productIDs).
		Limit(1).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteRatingsByProductsTx 清理待删商品的评分明细，避免残留孤儿评分。
func (m *Model) DeleteRatingsByProductsTx(ctx context.Context, tx *gorm.DB, productIDs []string) error {
	if len(productIDs) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Table("product_ratings").
		Where("product_id IN ?", productIDs).Delete(nil).Error
}

func (m *Model) ListVariants(ctx context.Context, productID string) (list []*VariantEntity, err error) {
	err = m.VariantDB(ctx).Where("product_id = ?", productID).
		Order("sort ASC, create_time ASC, id ASC").Find(&list).Error
	return list, err
}

// ListVariantsTx 在调用方事务内读商品变量，供同事务的校验看到未提交变更。
func (m *Model) ListVariantsTx(ctx context.Context, tx *gorm.DB, productID string) (list []*VariantEntity, err error) {
	err = tx.WithContext(ctx).Model(&VariantEntity{}).Where("product_id = ?", productID).
		Order("sort ASC, create_time ASC, id ASC").Find(&list).Error
	return list, err
}

func (m *Model) ListVariantsByProducts(ctx context.Context, productIDs []string) (list []*VariantEntity, err error) {
	if len(productIDs) == 0 {
		return nil, nil
	}

	err = m.VariantDB(ctx).Where("product_id IN ?", productIDs).
		Order("sort ASC, id ASC").Find(&list).Error
	return list, err
}

const variantPriceFactColumns = "id, product_id, price, compare_price, enabled"

func (m *Model) ListVariantPriceFacts(ctx context.Context, productIDs []string) (list []*VariantEntity, err error) {
	if len(productIDs) == 0 {
		return nil, nil
	}

	err = m.VariantDB(ctx).Select(variantPriceFactColumns).
		Where("product_id IN ?", productIDs).Order("sort ASC, id ASC").Find(&list).Error
	return list, err
}

func (m *Model) ListVariantsByIDs(ctx context.Context, ids []string, projectID string) (list []*VariantEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&VariantEntity{}).
			Joins("JOIN products AS p ON p.id = product_variants.product_id").
			Where("product_variants.id IN ? AND p.project_id = ?", ids, projectID).Find(&list).Error
	})
	return list, err
}

const variantPublicFactColumns = "product_variants.id, product_variants.product_id, product_variants.price, product_variants.enabled"

func (m *Model) ListVariantPublicFacts(ctx context.Context, ids []string, projectID string) (list []*VariantEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&VariantEntity{}).
			Select(variantPublicFactColumns).
			Joins("JOIN products AS p ON p.id = product_variants.product_id").
			Where("product_variants.id IN ? AND p.project_id = ?", ids, projectID).Find(&list).Error
	})
	return list, err
}

const variantOptionFactColumns = "id, product_id, sku_code, price, enabled, sort"

func (m *Model) ListVariantOptionFacts(ctx context.Context, productIDs []string) (list []*VariantEntity, err error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	err = m.VariantDB(ctx).Select(variantOptionFactColumns).
		Where("product_id IN ?", productIDs).Order("sort ASC, id ASC").Find(&list).Error
	return list, err
}

const variantDisplayFactColumns = "id, product_id, sku_code, price, compare_price, image, option_values, enabled, sort"

func (m *Model) ListVariantDisplayFacts(ctx context.Context, productIDs []string) (list []*VariantEntity, err error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	err = m.VariantDB(ctx).Select(variantDisplayFactColumns).
		Where("product_id IN ?", productIDs).
		Order("sort ASC, create_time ASC, id ASC").Find(&list).Error
	return list, err
}

func (m *Model) GetVariantScoped(ctx context.Context, id, projectID string) (e *VariantEntity, err error) {
	e = &VariantEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&VariantEntity{}).
			Joins("JOIN products AS p ON p.id = product_variants.product_id").
			Where("product_variants.id = ? AND p.project_id = ?", id, projectID).
			First(e).Error
	})
	return e, err
}

func (m *Model) GetVariant(ctx context.Context, id string) (e *VariantEntity, err error) {
	e = &VariantEntity{}
	err = m.VariantDB(ctx).Where("id = ?", id).First(e).Error
	return e, err
}

func (m *Model) GetVariantForUpdateTx(ctx context.Context, tx *gorm.DB, id, productID string) (e *VariantEntity, err error) {
	e = &VariantEntity{}
	err = tx.WithContext(ctx).Where("id = ? AND product_id = ?", id, productID).
		Clauses(clause.Locking{Strength: "UPDATE"}).First(e).Error
	return e, err
}

func (m *Model) SKUExists(ctx context.Context, productID, skuCode, excludeID string) (exists bool, err error) {
	q := m.VariantDB(ctx).Where("product_id = ? AND sku_code = ?", productID, skuCode)
	if excludeID != "" {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err = q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (m *Model) CreateVariant(ctx context.Context, e *VariantEntity) (err error) {
	return m.CreateVariantTx(ctx, m.db, e)
}

func (m *Model) CreateVariantTx(ctx context.Context, tx *gorm.DB, e *VariantEntity) (err error) {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) UpdateVariantEnabledTx(ctx context.Context, tx *gorm.DB, productID, id string, enabled bool, at time.Time) error {
	result := tx.WithContext(ctx).Model(&VariantEntity{}).
		Where("product_id = ? AND id = ?", productID, id).
		Updates(map[string]any{"enabled": enabled, "update_time": at})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) UpdateVariantTx(ctx context.Context, tx *gorm.DB, e *VariantEntity) (err error) {
	return tx.WithContext(ctx).Model(&VariantEntity{}).Where("id = ?", e.ID).Save(e).Error
}

func (m *Model) UpdateVariantWarehouseSKUsTx(ctx context.Context, tx *gorm.DB, variantID string, refs json.RawMessage, at time.Time) (err error) {
	db := tx
	if db == nil {
		db = m.db
	}
	return db.WithContext(ctx).Model(&VariantEntity{}).
		Where("id = ?", variantID).
		Updates(map[string]any{"warehouse_skus": refs, "update_time": at}).Error
}

func (m *Model) DeleteVariantTx(ctx context.Context, tx *gorm.DB, id string) (err error) {
	return tx.WithContext(ctx).Model(&VariantEntity{}).Where("id = ?", id).Delete(&VariantEntity{}).Error
}

func (m *Model) UpdateVariant(ctx context.Context, e *VariantEntity) (err error) {
	return m.UpdateVariantTx(ctx, m.db, e)
}

func (m *Model) DeleteVariant(ctx context.Context, id string) (err error) {
	return m.DeleteVariantTx(ctx, m.db, id)
}

func (m *Model) UpdateVariantCost(ctx context.Context, variantID string, cost float64, at time.Time) (err error) {
	return m.UpdateVariantCostTx(ctx, nil, variantID, cost, at)
}

func (m *Model) UpdateVariantCostTx(ctx context.Context, tx *gorm.DB, variantID string, cost float64, at time.Time) (err error) {
	handle := tx
	if handle == nil {
		handle = m.db.WithContext(ctx)
	}
	res := handle.WithContext(ctx).Model(&VariantEntity{}).Where("id = ?", variantID).
		Updates(map[string]any{"cost_price": cost, "update_time": at})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) SaveVariantsTx(tx *gorm.DB, updated, created []*VariantEntity) (err error) {
	for _, v := range updated {
		if err = tx.Model(&VariantEntity{}).Where("id = ?", v.ID).Save(v).Error; err != nil {
			return err
		}
	}
	if len(created) == 0 {
		return nil
	}
	return tx.CreateInBatches(created, 100).Error
}

func (m *Model) GetForUpdateTx(ctx context.Context, tx *gorm.DB, id, projectID string) (e *ProductEntity, err error) {
	e = &ProductEntity{}
	err = productRows(ctx, tx).
		Where("id = ? AND project_id = ?", id, projectID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(e).Error
	return e, err
}

// ListProductsForUpdateTx 在调用方事务内按 id 升序一次锁读多条商品（批量写消除逐 id 加锁查询）。
func (m *Model) ListProductsForUpdateTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (list []*ProductEntity, err error) {
	if tx == nil || len(ids) == 0 {
		return nil, nil
	}
	err = productRows(ctx, tx).
		Where("project_id = ? AND id IN ?", projectID, ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

// ListByIDsTx 在调用方事务内一次读取多条商品的本地化相关字段（消除翻译中心 N+1）。
func (m *Model) ListByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) ([]*ProductEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []*ProductEntity
	err := tx.WithContext(ctx).Model(&ProductEntity{}).
		Select("id, project_id, name, subtitle, description, seo_title, seo_description, slug, default_image").
		Where("project_id = ? AND id IN ?", projectID, ids).
		Find(&rows).Error
	return rows, err
}

func (m *Model) ListAllColumnsForTranslation(ctx context.Context, projectID string) (list []*ProductEntity, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {

		return productRows(ctx, tx).
			Where("project_id = ?", projectID).
			Order("sort ASC, create_time DESC, id ASC").
			Find(&list).Error
	})
	return list, err
}

// FindNeighbors 按 create_time 与 id 查同一工程内紧邻的上一件/下一件已上架商品。
func (m *Model) FindNeighbors(ctx context.Context, projectID, id string, createdAt time.Time) (prev, next *ProductEntity, err error) {
	if m == nil || m.db == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(id) == "" {
		return nil, nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var pRow, nRow ProductEntity
		perr := tx.WithContext(ctx).Model(&ProductEntity{}).
			Select("id, name, slug, default_image, create_time").
			Where("project_id = ? AND status = ? AND id <> ? AND (create_time < ? OR (create_time = ? AND id < ?))",
				projectID, "published", id, createdAt, createdAt, id).
			Order("create_time DESC, id DESC").
			Limit(1).
			Take(&pRow).Error
		if perr == nil {
			prev = &pRow
		} else if perr != gorm.ErrRecordNotFound {
			return perr
		}
		nerr := tx.WithContext(ctx).Model(&ProductEntity{}).
			Select("id, name, slug, default_image, create_time").
			Where("project_id = ? AND status = ? AND id <> ? AND (create_time > ? OR (create_time = ? AND id > ?))",
				projectID, "published", id, createdAt, createdAt, id).
			Order("create_time ASC, id ASC").
			Limit(1).
			Take(&nRow).Error
		if nerr == nil {
			next = &nRow
		} else if nerr != gorm.ErrRecordNotFound {
			return nerr
		}
		return nil
	})
	return prev, next, err
}

// CountPublishedByCategory 统计工程内每个商品分类下已发布商品数量。
func (m *Model) CountPublishedByCategory(ctx context.Context, projectID string) (map[string]int, error) {
	counts := map[string]int{}
	if m == nil || m.db == nil || strings.TrimSpace(projectID) == "" {
		return counts, nil
	}
	type catRow struct {
		CategoryIDs       json.RawMessage `gorm:"column:category_ids"`
		PrimaryCategoryID *string         `gorm:"column:primary_category_id"`
	}
	var rows []catRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select("category_ids, primary_category_id").
			Where("project_id = ? AND status = ?", projectID, "published").
			Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		seen := map[string]bool{}
		if r.PrimaryCategoryID != nil && strings.TrimSpace(*r.PrimaryCategoryID) != "" {
			seen[strings.TrimSpace(*r.PrimaryCategoryID)] = true
		}
		if len(r.CategoryIDs) > 0 {
			var ids []string
			if json.Unmarshal(r.CategoryIDs, &ids) == nil {
				for _, cid := range ids {
					if cid = strings.TrimSpace(cid); cid != "" {
						seen[cid] = true
					}
				}
			}
		}
		for cid := range seen {
			counts[cid]++
		}
	}
	return counts, nil
}

// ListVariantsByProductIDs 取一批商品的变体（列表页可售/未配置判定用）。
func (m *Model) ListVariantsByProductIDs(ctx context.Context, projectID string, productIDs []string) (list []*VariantEntity, err error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("product_variants AS v").
			Select("v.*").
			Joins("JOIN products AS p ON p.id = v.product_id").
			Where("p.project_id = ? AND v.product_id IN ?", projectID, productIDs).
			Order("v.sort ASC, v.id ASC").Find(&list).Error
	})
	return list, err
}

// ProductSnapshotFacts 是下单快照需要的商品事实（类型/主图/分类/品牌）。
type ProductSnapshotFacts struct {
	ID           string
	Name         string
	ProjectID    string
	ProductType  string
	DefaultImage string
	CategoryIDs  json.RawMessage
	BrandID      *string
}

// ListProductSnapshotFacts 取一批商品的快照事实（分类/品牌快照用）。
func (m *Model) ListProductSnapshotFacts(ctx context.Context, projectID string, ids []string) (list []*ProductSnapshotFacts, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("products AS p").
			Select("p.id, p.name, p.project_id, p.product_type, p.default_image, p.category_ids, p.brand_id").
			Where("p.project_id = ? AND p.id IN ?", projectID, ids).
			Scan(&list).Error
	})
	return list, err
}

// CategoryNamesByIDs 取分类名称（分类快照用）。
func (m *Model) CategoryNamesByIDs(ctx context.Context, projectID string, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   string `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("product_categories").
			Select("id, name").Where("project_id = ? AND id IN ?", projectID, ids).Scan(&rows).Error
	})
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// BrandNamesByIDs 取品牌名称（品牌快照用）。
func (m *Model) BrandNamesByIDs(ctx context.Context, projectID string, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   string `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("product_brands").
			Select("id, name").Where("project_id = ? AND id IN ?", projectID, ids).Scan(&rows).Error
	})
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// DraftConflictsTx 在同一工程一次检查整表的编码和网址。
func (m *Model) DraftConflictsTx(ctx context.Context, tx *gorm.DB, project string, skus, slugs []string) (rows []ProductEntity, err error) {
	err = tx.WithContext(ctx).Select("sku_code", "slug").Where("project_id = ? AND (sku_code IN ? OR slug IN ?)", project, skus, slugs).Find(&rows).Error
	return
}

func (m *Model) CreateDraftsTx(ctx context.Context, tx *gorm.DB, products []*ProductEntity, variants []*VariantEntity) error {
	if err := tx.WithContext(ctx).CreateInBatches(products, 100).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).CreateInBatches(variants, 100).Error
}

// PatchDraftCopyTx 只写锁定行的文案，不更新发布状态、价格或关联。
func (m *Model) PatchDraftCopyTx(ctx context.Context, tx *gorm.DB, p *ProductEntity) (int64, error) {
	res := tx.WithContext(ctx).Model(&ProductEntity{}).
		Where("id = ? AND project_id = ? AND status = ? AND update_time = ?", p.ID, p.ProjectID, p.Status, p.UpdatedAt).
		Updates(map[string]any{"subtitle": p.Subtitle, "seo_title": p.SEOTitle, "seo_description": p.SEODescription})
	return res.RowsAffected, res.Error
}

// HasVariantCodesTx 只检查同工程商品的变体，避免批量导入误用既有 SKU。
func (m *Model) HasVariantCodesTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string) (bool, error) {
	products := tx.WithContext(ctx).Model(&ProductEntity{}).Select("id").Where("project_id = ?", projectID)
	var matches []string
	err := tx.WithContext(ctx).Model(&VariantEntity{}).Where("product_id IN (?) AND sku_code IN ?", products, codes).Limit(1).Pluck("sku_code", &matches).Error
	return len(matches) > 0, err
}

// ListCatalogDrafts 只取站点已选示例草稿。白名单读取变体，不加载成本、库存构成、条码或其他业务元数据。
func (m *Model) ListCatalogDrafts(ctx context.Context, projectID string, ids []string, limit int) (products []*ProductEntity, variants []*VariantEntity, err error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Model(&ProductEntity{}).
			Select("id", "name", "subtitle", "description", "slug", "sku_code", "unit", "seo_title", "seo_description", "images", "images_alt", "attribute_ids", "default_price", "default_image", "product_type").
			Where("project_id = ? AND id IN ? AND status = ? AND product_type = ? AND metadata @> ?", projectID, ids, "draft", "variable", `{"catalogSample":true}`).
			Order("slug ASC").Limit(limit).Find(&products).Error; err != nil {
			return err
		}
		if len(products) == 0 || len(products) == limit {
			return nil
		}
		productIDs := make([]string, 0, len(products))
		for _, p := range products {
			productIDs = append(productIDs, p.ID)
		}
		return tx.WithContext(ctx).Model(&VariantEntity{}).
			Select("product_id", "sku_code", "price", "enabled", "option_values").
			Where("product_id IN ?", productIDs).Order("sort ASC, id ASC").Find(&variants).Error
	})
	return products, variants, err
}
