package productservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
	"strings"
	"time"
)

const maxSKUProbe = 500

const (
	VariantSKUSuffix = "_V"

	skuSeparator = "_"
)

func (s *Service) CreateVariant(ctx context.Context, req *productdto.CreateVariantReq) (res *productdto.VariantResp, err error) {
	if req == nil || req.ProductID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	p, err := s.m.Get(ctx, req.ProductID, projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}

	v, verr := s.newVariantFromDefaults(ctx, p, req)
	if verr != nil {
		return nil, verr
	}
	if taken, serr := s.m.SKUExists(ctx, p.ID, v.SKUCode, ""); serr != nil {
		return nil, serr
	} else if taken {
		return nil, productenums.Err(productenums.ErrSkuTaken)
	}

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, p.ProjectID); serr != nil {
			return serr
		}
		if cerr := s.m.CreateVariantTx(ctx, tx, v); cerr != nil {
			return cerr
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, p.ProjectID, p.ID); xerr != nil {
			return xerr
		}

		if err := s.recordChangesTx(ctx, tx, variantChangeInput(p.ProjectID, v, masterdataenums.ActionCreate,
			masterdataenums.OriginVariant, req.OperatorID, nil, variantChangeSnapshot(v, nil))); err != nil {
			return err
		}
		_, err := s.recalcAutoTagsTx(ctx, tx, p.ProjectID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return toVariantResp(v), nil
}

// 快捷编辑只更新提交的字段。库存管理开关决定 SKU 构成和上限的变更范围。
func quickVariantChanges(f *productdto.VariantQuickEditFormReq, operatorID string) *productdto.UpdateVariantReq {
	req := &productdto.UpdateVariantReq{
		SingleSKUOnly: true,
		OperatorID:    operatorID,
		ID:            strings.TrimSpace(f.ID),
		ProjectID:     strings.TrimSpace(f.ProjectID),
	}
	if code := strings.TrimSpace(f.SKUCode); code != "" {
		req.SKUCode = &code
	}
	req.Price = f.Price
	req.ComparePrice = f.ComparePrice
	req.ClearCompare = f.ClearCompare
	if f.Image != nil {
		img := strings.TrimSpace(*f.Image)
		req.Image = &img
	}
	if raw := strings.TrimSpace(f.Enabled); raw == "1" || raw == "0" {
		en := raw == "1"
		req.Enabled = &en
	}
	switch strings.TrimSpace(f.ManageStock) {
	case "0":
		// 不管理库存（无上限）：清空仓库 SKU 绑定与可售上限。
		req.SKULines = []productdto.SKULineReq{}
		req.ClearStockLimit = true
	case "1":
		if sku := strings.TrimSpace(f.WarehouseSKU); sku != "" {
			qty := 1
			if f.SKUQty != nil {
				qty = *f.SKUQty
			}
			req.SKULines = []productdto.SKULineReq{{SKUCode: sku, Qty: qty}}
		} else {
			req.KeepComposite = true
		}
		// 仅当表单实际提交了 stockLimit 时才更新或清空，避免未包含该字段的编辑表单误清空上限。
		req.StockLimit = f.StockLimit
		req.ClearStockLimit = f.ClearStockLimit
	}
	return req
}

func (s *Service) QuickUpdateVariant(ctx context.Context, form *productdto.VariantQuickEditFormReq, operatorID string) error {
	if form == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	_, err := s.UpdateVariant(ctx, quickVariantChanges(form, operatorID))
	return err
}

func (s *Service) UpdateVariant(ctx context.Context, req *productdto.UpdateVariantReq) (res *productdto.VariantResp, err error) {
	if req == nil || req.ID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	v, err := s.m.GetVariantScoped(ctx, req.ID, projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}
	if req.SKUCode != nil {
		code := strings.TrimSpace(*req.SKUCode)
		if code == "" {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		if taken, serr := s.m.SKUExists(ctx, v.ProductID, code, v.ID); serr != nil {
			return nil, serr
		} else if taken {
			return nil, productenums.Err(productenums.ErrSkuTaken)
		}
	}

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}

		if xerr := s.m.LockPricingTagsTx(ctx, tx, projectID, productenums.TagKindRule); xerr != nil {
			return xerr
		}
		if _, xerr := s.m.GetForUpdateTx(ctx, tx, v.ProductID, projectID); xerr != nil {
			return mapNotFound(xerr)
		}
		locked, lerr := s.m.GetVariantForUpdateTx(ctx, tx, v.ID, v.ProductID)
		if lerr != nil {
			return mapNotFound(lerr)
		}
		v = locked
		before := variantChangeSnapshot(v, nil)
		if req.SKUCode != nil {
			v.SKUCode = strings.TrimSpace(*req.SKUCode)
		}
		if req.Barcode != nil {
			v.Barcode = *req.Barcode
		}
		if req.Price != nil {
			v.Price = *req.Price
		}
		if req.ClearCompare {
			v.ComparePrice = nil
		} else if req.ComparePrice != nil {
			v.ComparePrice = req.ComparePrice
		}
		// 只有组合扣减无需选仓库 SKU。锁内重验，避免开启库存却没有实际绑定。
		if req.KeepComposite && len(productmodel.DecodeSKULines(v.SKULines)) < 2 {
			return productenums.Err(productenums.ErrInvalidParam)
		}
		if req.SKULines != nil {
			// 快捷表单只能编辑单 SKU。锁内再查，避免旧表单覆盖后来保存的组合。
			if req.SingleSKUOnly && len(productmodel.DecodeSKULines(v.SKULines)) > 1 {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			v.SKULines = encodeSKULinesReq(req.SKULines)
		}
		if req.ClearStockLimit {
			v.StockLimit = nil
		} else if req.StockLimit != nil {
			if *req.StockLimit < 0 {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			lines := productmodel.DecodeSKULines(v.SKULines)
			if len(lines) > 0 && s.invSvc != nil {
				codes := make([]string, 0, len(lines))
				for _, l := range lines {
					codes = append(codes, l.SKUCode)
				}
				facts, ferr := s.invSvc.AvailableBySKU(ctx, projectID, codes)
				if ferr != nil {
					return ferr
				}
				avail := map[string]int{}
				for _, f := range facts {
					if f != nil {
						avail[strings.ToUpper(f.SKUCode)] = f.Available
					}
				}
				if *req.StockLimit > variantAvailable(lines, avail) {
					return productenums.Err(productenums.ErrInvalidParam)
				}
			}
			limit := *req.StockLimit
			v.StockLimit = &limit
		}
		if req.Image != nil {
			v.Image = mediaURL(*req.Image)
		}
		if req.OptionValues != nil {
			v.OptionValues = req.OptionValues
		}
		if req.Enabled != nil {
			v.Enabled = *req.Enabled
		}
		if req.Sort != nil {
			v.Sort = *req.Sort
		}
		v.UpdatedAt = time.Now().UTC()
		if req.Enabled != nil && req.SKUCode == nil && req.Barcode == nil && req.Price == nil &&
			req.ComparePrice == nil && !req.ClearCompare && req.SKULines == nil && !req.ClearStockLimit &&
			req.StockLimit == nil && req.Image == nil && req.OptionValues == nil && req.Sort == nil {
			if err := s.m.UpdateVariantEnabledTx(ctx, tx, v.ProductID, v.ID, v.Enabled, v.UpdatedAt); err != nil {
				return mapNotFound(err)
			}
		} else if err := s.m.UpdateVariantTx(ctx, tx, v); err != nil {
			return err
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, projectID, v.ProductID); xerr != nil {
			return xerr
		}

		if xerr := s.recordChangesTx(ctx, tx, variantChangeInput(projectID, v, masterdataenums.ActionUpdate,
			masterdataenums.OriginVariant, req.OperatorID, before, variantChangeSnapshot(v, nil))); xerr != nil {
			return xerr
		}
		_, xerr := s.recalcAutoTagsTx(ctx, tx, projectID)
		return xerr
	})
	if err != nil {
		return nil, err
	}

	return toVariantResp(v), nil
}

func (s *Service) DeleteVariant(ctx context.Context, req *productdto.DeleteVariantReq) (err error) {
	if req == nil || req.ID == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, gerr := s.resolveProjectID(ctx, req.ProjectID)
	if gerr != nil {
		return gerr
	}
	v, gerr := s.m.GetVariantScoped(ctx, req.ID, projectID)
	if gerr != nil {
		return mapNotFound(gerr)
	}

	guardScope := projectID
	if reason, detail, rerr := s.variantDeleteBlockReason(ctx, guardScope, v); rerr != nil {
		return rerr
	} else if reason != "" {

		if reason == productenums.VariantSkipHasStock {
			return productenums.Err(productenums.ErrVariantHasStock)
		}
		if detail != "" {
			return fmt.Errorf("%w: %s", errors.New(reason), detail)
		}
		return errors.New(reason)
	}

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}
		if _, xerr := s.m.GetForUpdateTx(ctx, tx, v.ProductID, projectID); xerr != nil {
			return mapNotFound(xerr)
		}
		locked, xerr := s.m.GetVariantForUpdateTx(ctx, tx, v.ID, v.ProductID)
		if xerr != nil {
			return mapNotFound(xerr)
		}
		v = locked
		before := variantChangeSnapshot(v, nil)
		if err := s.guardVariantPricingHistoryTx(ctx, tx, v.ProductID, []string{v.ID}); err != nil {
			return err
		}
		if derr := s.m.DeleteVariantTx(ctx, tx, req.ID); derr != nil {
			return derr
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, projectID, v.ProductID); xerr != nil {
			return xerr
		}
		if err := s.recordChangesTx(ctx, tx, variantChangeInput(projectID, v, masterdataenums.ActionDelete,
			masterdataenums.OriginVariant, req.OperatorID, before, nil)); err != nil {
			return err
		}
		_, err := s.recalcAutoTagsTx(ctx, tx, projectID)
		return err
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) newVariantFromDefaults(ctx context.Context, p *productmodel.ProductEntity, req *productdto.CreateVariantReq) (v *productmodel.VariantEntity, err error) {
	now := time.Now().UTC()
	v = &productmodel.VariantEntity{
		ID: uuid.NewString(), ProductID: p.ID,
		Price:        defaultFloat(p.DefaultPrice, 0),
		ComparePrice: p.DefaultComparePrice,
		Image:        p.DefaultImage,
		OptionValues: json.RawMessage("{}"),
		Enabled:      true,
		Metadata:     json.RawMessage("{}"),
		SKULines:     json.RawMessage("[]"),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if req != nil {
		if req.Price != nil {
			v.Price = *req.Price
		}
		if req.ComparePrice != nil {
			v.ComparePrice = req.ComparePrice
		}
		if len(req.SKULines) > 0 {
			v.SKULines = encodeSKULinesReq(req.SKULines)
		}
		if req.Image != "" {
			v.Image = mediaURL(req.Image)
		}
		if len(req.OptionValues) > 0 {
			v.OptionValues = req.OptionValues
		}
		if req.Enabled != nil {
			v.Enabled = *req.Enabled
		}
		v.Sort = req.Sort
		v.Barcode = req.Barcode
	}

	if custom := strings.TrimSpace(skuOrEmpty(req)); custom != "" {
		v.SKUCode = custom
		if len(v.SKULines) == 0 || string(v.SKULines) == "[]" {
			v.SKULines = productmodel.EncodeSKULines([]productmodel.SKULine{{SKUCode: custom, Qty: 1}})
		}
		return v, nil
	}

	base := strings.TrimSpace(p.SKUCode)
	if base == "" {
		if base, err = buildProductContainerSKU(containerSKUInput{Slug: p.Slug}); err != nil {
			return nil, err
		}
	}

	if v.SKUCode, err = s.uniqueSKUCode(ctx, p.ID, base, nil); err != nil {
		return nil, err
	}
	if len(v.SKULines) == 0 || string(v.SKULines) == "[]" {
		v.SKULines = productmodel.EncodeSKULines([]productmodel.SKULine{{SKUCode: v.SKUCode, Qty: 1}})
	}
	return v, nil
}

func skuOrEmpty(req *productdto.CreateVariantReq) string {
	if req == nil {
		return ""
	}
	return req.SKUCode
}

func (s *Service) uniqueSKUCode(ctx context.Context, productID, base string, taken map[string]bool) (string, error) {
	for i := 0; i < maxSKUProbe; i++ {
		candidate := base
		if i > 0 {
			candidate = fmt.Sprintf("%s%s%03d", base, skuSeparator, i+1)
		}
		if taken[candidate] {
			continue
		}
		exists, qerr := s.m.SKUExists(ctx, productID, candidate, "")
		if qerr != nil {
			return "", qerr
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", productenums.Err(productenums.ErrSkuTaken)
}

type containerSKUInput struct {
	Slug string

	Custom string

	WarehouseCode string
}

func buildProductContainerSKU(in containerSKUInput) (string, error) {
	return buildContainerSKU(in.Slug, in.Custom, in.WarehouseCode)
}

func buildContainerSKU(slug, custom, warehouseCode string) (string, error) {
	code := strings.TrimSpace(custom)
	if code == "" {
		code = productCodeSegment(slug)
		if code == "" {
			return "", productenums.Err(productenums.ErrSkuContainerMissing)
		}
	}
	return attachWarehousePrefix(code, warehouseCode), nil
}

func attachWarehousePrefix(code, warehouseCode string) string {
	prefix := strings.ToUpper(strings.TrimSpace(warehouseCode))
	if prefix == "" {
		return code
	}
	if strings.HasPrefix(strings.ToUpper(code), prefix+skuSeparator) {
		return code
	}
	return prefix + skuSeparator + code
}

func stripWarehousePrefix(code, warehouseCode string) string {
	trimmed := strings.TrimSpace(code)
	prefix := strings.ToUpper(strings.TrimSpace(warehouseCode))
	if prefix == "" {
		return trimmed
	}

	if strings.HasPrefix(strings.ToUpper(trimmed), prefix+skuSeparator) {
		return trimmed[len(prefix)+len(skuSeparator):]
	}
	return trimmed
}

func StripWarehousePrefix(code, warehouseCode string) string {
	return stripWarehousePrefix(code, warehouseCode)
}

func productCodeSegment(slug string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(slug) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func defaultFloat(v *float64, fallback float64) float64 {
	if v == nil {
		return fallback
	}
	return *v
}

// encodeSKULinesReq 把请求的 SKU 构成转成实体 JSON（丢弃无效项）。
func encodeSKULinesReq(req []productdto.SKULineReq) json.RawMessage {
	lines := make([]productmodel.SKULine, 0, len(req))
	for _, l := range req {
		code := strings.TrimSpace(l.SKUCode)
		if code == "" || l.Qty < 1 {
			continue
		}
		lines = append(lines, productmodel.SKULine{SKUCode: code, Qty: l.Qty})
	}
	return productmodel.EncodeSKULines(lines)
}

func (s *Service) guardVariantPricingHistoryTx(ctx context.Context, tx *gorm.DB, productID string, ids []string) error {
	found, err := s.m.HasVariantPricingHistoryTx(ctx, tx, productID, ids)
	if err != nil {
		return err
	}
	if found {
		return productenums.Err(productenums.ErrProductInUse)
	}
	return nil
}

// BulkUpdateVariantPrices 一次给多个变量设价（全成或全败，同事务）。
func (s *Service) BulkUpdateVariantPrices(ctx context.Context, req *productdto.BulkVariantPriceReq) error {
	if req == nil || strings.TrimSpace(req.ProductID) == "" || len(req.VariantIDs) == 0 {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if err := req.Validate(); err != nil {
		return err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, pid); serr != nil {
			return serr
		}
		if err := s.m.LockPricingTagsTx(ctx, tx, pid, productenums.TagKindRule); err != nil {
			return err
		}
		p, err := s.m.GetForUpdateTx(ctx, tx, req.ProductID, pid)
		if err != nil {
			return mapNotFound(err)
		}
		rows, err := s.m.ListVariantsForUpdateTx(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		selected := map[string]bool{}
		for _, id := range req.VariantIDs {
			id = strings.TrimSpace(id)
			if id == "" {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			selected[id] = true
		}
		now := time.Now().UTC()
		params, err := json.Marshal(map[string]any{"amount": req.Price, "comparePrice": req.ComparePrice, "clearCompare": req.ClearCompare})
		if err != nil {
			return err
		}
		adj := &productmodel.PriceAdjustmentEntity{
			ID: uuid.NewString(), ProjectID: pid, RuleType: productenums.PricingRuleFixedPrice, RuleParams: params, Rounding: "none", Scope: productenums.PricingScopeSKU, Filter: json.RawMessage(`{}`), VariantCount: len(selected),
			Note: strings.TrimSpace(req.Note), OperatorID: strings.TrimSpace(req.OperatorID), CreatedAt: now,
		}
		plan := &pricingPlan{projectID: pid, adj: adj}
		for _, v := range rows {
			if !selected[v.ID] {
				continue
			}
			delete(selected, v.ID)
			old := *v
			v.Price = req.Price
			if req.ClearCompare {
				v.ComparePrice = nil
			} else if req.ComparePrice != nil {
				v.ComparePrice = req.ComparePrice
			}
			if old.Price == v.Price && (old.ComparePrice == v.ComparePrice || (old.ComparePrice != nil && v.ComparePrice != nil && *old.ComparePrice == *v.ComparePrice)) {
				continue
			}
			v.UpdatedAt = now
			plan.updated = append(plan.updated, v)
			plan.changeInputs = append(plan.changeInputs, variantChangeInput(pid, v, masterdataenums.ActionUpdate, masterdataenums.OriginPricing, req.OperatorID, variantChangeSnapshot(&old, nil), variantChangeSnapshot(v, nil)))
			plan.items = append(plan.items, &productmodel.PriceAdjustmentItemEntity{
				ID: uuid.NewString(), AdjustmentID: adj.ID, ProductID: p.ID, VariantID: v.ID, SKUCode: v.SKUCode, OldPrice: old.Price, NewPrice: v.Price, CreatedAt: now,
			})
		}
		if len(selected) > 0 {
			return productenums.Err(productenums.ErrNotFound)
		}
		if len(plan.updated) == 0 {
			return nil
		}
		adj.ChangedCount = len(plan.updated)
		if err := s.writePricingPlansTx(ctx, tx, []*pricingPlan{plan}); err != nil {
			return err
		}
		_, err = s.recalcAutoTagsTx(ctx, tx, pid)
		return err
	})
}

type variantPriceSummary struct {
	HasAny     bool
	MinPrice   float64
	MaxPrice   float64
	MinVariant *productmodel.VariantEntity
}

func summarizeVariantPrices(variants []*productmodel.VariantEntity, onlyEnabled bool) variantPriceSummary {
	var out variantPriceSummary
	for _, v := range variants {
		if v == nil {
			continue
		}
		if onlyEnabled && !v.Enabled {
			continue
		}
		if !out.HasAny {
			out.HasAny = true
			out.MinPrice, out.MaxPrice = v.Price, v.Price
			out.MinVariant = v
		} else {
			if v.Price > out.MaxPrice {
				out.MaxPrice = v.Price
			}
			if v.Price < out.MinPrice || (v.Price == out.MinPrice && cheaperVariantWins(v, out.MinVariant)) {
				out.MinPrice, out.MinVariant = v.Price, v
			}
		}
	}
	return out
}

func (s variantPriceSummary) ComparePrice() *float64 {
	if s.MinVariant == nil {
		return nil
	}
	return s.MinVariant.ComparePrice
}

func cheaperVariantWins(challenger, current *productmodel.VariantEntity) bool {
	if current == nil {
		return true
	}
	return challenger.ID < current.ID
}

func (s *Service) ListVariantOptions(ctx context.Context, req *productdto.ListVariantOptionReq) (list []*productdto.VariantOptionResp, err error) {
	if req == nil {
		req = &productdto.ListVariantOptionReq{}
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	filter := productmodel.ProductListFilter{ProjectID: projectID, Keyword: strings.TrimSpace(req.Keyword)}
	if req.SiteID != "" {
		filter.PublishedSiteID, filter.Status = req.SiteID, productenums.StatusPublished
	}
	products, lerr := s.m.List(ctx, filter, maxPageSize, 0)
	if lerr != nil {
		return nil, lerr
	}
	if len(products) == 0 {
		return []*productdto.VariantOptionResp{}, nil
	}
	ids := make([]string, 0, len(products))
	nameOf := make(map[string]string, len(products))
	for _, p := range products {
		ids = append(ids, p.ID)
		nameOf[p.ID] = p.Name
	}

	variants, verr := s.m.ListVariantOptionFacts(ctx, ids)
	if verr != nil {
		return nil, verr
	}
	list = make([]*productdto.VariantOptionResp, 0, len(variants))
	for _, v := range variants {
		if !v.Enabled {
			continue
		}
		list = append(list, &productdto.VariantOptionResp{
			VariantID: v.ID, SKUCode: v.SKUCode, ProductID: v.ProductID,
			ProductName: nameOf[v.ProductID], Price: v.Price, Enabled: v.Enabled,
		})
	}
	return list, nil
}

func (s *Service) ListAllVariantOptions(ctx context.Context, projectID string) ([]productcontract.VariantOption, error) {

	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	list, err := s.ListVariantOptions(ctx, &productdto.ListVariantOptionReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	out := make([]productcontract.VariantOption, 0, len(list))
	for _, o := range list {
		out = append(out, productcontract.VariantOption{
			VariantID: o.VariantID, ProductID: o.ProductID, SKUCode: o.SKUCode,
			ProductName: o.ProductName, CostPrice: o.CostPrice,
		})
	}
	return out, nil
}

// fillVariantAvailability 用 SKU 构成聚合每个变量的可售量：
// 变量可售 = min(floor(AvailableBySKU(sku_code) / qty))，任一构成项缺货即为 0。
func (s *Service) fillVariantAvailability(ctx context.Context, projectID string, rows []*productdto.VariantResp) error {
	if len(rows) == 0 {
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
	known := map[string]bool{}
	if s.invSvc != nil && len(codes) > 0 {
		facts, err := s.invSvc.AvailableBySKU(ctx, projectID, codes)
		if err != nil {
			return err
		}
		for _, f := range facts {
			if f != nil {
				code := strings.ToUpper(f.SKUCode)
				avail[code] = f.Available
				known[code] = f.Known
			}
		}
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		lines := linesByVariant[row.ID]
		row.AvailabilityKnown = len(lines) > 0
		for _, line := range lines {
			if !known[strings.ToUpper(line.SKUCode)] {
				row.AvailabilityKnown = false
				break
			}
		}
		whAvail := variantAvailable(lines, avail)
		row.WarehouseAvailable = whAvail
		row.Available = whAvail
		if row.StockLimit != nil && *row.StockLimit < row.Available {
			row.Available = *row.StockLimit
		}
		// 业务售罄独立于仓储。正上限不是库存事实，仍需仓储确认。
		if row.StockLimit != nil && *row.StockLimit == 0 {
			row.AvailabilityKnown = true
			row.Available = 0
		}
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

// VariantIDsBySKUCode 返回引用该 SKU 编码的变体 id（按 sku_lines 反查）。
func (s *Service) VariantIDsBySKUCode(ctx context.Context, projectID, skuCode string) ([]string, error) {
	return s.m.VariantIDsBySKUCode(ctx, projectID, skuCode)
}

// VariantIDsBySKUCodes 批量反查多个 SKU 编码各自关联的变体 id（一次批量 SQL）。
func (s *Service) VariantIDsBySKUCodes(ctx context.Context, projectID string, skuCodes []string) (map[string][]string, error) {
	return s.m.VariantIDsBySKUCodes(ctx, projectID, skuCodes)
}

// VariantInScope 保留停用配置所需的工程归属检查，启用时要求站点有实际投放和发布产物。
func (s *Service) VariantInScope(ctx context.Context, projectID, siteID, variantID string) (bool, error) {
	if projectID == "" || variantID == "" {
		return false, nil
	}
	rows, err := s.m.ListVariantPublicFacts(ctx, []string{variantID}, projectID)
	if err != nil || len(rows) != 1 {
		return false, err
	}
	if siteID == "" {
		return true, nil
	}
	if !rows[0].Enabled {
		return false, nil
	}
	count, err := s.m.Count(ctx, productmodel.ProductListFilter{ProjectID: projectID, IDs: []string{rows[0].ProductID}, PublishedSiteID: siteID, Status: productenums.StatusPublished})
	return count == 1, err
}
