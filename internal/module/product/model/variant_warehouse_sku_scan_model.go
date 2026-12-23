package productmodel

import (
	"context"
	"strings"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// skuLineProbe 构造 sku_lines 的包含探针：按 sku_code 命中。
func skuLineProbe(skuCode string) (string, error) {
	b, err := json.Marshal([]map[string]any{{"sku_code": skuCode}})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// VariantsBySKUCodes 返回 sku_lines 引用了任一给定 SKU 编码的变体（按 sku_lines 反查）。
func (m *Model) VariantsBySKUCodes(ctx context.Context, projectID string, skuCodes []string) (rows []*VariantEntity, err error) {
	probes := make([]string, 0, len(skuCodes))
	for _, c := range skuCodes {
		if p, perr := skuLineProbe(c); perr == nil {
			probes = append(probes, p)
		}
	}
	if len(probes) == 0 {
		return nil, nil
	}
	marks := make([]string, 0, len(probes))
	args := []any{projectID}
	for _, p := range probes {
		marks = append(marks, "?::jsonb")
		args = append(args, p)
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).
			Table("product_variants AS v").
			Select("v.*").
			Joins("JOIN products AS p ON p.id = v.product_id").
			Where("p.project_id = ?", projectID).
			Where("v.sku_lines @> ANY(ARRAY["+strings.Join(marks, ", ")+"])", args[1:]...).
			Order("v.id ASC").
			Find(&rows).Error
	})
	return rows, err
}

// VariantIDsBySKUCode 返回引用了给定 SKU 编码的变体 id。
func (m *Model) VariantIDsBySKUCode(ctx context.Context, projectID, skuCode string) (ids []string, err error) {
	probe, perr := skuLineProbe(skuCode)
	if perr != nil {
		return nil, perr
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).
			Table("product_variants AS v").
			Select("v.id").
			Joins("JOIN products AS p ON p.id = v.product_id").
			Where("p.project_id = ?", projectID).
			Where("v.sku_lines @> ?::jsonb", probe).
			Order("v.id ASC").
			Pluck("v.id", &ids).Error
	})
	return ids, err
}

// VariantIDsBySKUCodes 批量反查多个 SKU 编码被哪些变体引用（一次 SQL 查齐，本地按 sku_code 分组）。
func (m *Model) VariantIDsBySKUCodes(ctx context.Context, projectID string, skuCodes []string) (map[string][]string, error) {
	clean := normalizeBatchStrings(skuCodes)
	out := make(map[string][]string, len(clean))
	if len(clean) == 0 {
		return out, nil
	}
	rows, err := m.VariantsBySKUCodes(ctx, projectID, clean)
	if err != nil {
		return nil, err
	}
	want := make(map[string]struct{}, len(clean))
	for _, code := range clean {
		want[code] = struct{}{}
	}
	for _, v := range rows {
		for _, line := range DecodeSKULines(v.SKULines) {
			if _, ok := want[line.SKUCode]; ok {
				out[line.SKUCode] = append(out[line.SKUCode], v.ID)
			}
		}
	}
	return out, nil
}
