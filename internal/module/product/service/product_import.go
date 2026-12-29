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

// ImportDrafts 整表只创建草稿，重复数据整批拒绝。预演与写入都检查工程内冲突。
func (s *Service) ImportDrafts(ctx context.Context, req *productdto.ImportDraftsReq, preview bool) (*productdto.ImportDraftsResp, error) {
	invalid := productenums.Err(productenums.ErrInvalidParam)
	if req == nil || req.ProjectID == "" || len(req.Rows) < 1 || len(req.Rows) > 100 {
		return nil, invalid
	}
	project, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var products []*productmodel.ProductEntity
	var variants []*productmodel.VariantEntity
	var changes []*masterdatacontract.ChangeInput
	var targets []invalidationTarget
	var skus, slugs []string
	seenSKU, seenSlug := map[string]bool{}, map[string]bool{}
	for _, r := range req.Rows {
		cents, ok := money.ParseYuanToCents(r.Price)
		if !ok || cents > int64(productdto.PriceMax*100) || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.SKU) == "" || strings.TrimSpace(r.SKU) != r.SKU || r.Slug == "" || normalizeSlug(r.Slug) != r.Slug {
			return nil, invalid
		}
		if seenSKU[r.SKU] {
			return nil, productenums.Err(productenums.ErrContainerSKUTaken)
		}
		if seenSlug[r.Slug] {
			return nil, productenums.Err(productenums.ErrSlugTaken)
		}
		seenSKU[r.SKU], seenSlug[r.Slug] = true, true
		skus = append(skus, r.SKU)
		slugs = append(slugs, r.Slug)
		price := float64(cents) / 100
		empty := json.RawMessage("[]")
		p := &productmodel.ProductEntity{ID: uuid.NewString(), ProjectID: project, Name: strings.TrimSpace(r.Name), SKUCode: r.SKU, Slug: r.Slug, DefaultPrice: &price, Status: productenums.StatusDraft, ProductType: productenums.ProductTypeVariable, Description: json.RawMessage("{}"), Metadata: json.RawMessage("{}"), Images: empty, ImageAlts: empty, CategoryIDs: empty, AttributeIDs: empty, TagIDs: empty, RelatedIDs: empty, CreatedAt: now, UpdatedAt: now}
		v, e := s.newVariantFromDefaults(ctx, p, &productdto.CreateVariantReq{SKUCode: r.SKU})
		if e != nil {
			return nil, e
		}
		products = append(products, p)
		variants = append(variants, v)
		targets = append(targets, productInvalidationTarget(p.ID))
		changes = append(changes, productChangeInput(p, masterdataenums.ActionCreate, masterdataenums.OriginProduct, req.OperatorID, nil, productChangeSnapshot(p)), variantChangeInput(project, v, masterdataenums.ActionCreate, masterdataenums.OriginVariant, req.OperatorID, nil, variantChangeSnapshot(v, nil)))
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.productWriteScopeTx(ctx, tx, project); err != nil {
			return err
		}
		conflicts, err := s.m.DraftConflictsTx(ctx, tx, project, skus, slugs)
		if err != nil {
			return err
		}
		for _, p := range conflicts {
			if seenSKU[p.SKUCode] {
				return productenums.Err(productenums.ErrContainerSKUTaken)
			}
		}
		if len(conflicts) > 0 {
			return productenums.Err(productenums.ErrSlugTaken)
		}
		if preview {
			return nil
		}
		if err := s.m.CreateDraftsTx(ctx, tx, products, variants); err != nil {
			return mapContainerSKUConflict(err)
		}
		edits := make(productEdits, len(products))
		for _, p := range products {
			if err := edits.add(ctx, nil, p, "import"); err != nil {
				return err
			}
		}
		if err := s.m.AppendEditsTx(ctx, tx, project, edits); err != nil {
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
	result := &productdto.ImportDraftsResp{Rows: req.Rows}
	if !preview {
		result.Created = len(products)
	}
	return result, nil
}
