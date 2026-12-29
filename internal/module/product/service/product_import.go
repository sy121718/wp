package productservice

import (
	"context"
	"github.com/google/uuid"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productcontract "go_wp/internal/module/product/contract"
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
	var batch draftBatch
	for _, r := range req.Rows {
		cents, ok := money.ParseYuanToCents(r.Price)
		if !ok || cents > int64(productdto.PriceMax*100) || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.SKU) == "" || strings.TrimSpace(r.SKU) != r.SKU || r.Slug == "" || normalizeSlug(r.Slug) != r.Slug {
			return nil, invalid
		}
		price := float64(cents) / 100
		empty := json.RawMessage("[]")
		p := &productmodel.ProductEntity{ID: uuid.NewString(), ProjectID: project, Name: strings.TrimSpace(r.Name), SKUCode: r.SKU, Slug: r.Slug, DefaultPrice: &price, Status: productenums.StatusDraft, ProductType: productenums.ProductTypeVariable, Description: json.RawMessage("{}"), Metadata: json.RawMessage("{}"), Images: empty, ImageAlts: empty, CategoryIDs: empty, AttributeIDs: empty, TagIDs: empty, RelatedIDs: empty, CreatedAt: now, UpdatedAt: now}
		v, e := s.newVariantFromDefaults(ctx, p, &productdto.CreateVariantReq{SKUCode: r.SKU})
		if e != nil {
			return nil, e
		}
		batch.products = append(batch.products, p)
		batch.variants = append(batch.variants, v)
	}
	if err := s.saveDraftBatch(ctx, project, "", req.OperatorID, batch, preview); err != nil {
		return nil, err
	}
	result := &productdto.ImportDraftsResp{Rows: req.Rows}
	if !preview {
		result.Created = len(batch.products)
	}
	return result, nil
}

type draftBatch struct {
	products   []*productmodel.ProductEntity
	variants   []*productmodel.VariantEntity
	attributes []*productmodel.ProductAttributeEntity
}

// saveDraftBatch 统一执行开放接口和后台导入的冲突检查、事务、审计及失效通知。
func (s *Service) saveDraftBatch(ctx context.Context, project, siteID, operator string, batch draftBatch, preview bool) error {
	var changes []*masterdatacontract.ChangeInput
	var targets []invalidationTarget
	var skus, slugs, ids []string
	seenSKU, seenSlug := map[string]bool{}, map[string]bool{}
	for _, p := range batch.products {
		if seenSKU[p.SKUCode] {
			return productenums.Err(productenums.ErrContainerSKUTaken)
		}
		if seenSlug[p.Slug] {
			return productenums.Err(productenums.ErrSlugTaken)
		}
		seenSKU[p.SKUCode], seenSlug[p.Slug] = true, true
		skus, slugs, ids = append(skus, p.SKUCode), append(slugs, p.Slug), append(ids, p.ID)
		targets = append(targets, productInvalidationTarget(p.ID))
		changes = append(changes, productChangeInput(p, masterdataenums.ActionCreate, masterdataenums.OriginProduct, operator, nil, productChangeSnapshot(p)))
	}
	for _, v := range batch.variants {
		// 开放接口只有一个与容器同名的默认变体，后台多规格包独立分配 SKU。
		if siteID != "" {
			if seenSKU[v.SKUCode] {
				return productenums.Err(productenums.ErrSkuTaken)
			}
			seenSKU[v.SKUCode] = true
			skus = append(skus, v.SKUCode)
		}
		changes = append(changes, variantChangeInput(project, v, masterdataenums.ActionCreate, masterdataenums.OriginVariant, operator, nil, variantChangeSnapshot(v, nil)))
	}
	for _, a := range batch.attributes {
		targets = append(targets, attributeInvalidationEntityKey(a.ID))
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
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
		if len(batch.attributes) != 0 {
			taken, err := s.m.HasVariantCodesTx(ctx, tx, project, skus)
			if err != nil {
				return err
			}
			if taken {
				return productenums.Err(productenums.ErrSkuTaken)
			}
			count, err := s.m.CreateDraftAttributesTx(ctx, tx, batch.attributes)
			if err != nil {
				return err
			}
			if count != int64(len(batch.attributes)) {
				return productenums.Err(productenums.ErrAttrKeyTaken)
			}
		}
		if err := s.m.CreateDraftsTx(ctx, tx, batch.products, batch.variants); err != nil {
			return mapContainerSKUConflict(err)
		}
		if siteID != "" {
			if err := s.targets.CreateTargetsTx(ctx, tx, project, siteID, productcontract.EntityTypeProduct, ids); err != nil {
				return err
			}
		}
		edits := make(productEdits, len(batch.products))
		for _, p := range batch.products {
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
}
