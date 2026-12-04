package productservice

import (
	"context"
	"errors"
	"github.com/google/uuid"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
	"strings"
	"time"
)

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if code := strings.TrimSpace(v); code != "" {
			return code
		}
	}
	return ""
}

func (s *Service) Create(ctx context.Context, req *productdto.CreateReq) (res *productdto.ProductResp, err error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, productenums.Err(productenums.ErrNameRequired)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	slug := normalizeSlug(req.Slug)
	if slug == "" {
		slug = deriveSlug(req.Name)
	}
	now := time.Now().UTC()
	if slug == "" {
		slug = "p-" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	}
	if taken, serr := s.m.SlugExists(ctx, projectID, slug, ""); serr != nil {
		return nil, serr
	} else if taken {
		return nil, productenums.Err(productenums.ErrSlugTaken)
	}

	attributeIDs, err := s.resolveAttributeIDs(ctx, projectID, req.AttributeIDs)
	if err != nil {
		return nil, err
	}

	categoryIDs, primaryCategoryID, err := s.applyCategoryRefs(ctx, projectID, req.CategoryIDs, nil, &req.PrimaryCategoryID, nil)
	if err != nil {
		return nil, err
	}
	brandID, err := s.resolveBrandID(ctx, projectID, req.BrandID)
	if err != nil {
		return nil, err
	}
	extraBlockID, err := parseOptionalUUID(req.ExtraBlockID)
	if err != nil {
		return nil, err
	}

	tagIDs, err := s.resolveTagIDs(ctx, projectID, req.TagIDs)
	if err != nil {
		return nil, err
	}

	productID := uuid.NewString()
	relatedIDs, err := s.resolveRelatedIDs(ctx, projectID, productID, req.RelatedIDs)
	if err != nil {
		return nil, err
	}

	customSKU := strings.TrimSpace(req.SKUCode)
	metadata := json.Or(req.Metadata, "{}")
	e := &productmodel.ProductEntity{
		ID: productID, ProjectID: projectID,
		Name: strings.TrimSpace(req.Name), Subtitle: req.Subtitle,
		Description: json.Or(req.Description, "{}"), Slug: slug,
		Status: productenums.StatusDraft,
		Unit:   req.Unit, Weight: req.Weight,
		SEOTitle: req.SEOTitle, SEODescription: req.SEODescription,
		Images: orJSONList(mediaURLs(req.Images)), ImageAlts: orJSONList(req.ImageAlts),
		AttributeIDs:      orJSONList(attributeIDs),
		CategoryIDs:       orJSONList(categoryIDs),
		PrimaryCategoryID: primaryCategoryID,
		BrandID:           brandID,
		ExtraBlockID:      extraBlockID,
		TagIDs:            orIDList(tagIDs), RelatedIDs: orIDList(relatedIDs),

		DefaultImage: mediaURL(req.DefaultImage),
		DefaultPrice: req.DefaultPrice,
		Metadata:     metadata,
		CreatedAt:    now, UpdatedAt: now,
	}

	// 阶段 D：商品域只认 SKU 构成，不再从仓库认领 SKU、不建库存行。
	if e.ProductType, err = normalizeProductType(req.ProductType); err != nil {
		return nil, err
	}
	if e.SKUCode, err = buildProductContainerSKU(containerSKUInput{Slug: slug, Custom: customSKU}); err != nil {
		return nil, err
	}
	if err = s.ensureContainerSKUFree(ctx, projectID, e.SKUCode, ""); err != nil {
		return nil, err
	}

	v, verr := s.newVariantFromDefaults(ctx, e, nil)
	if verr != nil {
		return nil, verr
	}
	if e.ProductType == productenums.ProductTypeSimple {
		v.SKULines = encodeSKULinesReq(req.SimpleSKULines)
	}
	if len(req.BundleConfig) > 0 {
		e.BundleConfig = json.Or(req.BundleConfig, "{}")
	}

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}
		scoped := *s
		scoped.m = productmodel.NewModel(tx)
		if _, xerr := scoped.validateCategoryIDs(ctx, projectID, decodeStrings(e.CategoryIDs)); xerr != nil {
			return xerr
		}
		if xerr := s.m.CreateWithVariantsTx(ctx, tx, e, []*productmodel.VariantEntity{v}); xerr != nil {
			return mapContainerSKUConflict(xerr)
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, projectID, e.ID); xerr != nil {
			return xerr
		}

		if err := s.recordChangesTx(ctx, tx,
			productChangeInput(e, masterdataenums.ActionCreate, masterdataenums.OriginProduct, req.OperatorID,
				nil, productChangeSnapshot(e)),
			variantChangeInput(projectID, v, masterdataenums.ActionCreate, masterdataenums.OriginVariant, req.OperatorID,
				nil, variantChangeSnapshot(v, nil)),
		); err != nil {
			return err
		}
		_, err := s.recalcAutoTagsTx(ctx, tx, projectID)
		return err
	}); err != nil {
		return nil, err
	}
	s.enqueueAutoL10n(ctx, e.ProjectID, e.ID)
	return s.toResp(ctx, e)
}

// Update 按显式字段更新主体，数值清空与审计在同一事务中完成。
func (s *Service) Update(ctx context.Context, req *productdto.UpdateReq) (res *productdto.ProductResp, err error) {
	if req == nil || req.ID == "" || (req.ClearDefaultPrice && req.DefaultPrice != nil) || (req.ClearWeight && req.Weight != nil) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	e, err := s.m.Get(ctx, req.ID, projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, productenums.Err(productenums.ErrNameRequired)
		}
		e.Name = strings.TrimSpace(*req.Name)
	}
	if req.Slug != nil {
		slug := normalizeSlug(*req.Slug)
		if slug == "" {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		if taken, serr := s.m.SlugExists(ctx, e.ProjectID, slug, e.ID); serr != nil {
			return nil, serr
		} else if taken {
			return nil, productenums.Err(productenums.ErrSlugTaken)
		}
		e.Slug = slug
	}
	if req.Subtitle != nil {
		e.Subtitle = *req.Subtitle
	}
	if req.Description != nil {
		e.Description = req.Description
	}
	if req.Status != nil {
		newStatus := strings.TrimSpace(*req.Status)

		if !isProductStatus(newStatus) {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		e.Status = newStatus
	}
	if req.Unit != nil {
		e.Unit = *req.Unit
	}
	if req.ClearWeight {
		e.Weight = nil
	} else if req.Weight != nil {
		e.Weight = req.Weight
	}
	if req.SEOTitle != nil {
		e.SEOTitle = *req.SEOTitle
	}
	if req.SEODescription != nil {
		e.SEODescription = *req.SEODescription
	}
	if req.Images != nil {
		e.Images = orJSONList(mediaURLs(req.Images))
	}
	if req.ImageAlts != nil {
		e.ImageAlts = orJSONList(req.ImageAlts)
	}
	if req.AttributeIDs != nil {
		ids, aerr := s.resolveAttributeIDs(ctx, e.ProjectID, req.AttributeIDs)
		if aerr != nil {
			return nil, aerr
		}
		e.AttributeIDs = orJSONList(ids)
	}
	if req.CategoryIDs != nil || req.PrimaryCategoryID != nil {
		ids, primaryID, aerr := s.applyCategoryRefs(ctx, e.ProjectID, req.CategoryIDs,
			decodeStrings(e.CategoryIDs), req.PrimaryCategoryID, e.PrimaryCategoryID)
		if aerr != nil {
			return nil, aerr
		}
		e.CategoryIDs = orJSONList(ids)
		e.PrimaryCategoryID = primaryID
	}
	if req.TagIDs != nil {

		ids, terr := s.resolveTagIDs(ctx, e.ProjectID, req.TagIDs)
		if terr != nil {
			return nil, terr
		}
		e.TagIDs = orIDList(ids)
	}
	if req.RelatedIDs != nil {

		ids, rerr := s.resolveRelatedIDs(ctx, e.ProjectID, e.ID, req.RelatedIDs)
		if rerr != nil {
			return nil, rerr
		}
		e.RelatedIDs = orIDList(ids)
	}
	if req.BrandID != nil {

		brandID, berr := s.resolveBrandID(ctx, e.ProjectID, *req.BrandID)
		if berr != nil {
			return nil, berr
		}
		e.BrandID = brandID
	}
	if req.ExtraBlockID != nil {
		ebID, eberr := parseOptionalUUID(*req.ExtraBlockID)
		if eberr != nil {
			return nil, eberr
		}
		e.ExtraBlockID = ebID
	}
	if len(req.CustomAttributes) > 0 {
		e.CustomAttributes = json.Or(req.CustomAttributes, "[]")
	}
	if len(req.BundleConfig) > 0 {
		e.BundleConfig = json.Or(req.BundleConfig, "{}")
	}
	if req.ClearDefaultPrice {
		e.DefaultPrice = nil
	} else if req.DefaultPrice != nil {
		e.DefaultPrice = req.DefaultPrice
	}
	if req.DefaultImage != nil {
		e.DefaultImage = mediaURL(*req.DefaultImage)
	}
	if req.Metadata != nil {
		e.Metadata = json.Or(req.Metadata, "{}")
	}
	if req.SKUCode != nil {

		custom := strings.TrimSpace(*req.SKUCode)
		if custom == "" {
			return nil, productenums.Err(productenums.ErrContainerSkuInvalid)
		}

		e.SKUCode = custom

		if err = s.ensureContainerSKUFree(ctx, e.ProjectID, e.SKUCode, e.ID); err != nil {
			return nil, err
		}
	}
	e.UpdatedAt = time.Now().UTC()

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, e.ProjectID); serr != nil {
			return serr
		}

		if xerr := s.m.LockPricingTagsTx(ctx, tx, e.ProjectID, productenums.TagKindRule); xerr != nil {
			return xerr
		}
		locked, lerr := s.m.GetForUpdateTx(ctx, tx, req.ID, e.ProjectID)
		if lerr != nil {
			return mapNotFound(lerr)
		}
		before := productChangeSnapshot(locked)
		preserveUntouchedFields(e, locked, req)
		if req.CategoryIDs != nil || req.PrimaryCategoryID != nil {
			scoped := *s
			scoped.m = productmodel.NewModel(tx)
			ids, primary, xerr := scoped.applyCategoryRefs(ctx, e.ProjectID, req.CategoryIDs, decodeStrings(locked.CategoryIDs), req.PrimaryCategoryID, locked.PrimaryCategoryID)
			if xerr != nil {
				return xerr
			}
			e.CategoryIDs, e.PrimaryCategoryID = orJSONList(ids), primary
		}
		e.PublishedAt = locked.PublishedAt
		e.UpdatedAt = time.Now().UTC()

		if req.Status != nil && e.Status == productenums.StatusPublished && locked.Status != productenums.StatusPublished {
			if verr := s.validatePublishableTx(ctx, tx, e.ProjectID, e.ID); verr != nil {
				return verr
			}
			e.PublishedAt = &e.UpdatedAt
		}
		if xerr := s.m.UpdateTx(ctx, tx, e); xerr != nil {
			return mapContainerSKUConflict(xerr)
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, e.ProjectID, e.ID); xerr != nil {
			return xerr
		}

		if xerr := s.recordChangesTx(ctx, tx, productChangeInput(e, masterdataenums.ActionUpdate,
			masterdataenums.OriginProduct, req.OperatorID, before, productChangeSnapshot(e))); xerr != nil {
			return xerr
		}
		_, xerr := s.recalcAutoTagsTx(ctx, tx, e.ProjectID)
		return xerr
	}); err != nil {
		return nil, err
	}

	s.enqueueAutoL10n(ctx, e.ProjectID, e.ID)
	return s.toResp(ctx, e)
}

func (s *Service) Get(ctx context.Context, req *productdto.GetReq) (res *productdto.ProductResp, err error) {
	if req == nil || req.ID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	e, err := s.m.Get(ctx, req.ID, projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}
	res, err = s.toResp(ctx, e)
	if err != nil {
		return nil, err
	}
	res.Rating, err = s.ListRatings(ctx, &productdto.ListRatingsReq{ProductID: res.ID, ProjectID: res.ProjectID})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) List(ctx context.Context, req *productdto.ListReq) (list []*productdto.ProductResp, err error) {
	paging := pageArgs(req)
	rows, err := s.m.List(ctx, req.ProjectID, strings.TrimSpace(req.Keyword), req.Status, req.IDs, paging.Size, paging.Offset)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}

	variants, err := s.m.ListVariantPriceFacts(ctx, ids)
	if err != nil {
		return nil, err
	}
	byProduct := map[string][]*productmodel.VariantEntity{}
	for _, v := range variants {
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
	}

	attrs, err := s.attributeRespByProduct(ctx, req.ProjectID, rows)
	if err != nil {
		return nil, err
	}
	list = make([]*productdto.ProductResp, 0, len(rows))
	for _, r := range rows {
		resp := s.toListResp(r)
		resp.Attributes = attrs[r.ID]
		applyPriceRange(resp, byProduct[r.ID])
		list = append(list, resp)
	}

	s.fillProductStock(ctx, req.ProjectID, list)
	return list, nil
}

func (s *Service) CountProducts(ctx context.Context, req *productdto.ListReq) (n int64, err error) {
	if req == nil {
		return 0, productenums.Err(productenums.ErrInvalidParam)
	}
	return s.m.Count(ctx, req.ProjectID, strings.TrimSpace(req.Keyword), req.Status, req.IDs)
}

func (s *Service) Delete(ctx context.Context, req *productdto.DeleteReq) (err error) {
	if req == nil || req.ID == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, gerr := s.resolveProjectID(ctx, req.ProjectID)
	if gerr != nil {
		return gerr
	}

	ref, gerr := s.m.GetRefFacts(ctx, req.ID, projectID)
	if gerr != nil {
		return mapNotFound(gerr)
	}

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, ref.ProjectID); serr != nil {
			return serr
		}
		e, lerr := s.m.GetForUpdateTx(ctx, tx, req.ID, ref.ProjectID)
		if lerr != nil {

			return mapNotFound(lerr)
		}
		// 被套装引用时拒删（防裸 PG 外键报错），给出明确业务错误。
		if bundles, berr := s.m.BundlesReferencingProductTx(ctx, tx, e.ProjectID, e.ID); berr != nil {
			return berr
		} else if len(bundles) > 0 {
			return productenums.Err(productenums.ErrProductInBundle)
		}
		variants, verr := s.m.ListVariantsForUpdateTx(ctx, tx, e.ID)
		if verr != nil {
			return verr
		}
		inputs := make([]*masterdatacontract.ChangeInput, 0, len(variants)+1)
		inputs = append(inputs, productChangeInput(e, masterdataenums.ActionDelete,
			masterdataenums.OriginProduct, req.OperatorID, productChangeSnapshot(e), nil))
		for _, v := range variants {
			inputs = append(inputs, variantChangeInput(e.ProjectID, v, masterdataenums.ActionDelete,
				masterdataenums.OriginVariant, req.OperatorID, variantChangeSnapshot(v, nil), nil))
		}

		if cerr := s.cleanRelatedRefsTx(ctx, tx, e.ProjectID, []string{e.ID}, req.OperatorID); cerr != nil {
			return cerr
		}
		if derr := s.m.DeleteTx(ctx, tx, req.ID); derr != nil {
			return derr
		}

		if derr := s.enqueueProductInvalidationTx(ctx, tx, e.ProjectID, req.ID); derr != nil {
			return derr
		}
		return s.recordChangesTx(ctx, tx, inputs...)
	}); err != nil {
		return err
	}

	return nil
}

func (s *Service) cleanRelatedRefsTx(ctx context.Context, tx *gorm.DB, projectID string, deletedIDs []string, operatorID string) error {
	if len(deletedIDs) == 0 {
		return nil
	}
	refs, err := s.m.ListRelatedReferrersTx(ctx, tx, projectID, deletedIDs)
	if err != nil || len(refs) == 0 {
		return err
	}
	drop := make(map[string]bool, len(deletedIDs))
	for _, id := range deletedIDs {
		drop[id] = true
	}
	for _, ref := range refs {

		if ref == nil || drop[ref.ID] {
			continue
		}
		before := decodeStrings(ref.RelatedIDs)
		after := make([]string, 0, len(before))
		for _, id := range before {
			if !drop[id] {
				after = append(after, id)
			}
		}
		if len(after) == len(before) {
			continue
		}
		if uerr := s.m.UpdateRelatedIDsTx(ctx, tx, projectID, ref.ID, orIDList(after)); uerr != nil {
			return uerr
		}

		if xerr := s.enqueueProductInvalidationTx(ctx, tx, projectID, ref.ID); xerr != nil {
			return xerr
		}
		input := productChangeInput(ref, masterdataenums.ActionUpdate, masterdataenums.OriginProduct, operatorID,
			masterdatacontract.NewSnapshot("related_ids", strings.Join(before, ",")),
			masterdatacontract.NewSnapshot("related_ids", strings.Join(after, ",")))
		if rerr := s.recordChangesTx(ctx, tx, input); rerr != nil {
			return rerr
		}
	}
	return nil
}

func (s *Service) ensureContainerSKUFree(ctx context.Context, projectID, skuCode, excludeID string) (err error) {
	taken, qerr := s.m.SKUCodeExists(ctx, projectID, skuCode, excludeID)
	if qerr != nil {
		return qerr
	}
	if taken {
		return productenums.Err(productenums.ErrContainerSKUTaken)
	}
	return nil
}

func mapContainerSKUConflict(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return productenums.Err(productenums.ErrContainerSKUTaken)
	}
	msg := err.Error()
	if strings.Contains(msg, "23505") || strings.Contains(msg, "uq_products_project_sku_code") {
		return productenums.Err(productenums.ErrContainerSKUTaken)
	}
	return err
}

func preserveUntouchedFields(e, locked *productmodel.ProductEntity, req *productdto.UpdateReq) {
	if e == nil || locked == nil || req == nil {
		return
	}
	if req.Name == nil {
		e.Name = locked.Name
	}
	if req.Subtitle == nil {
		e.Subtitle = locked.Subtitle
	}
	if len(req.Description) == 0 {
		e.Description = locked.Description
	}
	if req.Slug == nil {
		e.Slug = locked.Slug
	}
	if req.SKUCode == nil {
		e.SKUCode = locked.SKUCode
	}
	if req.Status == nil {
		e.Status = locked.Status
	}
	if req.Unit == nil {
		e.Unit = locked.Unit
	}
	if req.Weight == nil && !req.ClearWeight {
		e.Weight = locked.Weight
	}
	if req.SEOTitle == nil {
		e.SEOTitle = locked.SEOTitle
	}
	if req.SEODescription == nil {
		e.SEODescription = locked.SEODescription
	}
	if req.Images == nil {
		e.Images = locked.Images
	}
	if req.ImageAlts == nil {
		e.ImageAlts = locked.ImageAlts
	}
	if req.AttributeIDs == nil {
		e.AttributeIDs = locked.AttributeIDs
	}

	if req.CategoryIDs == nil && req.PrimaryCategoryID == nil {
		e.CategoryIDs = locked.CategoryIDs
		e.PrimaryCategoryID = locked.PrimaryCategoryID
	}
	if req.TagIDs == nil {
		e.TagIDs = locked.TagIDs
	}
	if req.RelatedIDs == nil {
		e.RelatedIDs = locked.RelatedIDs
	}
	if req.BrandID == nil {
		e.BrandID = locked.BrandID
	}
	if req.ExtraBlockID == nil {
		e.ExtraBlockID = locked.ExtraBlockID
	}
	if req.DefaultPrice == nil && !req.ClearDefaultPrice {
		e.DefaultPrice = locked.DefaultPrice
	}
	if req.DefaultImage == nil {
		e.DefaultImage = locked.DefaultImage
	}
	if len(req.Metadata) == 0 {
		e.Metadata = locked.Metadata
	}
}

func parseOptionalUUID(raw string) (*string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	if _, err := uuid.Parse(v); err != nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	return &v, nil
}

func isProductStatus(s string) bool {
	switch s {
	case productenums.StatusDraft, productenums.StatusPublished, productenums.StatusArchived:
		return true
	}
	return false
}

// normalizeProductType 归一商品类型；缺省为可变商品。
func normalizeProductType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return productenums.ProductTypeVariable, nil
	case productenums.ProductTypeSimple:
		return productenums.ProductTypeSimple, nil
	case productenums.ProductTypeVariable:
		return productenums.ProductTypeVariable, nil
	case productenums.ProductTypeBundle:
		return productenums.ProductTypeBundle, nil
	default:
		return "", productenums.Err(productenums.ErrInvalidParam)
	}
}
