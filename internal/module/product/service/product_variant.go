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
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	p, err := s.m.Get(ctx, req.ProductID, projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}

	ref, err := s.resolveWarehouseRef(ctx, p.ProjectID, req.WarehouseID)
	if err != nil {
		return nil, err
	}
	v, verr := s.newVariantFromDefaults(ctx, p, req, refCode(ref), nil)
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

		if serr := s.ensureVariantStockTx(ctx, tx, ref, v, v.SKUCode, req.Quantity); serr != nil {
			return serr
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, p.ProjectID, p.ID); xerr != nil {
			return xerr
		}

		if err := s.recordChangesTx(ctx, tx, variantChangeInput(p.ProjectID, v, masterdataenums.ActionCreate,
			masterdataenums.OriginVariant, req.OperatorID, nil, variantChangeSnapshot(v, ref))); err != nil {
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

func (s *Service) UpdateVariant(ctx context.Context, req *productdto.UpdateVariantReq) (res *productdto.VariantResp, err error) {
	if req == nil || req.ID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	v, err := s.m.GetVariant(ctx, req.ID)
	if err != nil {
		return nil, mapNotFound(err)
	}

	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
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
		if req.ComparePrice != nil {
			v.ComparePrice = req.ComparePrice
		}
		if req.CostPrice != nil {
			v.CostPrice = req.CostPrice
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
		if uerr := s.m.UpdateVariantTx(ctx, tx, v); uerr != nil {
			return uerr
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

func (s *Service) newVariantFromDefaults(ctx context.Context, p *productmodel.ProductEntity, req *productdto.CreateVariantReq, warehouseCode string, taken map[string]bool) (v *productmodel.VariantEntity, err error) {
	now := time.Now().UTC()
	v = &productmodel.VariantEntity{
		ID: uuid.NewString(), ProductID: p.ID,
		Price:        defaultFloat(p.DefaultPrice, 0),
		ComparePrice: p.DefaultComparePrice,
		CostPrice:    p.DefaultCostPrice,
		Image:        p.DefaultImage,
		OptionValues: json.RawMessage("{}"),
		Enabled:      true,
		Metadata:     json.RawMessage("{}"),

		WarehouseSKUs: json.RawMessage("[]"),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if req != nil {
		if req.Price != nil {
			v.Price = *req.Price
		}
		if req.ComparePrice != nil {
			v.ComparePrice = req.ComparePrice
		}
		if req.CostPrice != nil {
			v.CostPrice = req.CostPrice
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
		v.SKUCode = attachWarehousePrefix(custom, warehouseCode)
		return v, nil
	}

	base := strings.TrimSpace(p.SKUCode)
	if base == "" {

		if base, err = buildProductContainerSKU(containerSKUInput{
			Slug: p.Slug, WarehouseCode: warehouseCode,
		}); err != nil {
			return nil, err
		}
	}

	if v.SKUCode, err = s.uniqueSKUCode(ctx, p.ID, base, taken); err != nil {
		return nil, err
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

func (s *Service) resolveWarehouseRef(ctx context.Context, projectID, warehouseID string) (ref *productcontract.WarehouseRef, err error) {
	if s.invSvc == nil {
		return nil, nil
	}
	return s.invSvc.ResolveWarehouse(ctx, projectID, warehouseID)
}

func (s *Service) attachWarehouseStockTx(ctx context.Context, tx *gorm.DB, ref *productcontract.WarehouseRef,
	v *productmodel.VariantEntity, bareCode, externalSKU string, quantity *int) (stockID string, err error) {
	if s.invSvc == nil || ref == nil {
		return "", nil
	}

	stockID, err = s.invSvc.WarehouseStockIDBySKU(ctx, ref.ProjectID, ref.ID, bareCode)
	if err != nil {
		return "", err
	}
	if stockID == "" {
		stockID, err = s.invSvc.EnsureVariantStockWithExternalTx(ctx, tx, ref, v.ProductID, v.ID, bareCode, externalSKU, quantity)
		if err != nil || stockID == "" {
			return stockID, err
		}
	}
	refs := productmodel.DecodeWarehouseSKUs(v.WarehouseSKUs)
	refs = productmodel.UpsertWarehouseSKURef(refs, productmodel.WarehouseSKURef{
		StockID: stockID, WarehouseID: ref.ID, WarehouseCode: ref.Code, SKUCode: bareCode,
	})
	raw := productmodel.EncodeWarehouseSKUs(refs)
	if xerr := s.m.UpdateVariantWarehouseSKUsTx(ctx, tx, v.ID, raw, time.Now().UTC()); xerr != nil {
		return "", xerr
	}

	v.WarehouseSKUs = raw
	return stockID, nil
}

func (s *Service) attachWarehouseStockTxBySKU(ctx context.Context, tx *gorm.DB, ref *productcontract.WarehouseRef,
	v *productmodel.VariantEntity, skuCode string, quantity *int) (stockID string, err error) {
	if s.invSvc == nil || ref == nil {
		return "", nil
	}
	return s.attachWarehouseStockTx(ctx, tx, ref, v, stripWarehousePrefix(skuCode, ref.Code), "", quantity)
}

func (s *Service) ensureVariantStockTx(ctx context.Context, tx *gorm.DB, ref *productcontract.WarehouseRef,
	v *productmodel.VariantEntity, skuCode string, quantity *int) (err error) {
	_, err = s.attachWarehouseStockTxBySKU(ctx, tx, ref, v, skuCode, quantity)
	return err
}

func refCode(ref *productcontract.WarehouseRef) string {
	if ref == nil {
		return ""
	}
	return ref.Code
}

func defaultFloat(v *float64, fallback float64) float64 {
	if v == nil {
		return fallback
	}
	return *v
}
