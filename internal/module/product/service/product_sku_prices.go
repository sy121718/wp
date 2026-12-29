package productservice

import (
	"context"
	"github.com/google/uuid"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
	"gorm.io/gorm"
	"strings"
	"time"
)

type skuPrice struct{ old, next int64 }

func priceRows(req *productdto.PricingApplyReq) (map[string]skuPrice, error) {
	invalid := productenums.Err(productenums.ErrInvalidParam)
	if req == nil || req.ProjectID == "" || len(req.Prices) == 0 || len(req.Prices) > 100 || req.RuleType != "" || req.Scope != "" || req.TargetID != "" || len(req.RuleParams) > 0 || req.Rounding != "" || req.Keyword != "" || req.Status != "" || req.CategoryID != "" || req.BrandID != "" || req.TagID != "" {
		return nil, invalid
	}
	out := make(map[string]skuPrice, len(req.Prices))
	for _, row := range req.Prices {
		old, a := money.ParseYuanToCents(row.Expected)
		next, b := money.ParseYuanToCents(row.Price)
		if _, dup := out[row.SKU]; dup || row.SKU == "" || strings.TrimSpace(row.SKU) != row.SKU || !a || !b || next > int64(productdto.PriceMax*100) || old > int64(productdto.PriceMax*100) {
			return nil, invalid
		}
		out[row.SKU] = skuPrice{old, next}
	}
	return out, nil
}

// PriceBySKU 只接受默认价与唯一变体价一致的明确 SKU。预演和执行都在锁内重读旧价。
func (s *Service) PriceBySKU(ctx context.Context, req *productdto.PricingApplyReq, preview bool) (*productdto.SKUPriceResp, error) {
	prices, err := priceRows(req)
	if err != nil {
		return nil, err
	}
	project, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	skus := make([]string, 0, len(prices))
	for _, row := range req.Prices {
		skus = append(skus, row.SKU)
	}
	result := &productdto.SKUPriceResp{Prices: req.Prices}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.productWriteScopeTx(ctx, tx, project); err != nil {
			return err
		}
		if err := s.m.LockPricingTagsTx(ctx, tx, project, productenums.TagKindRule); err != nil {
			return err
		}
		products, err := s.m.LockPriceProductsTx(ctx, tx, project, skus)
		if err != nil {
			return err
		}
		if len(products) != len(skus) {
			return productenums.Err(productenums.ErrPricingTargetNotFound)
		}
		ids := make([]string, 0, len(products))
		for _, p := range products {
			ids = append(ids, p.ID)
		}
		variants, err := s.m.ListVariantsByProductIDsForUpdateTx(ctx, tx, ids)
		if err != nil {
			return err
		}
		conflict := productenums.Err(productenums.ErrPricingTargetChanged)
		byProduct := map[string]*productmodel.VariantEntity{}
		for _, v := range variants {
			if byProduct[v.ProductID] != nil {
				return conflict
			}
			byProduct[v.ProductID] = v
		}
		now := time.Now().UTC()
		var items []*productmodel.PriceAdjustmentItemEntity
		var adjustments []*productmodel.PriceAdjustmentEntity
		var changes []*masterdatacontract.ChangeInput
		var targets []invalidationTarget
		edits := productEdits{}
		for _, p := range products {
			v := byProduct[p.ID]
			row, ok := prices[p.SKUCode]
			if !ok || p.DefaultPrice == nil || v == nil || v.SKUCode != p.SKUCode || pricingCentsOf(*p.DefaultPrice) != row.old || pricingCentsOf(v.Price) != row.old {
				return conflict
			}
			delete(prices, p.SKUCode)
			if row.old == row.next {
				continue
			}
			result.Changed++
			if preview {
				continue
			}
			before, prior := productChangeSnapshot(p), variantChangeSnapshot(v, nil)
			next := float64(row.next) / 100
			adjID := uuid.NewString()
			params := json.RawMessage(`{"amount":` + money.FormatCentsFixed(row.next) + "}")
			adjustments = append(adjustments, &productmodel.PriceAdjustmentEntity{ID: adjID, ProjectID: project, RuleType: productenums.PricingRuleFixedPrice, RuleParams: params, Rounding: productenums.PricingRoundingNone, Scope: productenums.PricingScopeProduct, TargetID: &p.ID, Filter: json.RawMessage("{}"), VariantCount: 1, ChangedCount: 1, Note: req.Note, OperatorID: req.OperatorID, CreatedAt: now})
			items = append(items, &productmodel.PriceAdjustmentItemEntity{ID: uuid.NewString(), AdjustmentID: adjID, ProductID: p.ID, VariantID: v.ID, SKUCode: v.SKUCode, OldPrice: v.Price, NewPrice: next, CreatedAt: now})
			priorProduct := *p
			p.DefaultPrice = &next
			if err := edits.add(ctx, &priorProduct, p, "batch"); err != nil {
				return err
			}
			v.Price = next
			changes = append(changes, productChangeInput(p, masterdataenums.ActionUpdate, masterdataenums.OriginPricing, req.OperatorID, before, productChangeSnapshot(p)), variantChangeInput(project, v, masterdataenums.ActionUpdate, masterdataenums.OriginPricing, req.OperatorID, prior, variantChangeSnapshot(v, nil)))
			targets = append(targets, productInvalidationTarget(p.ID))
		}
		if preview || len(items) == 0 {
			return nil
		}
		if err := s.m.UpdateSKUPricesTx(ctx, tx, project, items, now); err != nil {
			return err
		}
		if err := s.m.AppendEditsTx(ctx, tx, project, edits); err != nil {
			return err
		}
		if err := s.m.CreatePriceHistoryBatchTx(ctx, tx, adjustments, items); err != nil {
			return err
		}
		if err := s.enqueueInvalidationTx(ctx, tx, project, targets...); err != nil {
			return err
		}
		if err := s.recordChangesTx(ctx, tx, changes...); err != nil {
			return err
		}
		_, err = s.recalcAutoTagsTx(ctx, tx, project)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
