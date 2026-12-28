package productmodel

import (
	"context"

	"gorm.io/gorm"

	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/rls"
)

// publicCatalogPublicationTable 是公开商品目录专用只读关联的发布子查询表。
// 商品模块只在这里读 presentation 的两张表（presentation_instances、presentation_publications）
// 以及 site_publish_targets（只读联表例外登记：仅用于按站点启用投放过滤公开商品目录，写归属仍在 presentation）。
const publicCatalogPublicationTable = "presentation_instances"

// publicCatalogPathTrimSet 是 Go unicode.IsSpace 覆盖的全部空白字符。
// SQL 侧用它裁边判空，保证「路径全是空白」的判定与 strings.TrimSpace 一致。
const publicCatalogPathTrimSet = " \t\n\v\f\r\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

// publicCatalogQuery 是列表与计数共用的同一 query builder：
// 商品过滤复用 collectionQuery，再在聚合/分页/计数之前按站点、角色、语言和有效投放限定候选。
func (m *Model) publicCatalogQuery(tx *gorm.DB, ctx context.Context, f CollectionFilter, lang string) *gorm.DB {
	publications := tx.Table(publicCatalogPublicationTable+" AS i").
		Select("i.entity_id, MIN(pp.active_path) AS active_path").
		Joins("JOIN presentation_publications AS pp ON pp.presentation_id = i.id").
		Where("i.project_id = ? AND i.deleted_at IS NULL AND i.entity_type = ? AND i.instance_role = ?", f.ProjectID, productcontract.EntityTypeProduct, "detail").
		Where("pp.lang = ? AND pp.artifact_id IS NOT NULL AND NOT pp.path_pending", lang).
		Where("btrim(pp.active_path, ?) <> ''", publicCatalogPathTrimSet).
		Group("i.entity_id")
	if f.SiteID != "" {
		publications = publications.
			Joins("JOIN site_publish_targets AS spt ON spt.site_id = i.site_id AND spt.entity_type = i.entity_type AND spt.entity_id = i.entity_id AND spt.enabled = true").
			Where("i.site_id = ?", f.SiteID)
	}
	return m.collectionQuery(tx, ctx, f).
		Joins("JOIN (?) AS catalog_publications ON catalog_publications.entity_id = products.id", publications)
}

// ListPublicCatalogPage 返回本页行与发布路径，按需附带窗口计数。
// 候选资格（工程、语言、有产物、路径非空）全由 SQL 判定；路径原值返回，不做二次裁剪。
func (m *Model) ListPublicCatalogPage(ctx context.Context, f CollectionFilter, lang string, limit, offset int, withTotal bool) (list []*ProductEntity, paths map[string]string, total int64, err error) {
	// 与 collectionPageRow 同形但字段独立：匿名嵌入未导出类型时 GORM 的 Scan 可能整段忽略。
	type publicCatalogRow struct {
		ProductEntity
		TotalCount int64  `gorm:"column:total_count"`
		ActivePath string `gorm:"column:active_path"`
	}
	rows := make([]publicCatalogRow, 0)
	paths = map[string]string{}
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := orderCollectionQuery(m.publicCatalogQuery(tx, ctx, f, lang), f)
		if limit > 0 {
			q = q.Limit(limit).Offset(offset)
		}
		cols := collectionSelectFor(f.Order) + ", catalog_publications.active_path"
		if withTotal {
			cols += ", COUNT(*) OVER() AS total_count"
		}
		if ferr := q.Select(cols).
			Find(&rows).Error; ferr != nil {
			return ferr
		}
		list = make([]*ProductEntity, 0, len(rows))
		for i := range rows {
			list = append(list, &rows[i].ProductEntity)
			paths[rows[i].ID] = rows[i].ActivePath
			if rows[i].TotalCount > total {
				total = rows[i].TotalCount
			}
		}
		return hydrateCollectionStatsTx(tx, list, f.Order)
	})
	if err != nil {
		return nil, nil, 0, err
	}
	return list, paths, total, nil
}

// CountPublicCatalog 与列表共用同一 builder 与同一发布筛选，供深页定位有效查询范围。
func (m *Model) CountPublicCatalog(ctx context.Context, f CollectionFilter, lang string) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return m.publicCatalogQuery(tx, ctx, f, lang).Count(&n).Error
	})
	return n, err
}

// 选品和购买使用相同的本站有效发布条件，先过滤再分页。
func sitePublicProductQuery(tx *gorm.DB, projectID, siteID string) *gorm.DB {
	return tx.Table(publicCatalogPublicationTable+" AS i").
		Joins("JOIN presentation_publications AS pp ON pp.presentation_id = i.id").
		Joins("JOIN site_publish_targets AS spt ON spt.site_id = i.site_id AND spt.entity_type = i.entity_type AND spt.entity_id = i.entity_id AND spt.enabled = true").
		Where("i.project_id = ? AND i.site_id = ? AND i.deleted_at IS NULL AND i.entity_type = ?", projectID, siteID, productcontract.EntityTypeProduct).
		Where("pp.artifact_id IS NOT NULL AND NOT pp.path_pending").
		Where("btrim(pp.active_path, ?) <> ''", publicCatalogPathTrimSet).
		Group("i.entity_id")
}

// SitePublicProductPaths 返回目标站点上已启用投放、未软删且拥有有效发布产物的商品详情路径。
func (m *Model) SitePublicProductPaths(ctx context.Context, projectID, siteID string, productIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(productIDs))
	if siteID == "" || len(productIDs) == 0 {
		return out, nil
	}
	var allowed []struct{ EntityID, ActivePath string }
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return sitePublicProductQuery(tx, projectID, siteID).
			Select("i.entity_id, MIN(pp.active_path) AS active_path").
			Where("i.entity_id IN ?", productIDs).Scan(&allowed).Error
	})
	if err != nil {
		return nil, err
	}
	for _, row := range allowed {
		out[row.EntityID] = row.ActivePath
	}
	return out, nil
}

// CatalogFacetCounts 只统计本站当前语言可见商品的候选，和分页共用发布资格。
// 一个商品多条规格、主分类同时列在附属分类时均只计一次。
func (m *Model) CatalogFacetCounts(ctx context.Context, f CollectionFilter, lang string) (map[string]map[string]int, error) {
	var rows []struct {
		Facet string
		Value string
		N     int
	}
	err := rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		products := m.publicCatalogQuery(tx, ctx, f, lang).
			Select("products.id, primary_category_id, category_ids, brand_id, tag_ids")
		primary := tx.Table("(VALUES (1)) AS one(n)").Select("? AS facet,p.primary_category_id::text AS value", "category")
		categories := tx.Table("(VALUES (1)) AS one(n)").Select("? AS facet,jsonb_array_elements_text(p.category_ids) AS value", "category")
		brand := tx.Table("(VALUES (1)) AS one(n)").Select("? AS facet,p.brand_id::text AS value", "brand")
		tags := tx.Table("(VALUES (1)) AS one(n)").Select("? AS facet,jsonb_array_elements_text(p.tag_ids) AS value", "tag")
		options := tx.Table("product_variants AS v").Select("'option.' || opt.key AS facet,opt.value").
			Joins("CROSS JOIN LATERAL jsonb_each_text(v.option_values) AS opt").Where("v.product_id=p.id AND v.enabled")
		return tx.Table("(?) AS p", products).Select("choices.facet,choices.value,COUNT(DISTINCT p.id) AS n").
			Joins("CROSS JOIN LATERAL (? UNION ALL ? UNION ALL ? UNION ALL ? UNION ALL ?) AS choices", primary, categories, brand, tags, options).
			Where("choices.value IS NOT NULL").Group("choices.facet,choices.value").Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]int)
	for _, row := range rows {
		if out[row.Facet] == nil {
			out[row.Facet] = make(map[string]int)
		}
		out[row.Facet][row.Value] = row.N
	}
	return out, nil
}
