package productservice

import (
	"cmp"
	"context"
	"fmt"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
	"slices"
	"strings"
	"time"
)

func (s *Service) SaveVariantList(ctx context.Context, req *productdto.SaveVariantListReq) (res *productdto.SaveVariantListResp, err error) {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.productWriteScopeTx(ctx, tx, projectID); err != nil {
			return err
		}
		var saveErr error
		res, saveErr = s.saveVariantListTx(ctx, tx, projectID, req)
		if saveErr != nil {
			return saveErr
		}
		_, saveErr = s.recalcAutoTagsTx(ctx, tx, projectID)
		return saveErr
	})
	if err != nil {
		return nil, err
	}
	if err := s.fillVariantListStocks(ctx, projectID, res.Variants); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) saveVariantListTx(ctx context.Context, tx *gorm.DB, projectID string, req *productdto.SaveVariantListReq) (res *productdto.SaveVariantListResp, err error) {
	p, gerr := s.m.GetForUpdateTx(ctx, tx, req.ProductID, projectID)
	if gerr != nil {
		return nil, mapNotFound(gerr)
	}
	attrs, aerr := s.m.ListAttributesByIDsForShareTx(ctx, tx, decodeStrings(p.AttributeIDs), projectID)
	if aerr != nil {
		return nil, aerr
	}
	existing, lerr := s.m.ListVariantsForUpdateTx(ctx, tx, p.ID)
	if lerr != nil {
		return nil, lerr
	}
	ref, werr := s.resolveWarehouseRef(ctx, p.ProjectID, req.WarehouseID)
	if werr != nil {
		return nil, werr
	}
	container, cerr := resolveContainerSKU(p, existing, refCode(ref))
	if cerr != nil {
		return nil, cerr
	}
	groupOrder := attributeGroupOrder(p, attrs)
	allowed := variationValueIndex(attrs)

	byID := make(map[string]*productmodel.VariantEntity, len(existing))

	owner := make(map[string]string, len(existing))
	for _, v := range existing {
		byID[v.ID] = v
		if code := strings.TrimSpace(v.SKUCode); code != "" {
			owner[code] = v.ID
		}
	}
	now := time.Now().UTC()
	res = &productdto.SaveVariantListResp{ProductID: p.ID}
	kept := make(map[string]bool, len(req.Rows))
	seenKeys := make(map[string]bool, len(req.Rows))
	var updated, created []*productmodel.VariantEntity
	changes := make([]*masterdatacontract.ChangeInput, 0, len(req.Rows))

	stockRows := make(map[string][]productdto.VariantStockRowResp, len(req.Rows))
	for i, row := range req.Rows {
		if vid := strings.TrimSpace(row.VariantID); vid != "" {
			v := byID[vid]
			if v == nil {

				return nil, variantListRejected(vid, row.SKUCode, productenums.VariantSkipVariantMissing)
			}
			key := optionKey(decodeOptionPairs(v.OptionValues))
			if seenKeys[key] {
				return nil, variantListRejected(v.ID, v.SKUCode, productenums.ErrVariantListDuplicated)
			}
			seenKeys[key] = true
			kept[v.ID] = true

			stockRows[v.ID] = row.Stocks
			code := normalizeVariantSKU(row.SKUCode)
			if code == "" {
				return nil, productenums.Err(productenums.ErrVariantSKUEmpty)
			}
			if code == v.SKUCode {

				continue
			}
			if id, taken := owner[code]; taken && id != v.ID {
				return nil, variantListRejected(v.ID, code, productenums.ErrSkuTaken)
			}
			if old := strings.TrimSpace(v.SKUCode); old != "" {
				delete(owner, old)
			}
			owner[code] = v.ID
			before := variantChangeSnapshot(v, nil)
			v.SKUCode = code
			v.UpdatedAt = now
			updated = append(updated, v)
			changes = append(changes, variantChangeInput(p.ProjectID, v, masterdataenums.ActionUpdate,
				masterdataenums.OriginVariantGenerate, req.OperatorID, before, variantChangeSnapshot(v, nil)))
			res.Updated++
			continue
		}
		pairs, perr := normalizeListOptionPairs(row.OptionValues, allowed, groupOrder)
		if perr != nil {
			return nil, perr
		}
		raw := encodeOptionPairs(pairs)
		key := optionKey(pairs)
		if seenKeys[key] {
			return nil, variantListRejected(fmt.Sprintf("row:%d", i+1), row.SKUCode, productenums.ErrVariantListDuplicated)
		}
		seenKeys[key] = true
		code := normalizeVariantSKU(row.SKUCode)
		if code == "" {

			code = variantSKUCode(container, raw, groupOrder)
		}
		if strings.TrimSpace(code) == "" {
			return nil, productenums.Err(productenums.ErrVariantSKUEmpty)
		}
		if _, taken := owner[code]; taken {
			return nil, variantListRejected(fmt.Sprintf("row:%d", i+1), code, productenums.ErrSkuTaken)
		}
		v, verr := s.newVariantFromDefaults(ctx, p, &productdto.CreateVariantReq{
			ProductID: p.ID, OptionValues: raw,
		}, refCode(ref), nil)
		if verr != nil {
			return nil, verr
		}
		v.SKUCode = code
		v.Sort = i
		owner[code] = v.ID
		if len(row.Stocks) > 0 {
			stockRows[v.ID] = row.Stocks
		}
		created = append(created, v)
		changes = append(changes, variantChangeInput(p.ProjectID, v, masterdataenums.ActionCreate,
			masterdataenums.OriginVariantGenerate, req.OperatorID, nil, variantChangeSnapshot(v, ref)))
		res.Created++
	}

	pruneStocks := make(map[string]bool, len(kept))
	for id := range kept {
		pruneStocks[id] = true
	}
	stockPlan, sperr := planVariantStockApply(stockRows, pruneStocks)
	if sperr != nil {
		return nil, sperr
	}

	type pendingDelete struct {
		v      *productmodel.VariantEntity
		before masterdatacontract.FieldSnapshot
	}
	var deletions []pendingDelete
	removedIDs, stockIDs := []string{}, []string{}
	for _, v := range existing {
		if !kept[v.ID] {
			removedIDs = append(removedIDs, v.ID)
			stockIDs = append(stockIDs, stockIDsOfRefs(productmodel.DecodeWarehouseSKUs(v.WarehouseSKUs))...)
		}
	}
	facts, err := s.variantDeletionFactsTx(ctx, tx, p.ProjectID, removedIDs, stockIDs)
	if err != nil {
		return nil, err
	}
	stocked := map[string]bool{}
	for _, fact := range facts.Stocks {
		if fact.Quantity != 0 {
			stocked[fact.StockID] = true
		}
	}
	moved := map[string]bool{}
	for _, id := range facts.MovementVariantIDs {
		moved[id] = true
	}
	blocked := []facing.BlockedItem{}
	for _, v := range existing {
		if kept[v.ID] {
			continue
		}
		reason := ""
		for _, ref := range productmodel.DecodeWarehouseSKUs(v.WarehouseSKUs) {
			if stocked[ref.StockID] {
				reason = productenums.VariantSkipHasStock
				break
			}
		}
		if reason == "" && moved[v.ID] {
			reason = productenums.VariantSkipHasMovement
		}
		if reason != "" {
			blocked = append(blocked, facing.BlockedItem{ID: v.ID, Name: v.SKUCode, ReasonKey: reason, Fallback: productenums.VariantSkipFallback(reason)})
			continue
		}
		deletions = append(deletions, pendingDelete{v: v, before: variantChangeSnapshot(v, nil)})
	}
	if len(blocked) > 0 {
		return nil, bulkRejected(blocked)
	}

	if err = func() error {
		if serr := s.productWriteScopeTx(ctx, tx, p.ProjectID); serr != nil {
			return serr
		}
		if xerr := s.m.SaveVariantsTx(tx, updated, created); xerr != nil {
			return xerr
		}
		for _, v := range created {
			if xerr := s.ensureVariantStockTx(ctx, tx, ref, v, v.SKUCode, nil); xerr != nil {
				return xerr
			}
		}

		for _, step := range stockPlan {
			if xerr := s.applyVariantStockRowsTx(ctx, tx, p.ProjectID, p.ID, step); xerr != nil {
				return xerr
			}
		}
		for _, item := range deletions {
			if xerr := s.m.DeleteVariantTx(ctx, tx, item.v.ID); xerr != nil {
				return xerr
			}
			changes = append(changes, variantChangeInput(p.ProjectID, item.v, masterdataenums.ActionDelete,
				masterdataenums.OriginVariantGenerate, req.OperatorID, item.before, nil))
			res.Deleted++
		}
		if err := s.enqueueProductInvalidationTx(ctx, tx, p.ProjectID, p.ID); err != nil {
			return err
		}
		return s.recordChangesTx(ctx, tx, changes...)
	}(); err != nil {
		return nil, err
	}
	after, rerr := s.m.ListVariantsForUpdateTx(ctx, tx, p.ID)
	if rerr != nil {
		return nil, rerr
	}
	for _, v := range after {
		res.Variants = append(res.Variants, toVariantResp(v))
	}
	return res, nil
}

func variantListRejected(id, sku, reason string) error {
	return bulkRejected([]facing.BlockedItem{{
		ID: id, Name: sku, ReasonKey: reason, Fallback: productenums.VariantSkipFallback(reason),
	}})
}

func (s *Service) variantDeletionFactsTx(ctx context.Context, tx *gorm.DB, projectID string, variants, stocks []string) (*inventorycontract.VariantDeletionFacts, error) {
	if len(variants) == 0 {
		return &inventorycontract.VariantDeletionFacts{}, nil
	}
	if s.inv != nil {
		return s.inv.VariantDeletionFactsTx(ctx, tx, projectID, variants, stocks)
	}
	if s.invSvc != nil {
		return s.invSvc.VariantDeletionFactsTx(ctx, tx, projectID, variants, stocks)
	}
	return &inventorycontract.VariantDeletionFacts{}, nil
}

func stockIDsOfRefs(refs []productmodel.WarehouseSKURef) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		if r.StockID != "" {
			out = append(out, r.StockID)
		}
	}
	return out
}

func (s *Service) variantDeleteBlockReason(ctx context.Context, projectID string, v *productmodel.VariantEntity) (reason, detail string, err error) {
	if v == nil {
		return "", "", nil
	}
	if s.inv != nil {

		stockIDs := stockIDsOfRefs(productmodel.DecodeWarehouseSKUs(v.WarehouseSKUs))
		if len(stockIDs) > 0 {
			facts, cerr := s.inv.StockFactsByStockIDs(ctx, projectID, stockIDs)
			if cerr != nil {
				return "", "", cerr
			}
			for _, f := range facts {
				if f != nil && f.Quantity != 0 {
					return productenums.VariantSkipHasStock, "", nil
				}
			}
		}
	}

	if s.invSvc != nil {
		moved, merr := s.invSvc.VariantHasStockMovement(ctx, projectID, v.ID)
		if merr != nil {
			return "", "", merr
		}
		if moved {
			return productenums.VariantSkipHasMovement, "", nil
		}
	}
	return "", "", nil
}

func resolveContainerSKU(p *productmodel.ProductEntity, existing []*productmodel.VariantEntity, warehouseCode string) (string, error) {
	if p == nil {
		return "", productenums.Err(productenums.ErrInvalidParam)
	}
	if container := strings.TrimSpace(p.SKUCode); container != "" {
		return container, nil
	}
	if container := containerSKUOfVariants(existing); container != "" {
		return container, nil
	}

	return buildProductContainerSKU(containerSKUInput{
		Slug: p.Slug, WarehouseCode: warehouseCode,
	})
}

func normalizeVariantSKU(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	parts := strings.Split(s, skuSeparator)
	for i, part := range parts {
		if strings.TrimSpace(part) == "" {
			return ""
		}
		parts[i] = skuSegment(part)
	}
	return strings.Join(parts, skuSeparator)
}

func normalizeListOptionPairs(raw json.RawMessage, allowed map[string]map[string]bool, groupOrder map[string]int) ([]optionPair, error) {
	pairs := decodeOptionPairs(raw)
	if len(pairs) == 0 {
		return nil, productenums.Err(productenums.ErrVariantOptionsInvalid)
	}
	for _, p := range pairs {
		values, ok := allowed[p.Key]
		if !ok {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationAttributeInvalid),
				i18n.ErrorDetail(productenums.DetailVariationAttributeNotInProduct, "attribute", p.Key))
		}
		if !values[p.Value] {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationValueInvalid),
				i18n.ErrorDetail(productenums.DetailVariationValueNotEnabled, "attribute", p.Key, "value", p.Value))
		}
	}
	return sortedOptionPairs(pairs, groupOrder), nil
}

func variationValueIndex(attrs []*productmodel.ProductAttributeEntity) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(attrs))
	for _, a := range attrs {
		if a == nil || !a.IsVariation {
			continue
		}
		set := map[string]bool{}
		for _, v := range enabledAttributeValues(a) {
			set[attributeValueCode(v)] = true
		}
		if len(set) > 0 {
			out[a.Key] = set
		}
	}
	return out
}

func sortedOptionPairs(pairs []optionPair, groupOrder map[string]int) []optionPair {
	sorted := make([]optionPair, len(pairs))
	copy(sorted, pairs)
	fallback := len(groupOrder) + 1
	slices.SortStableFunc(sorted, func(a, b optionPair) int {
		ra, aok := groupOrder[a.Key]
		if !aok {
			ra = fallback
		}
		rb, bok := groupOrder[b.Key]
		if !bok {
			rb = fallback
		}
		return cmp.Or(cmp.Compare(ra, rb), cmp.Compare(a.Key, b.Key))
	})
	return sorted
}
