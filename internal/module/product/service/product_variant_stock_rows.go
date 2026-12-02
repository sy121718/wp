package productservice

import (
	"context"
	"strings"

	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
)

// fillVariantAvailability 用 SKU 构成聚合每个变量的可售量：
// 变量可售 = min(floor(AvailableBySKU(sku_code) / qty))，任一构成项缺货即为 0。
func (s *Service) fillVariantAvailability(ctx context.Context, projectID string, rows []*productdto.VariantResp) error {
	if s.invSvc == nil || len(rows) == 0 {
		return nil
	}
	codes := make([]string, 0)
	seen := map[string]bool{}
	linesByVariant := make(map[string][]productmodel.SKULine, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		lines := make([]productmodel.SKULine, 0, len(row.SKULines))
		for _, l := range row.SKULines {
			lines = append(lines, productmodel.SKULine{SKUCode: l.SKUCode, Qty: l.Qty})
			if !seen[strings.ToUpper(l.SKUCode)] {
				seen[strings.ToUpper(l.SKUCode)] = true
				codes = append(codes, l.SKUCode)
			}
		}
		linesByVariant[row.ID] = lines
	}
	avail := map[string]int{}
	if len(codes) > 0 {
		facts, err := s.invSvc.AvailableBySKU(ctx, projectID, codes)
		if err != nil {
			return err
		}
		for _, f := range facts {
			if f != nil {
				avail[strings.ToUpper(f.SKUCode)] = f.Available
			}
		}
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		row.Available = variantAvailable(linesByVariant[row.ID], avail)
		row.StockTotal = row.Available
	}
	return nil
}

// variantAvailable 计算变量可售：min(floor(库存/每件用量))，空构成视为 0。
func variantAvailable(lines []productmodel.SKULine, avail map[string]int) int {
	if len(lines) == 0 {
		return 0
	}
	min := -1
	for _, l := range lines {
		if l.Qty < 1 {
			return 0
		}
		got := avail[strings.ToUpper(l.SKUCode)] / l.Qty
		if min < 0 || got < min {
			min = got
		}
	}
	if min < 0 {
		return 0
	}
	return min
}
