package productservice

import (
	"cmp"
	"context"
	"fmt"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"math"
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
	if err := s.fillVariantAvailability(ctx, projectID, res.Variants); err != nil {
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
	container, cerr := resolveContainerSKU(p, existing, "")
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

			code := normalizeVariantSKU(row.SKUCode)
			if code == "" {
				return nil, productenums.Err(productenums.ErrVariantSKUEmpty)
			}
			changed := false
			before := variantChangeSnapshot(v, nil)
			if code != v.SKUCode {
				if id, taken := owner[code]; taken && id != v.ID {
					return nil, variantListRejected(v.ID, code, productenums.ErrSkuTaken)
				}
				if old := strings.TrimSpace(v.SKUCode); old != "" {
					delete(owner, old)
				}
				owner[code] = v.ID
				v.SKUCode = code
				changed = true
			}
			if row.Price != nil && *row.Price >= 0 && *row.Price != v.Price {
				v.Price = *row.Price
				changed = true
			}
			if row.ClearCompare && v.ComparePrice != nil {
				v.ComparePrice = nil
				changed = true
			} else if row.ComparePrice != nil && *row.ComparePrice >= 0 {
				if v.ComparePrice == nil || *v.ComparePrice != *row.ComparePrice {
					cp := *row.ComparePrice
					v.ComparePrice = &cp
					changed = true
				}
			}
			if row.Enabled != nil && *row.Enabled != v.Enabled {
				v.Enabled = *row.Enabled
				changed = true
			}
			if !changed {
				continue
			}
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
		})
		if verr != nil {
			return nil, verr
		}
		v.SKUCode = code
		v.Sort = i
		if row.Price != nil && *row.Price >= 0 {
			v.Price = *row.Price
		}
		if row.ClearCompare {
			v.ComparePrice = nil
		} else if row.ComparePrice != nil && *row.ComparePrice >= 0 {
			cp := *row.ComparePrice
			v.ComparePrice = &cp
		}
		if row.Enabled != nil {
			v.Enabled = *row.Enabled
		}
		owner[code] = v.ID
		created = append(created, v)
		changes = append(changes, variantChangeInput(p.ProjectID, v, masterdataenums.ActionCreate,
			masterdataenums.OriginVariantGenerate, req.OperatorID, nil, variantChangeSnapshot(v, nil)))
		res.Created++
	}

	type pendingDelete struct {
		v      *productmodel.VariantEntity
		before masterdatacontract.FieldSnapshot
	}
	var deletions []pendingDelete
	removedIDs := []string{}
	for _, v := range existing {
		if !kept[v.ID] {
			removedIDs = append(removedIDs, v.ID)
		}
	}
	facts, err := s.variantDeletionFactsTx(ctx, tx, p.ProjectID, removedIDs, nil)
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
		if moved[v.ID] {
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
	if len(variants) == 0 || s.invSvc == nil {
		return &inventorycontract.VariantDeletionFacts{}, nil
	}
	return s.invSvc.VariantDeletionFactsTx(ctx, tx, projectID, variants, stocks)
}

func (s *Service) variantDeleteBlockReason(ctx context.Context, projectID string, v *productmodel.VariantEntity) (reason, detail string, err error) {
	if v == nil {
		return "", "", nil
	}
	if s.invSvc != nil {
		// 阶段 D：变体不再直连库存行（只存 SKU 构成）；只有该变体名下的库存流水才阻止删除。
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

var _ productcontract.VariantSnapshotPort = (*Service)(nil)

func (s *Service) VariantSnapshots(ctx context.Context, variantIDs []string, projectID string) (list []*productcontract.VariantSnapshot, err error) {
	ids := utils.MergeTrimmed("", variantIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	variants, err := s.m.ListVariantsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	if len(variants) == 0 {
		return nil, nil
	}

	productIDs := make([]string, 0, len(variants))
	seen := make(map[string]bool, len(variants))
	for _, v := range variants {
		if !seen[v.ProductID] {
			seen[v.ProductID] = true
			productIDs = append(productIDs, v.ProductID)
		}
	}

	products, err := s.m.ListNameFactsByIDs(ctx, productIDs, projectID)
	if err != nil {
		return nil, err
	}
	nameOf := make(map[string]string, len(products))
	projectOf := make(map[string]string, len(products))
	published := make(map[string]bool, len(products))
	for _, p := range products {
		nameOf[p.ID] = p.Name
		projectOf[p.ID] = p.ProjectID
		published[p.ID] = p.Status == productenums.StatusPublished
	}
	facts := s.productSnapshotFacts(ctx, projectID, productIDs)

	refs := make([]inventorycontract.VariantWarehouseCostRef, 0, len(variants))
	for _, v := range variants {
		refs = append(refs, inventorycontract.VariantWarehouseCostRef{VariantID: v.ID})
	}
	costs := s.variantWarehouseCosts(ctx, projectID, refs)

	list = make([]*productcontract.VariantSnapshot, 0, len(variants))
	for _, v := range variants {

		ownerProject := projectOf[v.ProductID]
		if ownerProject == "" {
			continue
		}
		f := facts[v.ProductID]
		snapshot := &productcontract.VariantSnapshot{
			VariantID:    v.ID,
			ProductID:    v.ProductID,
			ProjectID:    ownerProject,
			ProductName:  nameOf[v.ProductID],
			VariantLabel: variantOptionLabel(v.OptionValues),
			SKU:          v.SKUCode,
			Price:        yuanToCents(v.Price),
			CostPrice:    costOf(costs, v.ID),
			Enabled:      v.Enabled,
			Published:    published[v.ProductID],
		}
		if f != nil {
			snapshot.ProductType = f.ProductType
			snapshot.ImageURL = f.DefaultImage
			snapshot.IsBundle = f.ProductType == "bundle"
			snapshot.BrandSnapshot = f.BrandSnapshot
			snapshot.CategorySnapshot = f.CategorySnapshot
		}
		snapshot.SKULines = snapshotLines(v)
		snapshot.OptionValues = optionValueMap(v.OptionValues)
		list = append(list, snapshot)
	}
	return list, nil
}

// optionValueMap 把冻结的 option_values（属性 key → 属性值 key）解成 map，供概览按属性聚合。
// 解不出内容时返回 nil，调用方据此跳过没有选项值的变体。
func optionValueMap(raw json.RawMessage) map[string]string {
	pairs := decodeOptionPairs(raw)
	if len(pairs) == 0 {
		return nil
	}
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		if strings.TrimSpace(p.Key) == "" || strings.TrimSpace(p.Value) == "" {
			continue
		}
		out[p.Key] = p.Value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func variantOptionLabel(raw json.RawMessage) string {
	pairs := decodeOptionPairs(raw)
	if len(pairs) == 0 {
		return ""
	}
	vals := make([]string, 0, len(pairs))
	for _, p := range pairs {
		if strings.TrimSpace(p.Value) != "" {
			vals = append(vals, p.Value)
		}
	}
	return strings.Join(vals, " / ")
}

func yuanToCents(yuan float64) int64 {
	return int64(math.Round(yuan * 100))
}

func costOf(costs map[string]int64, variantID string) *int64 {
	cents, ok := costs[variantID]
	if !ok {
		return nil
	}
	value := cents
	return &value
}

func (s *Service) variantWarehouseCosts(ctx context.Context, projectID string, refs []inventorycontract.VariantWarehouseCostRef) map[string]int64 {
	out := make(map[string]int64, len(refs))
	if len(refs) == 0 {
		return out
	}
	if s.invSvc == nil {

		return out
	}
	costs, err := s.invSvc.ResolveVariantWarehouseCosts(ctx, projectID, refs)
	if err != nil {
		return out
	}
	for _, c := range costs {
		if c.CostPrice == nil {
			continue
		}
		out[c.VariantID] = yuanToCents(*c.CostPrice)
	}
	return out
}

var _ productcontract.VariantAvailabilityLookupPort = (*Service)(nil)

const VariantAvailabilityLookupMaxIDs = 100

func (s *Service) VariantAvailabilities(ctx context.Context, projectID string, variantIDs []string) (out map[string]int, err error) {
	out = map[string]int{}
	ids := normalizeVariantIDs(variantIDs)
	if len(ids) == 0 {
		return out, nil
	}
	if s.availability == nil {
		return out, nil
	}

	pid := strings.TrimSpace(projectID)
	if pid == "" || !isUUID(pid) {
		return out, nil
	}

	avail, aerr := s.availability.AvailableQuantities(ctx, pid, ids)
	if aerr != nil {
		return nil, aerr
	}
	for id, n := range avail {
		if n < 0 {
			n = 0
		}
		out[id] = n
	}
	return out, nil
}

func normalizeVariantIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || !isUUID(id) {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) >= VariantAvailabilityLookupMaxIDs {
			break
		}
	}
	return out
}

func (s *Service) VariantSnapshotsInWarehouse(ctx context.Context, refs []productcontract.VariantWarehouseRef,
	projectID string) (list []*productcontract.VariantSnapshot, err error) {
	variantIDs := make([]string, 0, len(refs))
	warehouseOf := make(map[string]string, len(refs))
	for _, r := range refs {
		v := strings.TrimSpace(r.VariantID)
		if v == "" {
			continue
		}
		variantIDs = append(variantIDs, v)

		warehouseOf[v] = strings.TrimSpace(r.WarehouseID)
	}
	ids := utils.MergeTrimmed("", variantIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	variants, err := s.m.ListVariantsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	if len(variants) == 0 {
		return nil, nil
	}
	productIDs := make([]string, 0, len(variants))
	seen := make(map[string]bool, len(variants))
	for _, v := range variants {
		if !seen[v.ProductID] {
			seen[v.ProductID] = true
			productIDs = append(productIDs, v.ProductID)
		}
	}
	products, err := s.m.ListNameFactsByIDs(ctx, productIDs, projectID)
	if err != nil {
		return nil, err
	}
	nameOf := make(map[string]string, len(products))
	projectOf := make(map[string]string, len(products))
	published := make(map[string]bool, len(products))
	for _, p := range products {
		nameOf[p.ID] = p.Name
		projectOf[p.ID] = p.ProjectID
		published[p.ID] = p.Status == productenums.StatusPublished
	}
	facts := s.productSnapshotFacts(ctx, projectID, productIDs)

	costRefs := make([]inventorycontract.VariantWarehouseCostRef, 0, len(variants))
	for _, v := range variants {
		costRefs = append(costRefs, inventorycontract.VariantWarehouseCostRef{
			VariantID: v.ID, WarehouseID: warehouseOf[v.ID],
		})
	}
	costByKey := make(map[string]int64, len(costRefs))
	if s.invSvc != nil {
		if costs, cerr := s.invSvc.ResolveVariantWarehouseCosts(ctx, projectID, costRefs); cerr == nil {
			for _, c := range costs {
				if c.CostPrice == nil {
					continue
				}

				costByKey[c.VariantID+"|"+c.WarehouseID] = yuanToCents(*c.CostPrice)
			}
		}

	}
	list = make([]*productcontract.VariantSnapshot, 0, len(variants))
	for _, v := range variants {
		ownerProject := projectOf[v.ProductID]
		if ownerProject == "" {
			continue
		}
		costKey := v.ID + "|" + warehouseOf[v.ID]
		snapshot := &productcontract.VariantSnapshot{
			VariantID:    v.ID,
			ProductID:    v.ProductID,
			ProjectID:    ownerProject,
			ProductName:  nameOf[v.ProductID],
			VariantLabel: variantOptionLabel(v.OptionValues),
			SKU:          v.SKUCode,
			Price:        yuanToCents(v.Price),
			CostPrice:    costOf(costByKey, costKey),
			Enabled:      v.Enabled,
			Published:    published[v.ProductID],
		}
		if f := facts[v.ProductID]; f != nil {
			snapshot.ProductType = f.ProductType
			snapshot.ImageURL = f.DefaultImage
			snapshot.IsBundle = f.ProductType == "bundle"
			snapshot.BrandSnapshot = f.BrandSnapshot
			snapshot.CategorySnapshot = f.CategorySnapshot
		}
		snapshot.SKULines = snapshotLines(v)
		list = append(list, snapshot)
	}
	return list, nil
}

var _ productcontract.VariantSnapshotByWarehousePort = (*Service)(nil)

// productSnapshotFacts 取商品快照事实（类型/主图/分类/品牌名），并解析分类名称。
func (s *Service) productSnapshotFacts(ctx context.Context, projectID string, productIDs []string) map[string]*productSnapshotFact {
	out := make(map[string]*productSnapshotFact, len(productIDs))
	rows, err := s.m.ListProductSnapshotFacts(ctx, projectID, productIDs)
	if err != nil {
		return out
	}
	categoryNames := map[string]string{}
	categoryIDs := make([]string, 0)
	for _, r := range rows {
		out[r.ID] = &productSnapshotFact{
			ProductType: r.ProductType, DefaultImage: r.DefaultImage,
			CategoryIDs: decodeStrings(r.CategoryIDs), BrandID: ptrOrEmpty(r.BrandID),
		}
		categoryIDs = append(categoryIDs, out[r.ID].CategoryIDs...)
	}
	if len(categoryIDs) > 0 {
		if names, nerr := s.m.CategoryNamesByIDs(ctx, projectID, categoryIDs); nerr == nil {
			categoryNames = names
		}
	}
	brandIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.BrandID != nil && *r.BrandID != "" {
			brandIDs = append(brandIDs, *r.BrandID)
		}
	}
	brandNames := map[string]string{}
	if len(brandIDs) > 0 {
		if names, berr := s.m.BrandNamesByIDs(ctx, projectID, brandIDs); berr == nil {
			brandNames = names
		}
	}
	for _, f := range out {
		names := make([]string, 0, len(f.CategoryIDs))
		for _, cid := range f.CategoryIDs {
			if n := categoryNames[cid]; n != "" {
				names = append(names, n)
			}
		}
		f.BrandSnapshot = brandNames[f.BrandID]
		if b, jerr := json.Marshal(names); jerr == nil {
			f.CategorySnapshot = b
		} else {
			f.CategorySnapshot = json.RawMessage("[]")
		}
	}
	return out
}

type productSnapshotFact struct {
	ProductType      string
	DefaultImage     string
	CategoryIDs      []string
	BrandID          string
	CategorySnapshot json.RawMessage
	BrandSnapshot    string
}

func ptrOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func snapshotLines(v *productmodel.VariantEntity) []productcontract.SKUVariantLine {
	var out []productcontract.SKUVariantLine
	lines := productmodel.DecodeSKULines(v.SKULines)
	for _, l := range lines {
		out = append(out, productcontract.SKUVariantLine{SKUCode: l.SKUCode, Qty: l.Qty})
	}
	if len(out) == 0 && v.SKUCode != "" {
		out = []productcontract.SKUVariantLine{{SKUCode: v.SKUCode, Qty: 1}}
	}
	return out
}

// CheckoutSnapshotsTx 仅返回指定工程内仍在售的商品规格，不读取价格以外的成本和展示数据。
func (s *Service) CheckoutSnapshotsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (map[string]*productcontract.VariantSnapshot, error) {
	rows, err := s.m.CheckoutVariantsTx(ctx, tx, projectID, productenums.StatusPublished, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*productcontract.VariantSnapshot, len(rows))
	for i := range rows {
		v := &rows[i]
		out[v.ID] = &productcontract.VariantSnapshot{VariantID: v.ID, ProductID: v.ProductID, SKU: v.SKUCode, Price: yuanToCents(v.Price), SKULines: snapshotLines(v)}
	}
	return out, nil
}
