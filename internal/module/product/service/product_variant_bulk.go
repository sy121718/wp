package productservice

import (
	"context"
	"strings"

	"gorm.io/gorm"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
)

// BulkUpdateVariantPrices 一次给多个变量设价（全成或全败，同事务）。
func (s *Service) BulkUpdateVariantPrices(ctx context.Context, req *productdto.BulkVariantPriceReq) error {
	if req == nil || strings.TrimSpace(req.ProductID) == "" || len(req.VariantIDs) == 0 {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, pid); serr != nil {
			return serr
		}
		for _, vid := range req.VariantIDs {
			vid = strings.TrimSpace(vid)
			if vid == "" {
				continue
			}
			if uerr := s.m.UpdateVariantPriceTx(ctx, tx, vid, req.Price, req.ComparePrice, req.ClearCompare); uerr != nil {
				return uerr
			}
		}
		return nil
	})
}
