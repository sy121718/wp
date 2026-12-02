package productservice

import (
	"context"

	productmodel "go_wp/internal/module/product/model"
)

// VariantProductIDs 返回变体 → 商品 id。
func (s *Service) VariantProductIDs(ctx context.Context, projectID string, variantIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(variantIDs))
	if len(variantIDs) == 0 {
		return out, nil
	}
	entities, err := s.m.ListVariantsByIDs(ctx, variantIDs, projectID)
	if err != nil {
		return nil, err
	}
	for _, v := range entities {
		out[v.ID] = v.ProductID
	}
	return out, nil
}

// VariantSKUCodes 返回变体 → 主 SKU 编码。
func (s *Service) VariantSKUCodes(ctx context.Context, projectID string, variantIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(variantIDs))
	if len(variantIDs) == 0 {
		return out, nil
	}
	entities, err := s.m.ListVariantsByIDs(ctx, variantIDs, projectID)
	if err != nil {
		return nil, err
	}
	for _, v := range entities {
		out[v.ID] = v.SKUCode
	}
	return out, nil
}

// VariantSKULines 返回变体 → SKU 构成（sku_code → 每件用量）。
func (s *Service) VariantSKULines(ctx context.Context, projectID string, variantIDs []string) (map[string]map[string]int, error) {
	out := make(map[string]map[string]int, len(variantIDs))
	if len(variantIDs) == 0 {
		return out, nil
	}
	entities, err := s.m.ListVariantsByIDs(ctx, variantIDs, projectID)
	if err != nil {
		return nil, err
	}
	for _, v := range entities {
		lines := productmodel.DecodeSKULines(v.SKULines)
		bySKU := make(map[string]int, len(lines))
		for _, l := range lines {
			bySKU[l.SKUCode] = l.Qty
		}
		out[v.ID] = bySKU
	}
	return out, nil
}

// VariantIDsBySKUCode 返回引用该 SKU 编码的变体 id（按 sku_lines 反查）。
func (s *Service) VariantIDsBySKUCode(ctx context.Context, projectID, skuCode string) ([]string, error) {
	return s.m.VariantIDsBySKUCode(ctx, projectID, skuCode)
}
