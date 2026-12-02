package productservice

import (
	"context"
	"strings"

	"gorm.io/gorm"

	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
)

// validatePublishableTx 是上架强校验：至少 1 条启用变量，且每条启用变量至少 1 条 SKU 构成，
// 所引用 SKU 均存在于主档且为启用状态。草稿不校验。
func (s *Service) validatePublishableTx(ctx context.Context, tx *gorm.DB, projectID, productID string) error {
	variants, err := s.m.ListVariants(ctx, productID)
	if err != nil {
		return err
	}
	enabled := 0
	codes := make([]string, 0)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		enabled++
		for _, l := range productmodel.DecodeSKULines(v.SKULines) {
			codes = append(codes, l.SKUCode)
		}
	}
	if enabled == 0 {
		return productenums.Err(productenums.ErrPublishNoVariant)
	}
	// 每条启用变量都必须有至少一条 SKU 构成。
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		if len(productmodel.DecodeSKULines(v.SKULines)) == 0 {
			return productenums.Err(productenums.ErrPublishSKUMissing)
		}
	}
	if len(codes) == 0 {
		return productenums.Err(productenums.ErrPublishSKUMissing)
	}
	if s.invSvc == nil {
		// 未接库存只读口（如构建/测试装配）时只做结构校验；生产装配一定会接。
		return nil
	}
	active, aerr := s.invSvc.ActiveSKUCodes(ctx, projectID, codes)
	if aerr != nil {
		return aerr
	}
	for _, code := range codes {
		if !active[strings.ToUpper(strings.TrimSpace(code))] {
			return productenums.Err(productenums.ErrPublishSKUOff)
		}
	}
	return nil
}
