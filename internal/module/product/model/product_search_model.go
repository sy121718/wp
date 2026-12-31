package productmodel

import (
	"context"
	"strings"

	"gorm.io/gorm"

	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/rls"
)

func (m *Model) SearchPublished(ctx context.Context, projectID, keyword string, publishedIDs []string, limit int, matchSKU bool) (list []*ProductEntity, err error) {
	projectID = strings.TrimSpace(projectID)
	keyword = strings.TrimSpace(keyword)
	if projectID == "" || keyword == "" {
		return nil, nil
	}
	if limit <= 0 || limit > productcontract.MaxPickedProducts {
		limit = productcontract.MaxPickedProducts
	}
	pattern := literalKeywordPattern(keyword)

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		columns := "id, project_id, name, subtitle, slug, status, default_image, update_time"
		if matchSKU {
			columns += ", sku_code"
		}
		q := tx.Model(&ProductEntity{}).
			Select(columns).
			Where("project_id = ?", projectID).
			Where("status = ?", productenums.StatusPublished)
		if len(publishedIDs) > 0 {
			q = q.Where("id IN ?", publishedIDs)
		}
		const text = `products.name ILIKE ? ESCAPE '\' OR products.subtitle ILIKE ? ESCAPE '\'`
		if matchSKU {
			// 仅工作台可按编码定位商品。用 EXISTS 保留每件商品一行，命中多个规格也只占一个名额。
			q = q.Where("("+text+`
				OR products.sku_code ILIKE ? ESCAPE '\'
				OR EXISTS (
					SELECT 1 FROM product_variants AS v
					WHERE v.product_id = products.id AND v.enabled AND (
						v.sku_code ILIKE ? ESCAPE '\'
						OR EXISTS (
							SELECT 1 FROM jsonb_array_elements(v.sku_lines) AS line
							WHERE line->>'sku_code' ILIKE ? ESCAPE '\'
						)
					)
				))`, pattern, pattern, pattern, pattern, pattern)
		} else {
			q = q.Where("("+text+")", pattern, pattern)
		}
		return q.Order("update_time DESC, id DESC").
			Limit(limit).
			Find(&list).Error
	})
	return list, err
}
