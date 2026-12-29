package productservice

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"
)

// JSON 请求中未设置的 RawMessage 会编码成 null，既不启用组合商品，也不覆盖已有配置。
func hasBundleConfig(raw json.RawMessage) bool {
	return len(raw) != 0 && raw.Kind() != 'n'
}

func (s *Service) Create(ctx context.Context, req *productdto.CreateReq) (res *productdto.ProductResp, err error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, productenums.Err(productenums.ErrNameRequired)
	}
	if err := req.Validate(); err != nil {
		return nil, err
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
	description, err := mergeProductDescription(nil, req.Description)
	if err != nil {
		return nil, err
	}
	metadata := json.Or(req.Metadata, "{}")
	e := &productmodel.ProductEntity{
		ID: productID, ProjectID: projectID,
		Name: strings.TrimSpace(req.Name), Subtitle: req.Subtitle,
		Description: description, Slug: slug,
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
	if e.ProductType == productenums.ProductTypeBundle && !s.purchaseReads(projectID, "").Bundles {
		return nil, productenums.Err(productenums.ErrInvalidParam)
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
	if hasBundleConfig(req.BundleConfig) {
		if !s.purchaseReads(e.ProjectID, "").Bundles {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		e.BundleConfig = req.BundleConfig
	}

	// 新建商品默认状态归设置。发布态在创建时只做结构保证（商品总有默认变体），
	// 不跑「SKU 已在库存主档启用」的上架校验：新商品的库存通常后补，先上架、
	// 缺货由购物车按可售量拦截（cart 的 ErrOutOfStock），与「先有库存再发布」并不冲突。
	if s.DefaultProductStatus(ctx, projectID) == productenums.StatusPublished {
		e.Status = productenums.StatusPublished
		e.PublishedAt = &now
	}

	var withdrawReceipts []presentationcontract.TargetWithdrawReceipt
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

		if err := s.recordProductEditTx(ctx, tx, nil, e); err != nil {
			return err
		}
		if err := s.recordChangesTx(ctx, tx,
			productChangeInput(e, masterdataenums.ActionCreate, masterdataenums.OriginProduct, req.OperatorID,
				nil, productChangeSnapshot(e)),
			variantChangeInput(projectID, v, masterdataenums.ActionCreate, masterdataenums.OriginVariant, req.OperatorID,
				nil, variantChangeSnapshot(v, nil)),
		); err != nil {
			return err
		}
		if _, err := s.recalcAutoTagsTx(ctx, tx, projectID); err != nil {
			return err
		}
		if strings.TrimSpace(req.TargetSitesPresent) == "1" && s.targets != nil {
			var terr error
			withdrawReceipts, terr = s.targets.ReplaceTargetsTx(ctx, tx, projectID, productcontract.EntityTypeProduct, e.ID, utils.MergeTrimmed("", req.TargetSiteIDs))
			return terr
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if len(withdrawReceipts) > 0 && s.targets != nil {
		if werr := s.targets.FinalizeWithdrawReceipts(ctx, projectID, withdrawReceipts); werr != nil {
			logger.Scene("product").With("projectId", projectID).With("productId", e.ID).
				Error(werr, "创建商品已提交，但撤回物理清理失败（回执保持 pending 待重试）")
		}
	}
	s.enqueueAutoL10n(ctx, e.ProjectID, e.ID)
	return s.toResp(ctx, e)
}

// Update 按显式字段更新主体，数值清空与审计在同一事务中完成。
func (s *Service) Update(ctx context.Context, req *productdto.UpdateReq) (res *productdto.ProductResp, err error) {
	if req == nil || req.ID == "" || (req.ClearDefaultPrice && req.DefaultPrice != nil) || (req.ClearWeight && req.Weight != nil) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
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
	if hasBundleConfig(req.BundleConfig) {
		if !s.purchaseReads(e.ProjectID, "").Bundles {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		e.BundleConfig = req.BundleConfig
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
	var withdrawReceipts []presentationcontract.TargetWithdrawReceipt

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
		if len(req.Description) > 0 {
			description, err := mergeProductDescription(locked.Description, req.Description)
			if err != nil {
				return err
			}
			e.Description = description
		}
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

		if xerr := s.recordProductEditTx(ctx, tx, locked, e); xerr != nil {
			return xerr
		}
		if xerr := s.recordChangesTx(ctx, tx, productChangeInput(e, masterdataenums.ActionUpdate,
			masterdataenums.OriginProduct, req.OperatorID, before, productChangeSnapshot(e))); xerr != nil {
			return xerr
		}
		if _, xerr := s.recalcAutoTagsTx(ctx, tx, e.ProjectID); xerr != nil {
			return xerr
		}
		if strings.TrimSpace(req.TargetSitesPresent) == "1" && s.targets != nil {
			var terr error
			withdrawReceipts, terr = s.targets.ReplaceTargetsTx(ctx, tx, e.ProjectID, productcontract.EntityTypeProduct, e.ID, utils.MergeTrimmed("", req.TargetSiteIDs))
			return terr
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if len(withdrawReceipts) > 0 && s.targets != nil {
		if werr := s.targets.FinalizeWithdrawReceipts(ctx, e.ProjectID, withdrawReceipts); werr != nil {
			logger.Scene("product").With("projectId", e.ProjectID).With("productId", e.ID).
				Error(werr, "更新商品已提交，但撤回物理清理失败（回执保持 pending 待重试）")
		}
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
	rows, err := s.m.List(ctx, productListFilterOf(req), paging.Size, paging.Offset)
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

// productListFilterOf 把列表请求收敛成 model 的过滤条件；关键词与多值筛选项在这里统一去空白去重。
func productListFilterOf(req *productdto.ListReq) productmodel.ProductListFilter {
	if req == nil {
		return productmodel.ProductListFilter{}
	}
	return productmodel.ProductListFilter{
		Order:       req.Sort,
		ProjectID:   req.ProjectID,
		Keyword:     strings.TrimSpace(req.Keyword),
		Statuses:    utils.MergeTrimmed(req.Status, req.Statuses, utils.ManyFirst()),
		CategoryIDs: utils.MergeTrimmed(req.CategoryID, req.CategoryIDs, utils.ManyFirst()),
		BrandIDs:    utils.MergeTrimmed(req.BrandID, req.BrandIDs, utils.ManyFirst()),
		TagIDs:      utils.MergeTrimmed(req.TagID, req.TagIDs, utils.ManyFirst()),
		AttrKey:     strings.TrimSpace(req.AttrKey),
		AttrValue:   strings.TrimSpace(req.AttrValue),
		IDs:         req.IDs,
	}
}

func (s *Service) CountProducts(ctx context.Context, req *productdto.ListReq) (n int64, err error) {
	if req == nil {
		return 0, productenums.Err(productenums.ErrInvalidParam)
	}
	return s.m.Count(ctx, productListFilterOf(req))
}

// ProductStatusCounts 按状态聚合当前筛选下的商品数，供列表页状态 Tab 角标使用。
// 「全部」不限状态：同一份条件里只把 Status / Statuses 清掉，分类/品牌/标签/关键词照旧。
func (s *Service) ProductStatusCounts(ctx context.Context, req *productdto.ListReq) (map[string]int64, error) {
	if req == nil {
		return map[string]int64{}, nil
	}
	filter := productListFilterOf(req)
	if filter.ProjectID == "" {
		// 与 QueryProducts 一致：没有工程上下文时不给聚合，直接返回空计数。
		return map[string]int64{"": 0}, nil
	}
	filter.Status = ""
	filter.Statuses = nil
	counts, err := s.m.CountByStatus(ctx, filter)
	if err != nil {
		return nil, err
	}
	var total int64
	for _, n := range counts {
		total += n
	}
	counts[""] = total
	return counts, nil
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
		// 被套装引用或已有调价历史时拒删（防裸 PG 外键报错），给出明确业务错误。
		if bundles, berr := s.m.BundlesReferencingProductTx(ctx, tx, e.ProjectID, e.ID); berr != nil {
			return berr
		} else if len(bundles) > 0 {
			return productenums.Err(productenums.ErrProductInBundle)
		}
		if hasAdj, herr := s.m.HasPriceAdjustmentItemsTx(ctx, tx, []string{e.ID}); herr != nil {
			return herr
		} else if hasAdj {
			return productenums.Err(productenums.ErrProductInUse)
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
		if rerr := s.m.DeleteRatingsByProductsTx(ctx, tx, []string{e.ID}); rerr != nil {
			return rerr
		}
		if derr := s.m.DeleteTx(ctx, tx, req.ID); derr != nil {
			if isProductDeleteConflict(derr) {
				return productenums.Err(productenums.ErrProductInUse)
			}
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

func isProductDeleteConflict(err error) bool {
	if database.IsForeignKeyViolation(err) {
		return true
	}
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "append-only") || strings.Contains(msg, "append_only")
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
	edits := productEdits{}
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
		next := *ref
		next.RelatedIDs = orIDList(after)
		if uerr := s.m.UpdateRelatedIDsTx(ctx, tx, projectID, ref.ID, next.RelatedIDs); uerr != nil {
			return uerr
		}
		if err := edits.add(ctx, ref, &next, ""); err != nil {
			return err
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
	return s.m.AppendEditsTx(ctx, tx, projectID, edits)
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
	msg := err.Error()
	if strings.Contains(msg, "uq_products_project_sku_code") {
		return productenums.Err(productenums.ErrContainerSKUTaken)
	}
	if strings.Contains(msg, "uq_products_project_slug") {
		return productenums.Err(productenums.ErrSlugTaken)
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
	if len(req.CustomAttributes) == 0 {
		e.CustomAttributes = locked.CustomAttributes
	}
	if !hasBundleConfig(req.BundleConfig) {
		e.BundleConfig = locked.BundleConfig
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

func (s *Service) resolveRelatedIDs(ctx context.Context, projectID, selfID string, ids []string) (out []string, err error) {
	out = []string{}
	if len(ids) == 0 {
		return out, nil
	}
	seen := make(map[string]bool, len(ids))
	dedup := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		dedup = append(dedup, id)
	}
	if len(dedup) == 0 {
		return out, nil
	}

	rows, lerr := s.m.ListIDFactsByIDs(ctx, dedup, projectID)
	if lerr != nil {
		return nil, lerr
	}
	byID := make(map[string]*productmodel.ProductEntity, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		byID[r.ID] = r
	}
	var selfRefs, missing, crossProject, unresolved []string
	for _, id := range dedup {
		if selfID != "" && id == selfID {
			selfRefs = append(selfRefs, id)
			continue
		}
		row, ok := byID[id]
		if !ok {

			unresolved = append(unresolved, id)
			continue
		}
		if projectID != "" && row.ProjectID != projectID {

			crossProject = append(crossProject, id+"@"+row.ProjectID)
			continue
		}
		out = append(out, id)
	}

	if len(unresolved) > 0 {
		owners, oerr := s.lookupRelatedOwners(ctx, unresolved)
		if oerr != nil {
			return nil, oerr
		}
		for _, id := range unresolved {
			if owner, ok := owners[id]; ok {
				crossProject = append(crossProject, id+"@"+owner)
				continue
			}
			missing = append(missing, id)
		}
	}
	if len(selfRefs)+len(missing)+len(crossProject) == 0 {
		return out, nil
	}

	parts := make([]string, 0, 3)
	if len(selfRefs) > 0 {
		parts = append(parts, i18n.ErrorDetail(productenums.DetailRelatedSelfReference,
			"n", strconv.Itoa(len(selfRefs)), "ids", strings.Join(selfRefs, ", ")))
	}
	if len(missing) > 0 {
		parts = append(parts, i18n.ErrorDetail(productenums.DetailRelatedMissing,
			"n", strconv.Itoa(len(missing)), "ids", strings.Join(missing, ", ")))
	}
	if len(crossProject) > 0 {
		parts = append(parts, i18n.ErrorDetail(productenums.DetailRelatedCrossProject,
			"n", strconv.Itoa(len(crossProject)), "ids", strings.Join(crossProject, "；")))
	}
	return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrRelatedInvalid), i18n.JoinErrorDetails(parts...))
}

func (s *Service) lookupRelatedOwners(ctx context.Context, ids []string) (owners map[string]string, err error) {
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	scope, serr := s.crossProjectRefScope(ctx)
	if serr != nil {
		return nil, serr
	}
	return s.m.LookupIDOwners(ctx, scope, ids)
}

func (s *Service) attributeRespByProduct(ctx context.Context, projectID string, products []*productmodel.ProductEntity) (out map[string][]*productdto.AttributeResp, err error) {
	out = map[string][]*productdto.AttributeResp{}
	idSet := map[string]bool{}
	for _, p := range products {
		for _, id := range decodeStrings(p.AttributeIDs) {
			idSet[id] = true
		}
	}
	if len(idSet) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	rows, lerr := s.m.ListAttributesByIDs(ctx, ids, projectID)
	if lerr != nil {
		return nil, lerr
	}
	byID := make(map[string]*productdto.AttributeResp, len(rows))
	for _, r := range rows {
		byID[r.ID] = toAttributeResp(r)
	}
	for _, p := range products {
		refs := decodeStrings(p.AttributeIDs)
		if len(refs) == 0 {
			continue
		}
		items := make([]*productdto.AttributeResp, 0, len(refs))
		for _, id := range refs {
			if a, ok := byID[id]; ok {
				items = append(items, a)
			}
		}
		if len(items) > 0 {
			out[p.ID] = items
		}
	}
	return out, nil
}

func (s *Service) toResp(ctx context.Context, e *productmodel.ProductEntity) (res *productdto.ProductResp, err error) {
	variants, err := s.m.ListVariants(ctx, e.ID)
	if err != nil {
		return nil, err
	}
	resp := s.toListResp(e)
	resp.ImageAlts = decodeStrings(e.ImageAlts)
	resp.Description = json.Or(e.Description, "{}")
	resp.DescriptionMode, resp.DescriptionBlockID = descriptionBinding(e.Description)
	if e.Status == productenums.StatusDraft {
		resp.DraftRevision = draftRevision(e)
	}
	resp.Subtitle = e.Subtitle
	resp.Unit = e.Unit
	resp.Weight = e.Weight
	resp.SEOTitle = e.SEOTitle
	resp.SEODescription = e.SEODescription
	resp.AttributeIDs = decodeStrings(e.AttributeIDs)
	resp.CategoryIDs = decodeStrings(e.CategoryIDs)
	if e.PrimaryCategoryID != nil {
		resp.PrimaryCategoryID = *e.PrimaryCategoryID
	}
	resp.TagIDs = decodeStrings(e.TagIDs)
	if e.PublishedAt != nil {
		if e.PublishedAt != nil {
			resp.PublishedAt = utils.NewJSONTime(*e.PublishedAt)
		}
	}
	resp.RelatedIDs = decodeStrings(e.RelatedIDs)

	resp.SKUCode = e.SKUCode
	resp.ProductType = e.ProductType
	resp.CustomAttributes = json.Or(e.CustomAttributes, "[]")
	resp.BundleConfig = json.Or(e.BundleConfig, "{}")
	resp.DefaultPrice = e.DefaultPrice
	resp.DefaultImage = mediaURL(e.DefaultImage)
	resp.Metadata = json.Or(e.Metadata, "{}")
	if e.BrandID != nil {
		resp.BrandID = *e.BrandID
	}
	if e.ExtraBlockID != nil {
		resp.ExtraBlockID = *e.ExtraBlockID
	}
	for _, v := range variants {
		resp.Variants = append(resp.Variants, toVariantResp(v))
	}

	if err := s.fillVariantAvailability(ctx, resp.ProjectID, resp.Variants); err != nil {
		return nil, err
	}

	s.fillProductStock(ctx, resp.ProjectID, []*productdto.ProductResp{resp})

	if groups, aerr := s.attributeRespByProduct(ctx, e.ProjectID, []*productmodel.ProductEntity{e}); aerr != nil {
		return nil, aerr
	} else {
		resp.Attributes = groups[e.ID]
	}
	applyPriceRange(resp, variants)

	if rerr := s.fillRelated(ctx, resp, e); rerr != nil {
		return nil, rerr
	}
	return resp, nil
}

func (s *Service) fillProductStock(ctx context.Context, projectID string, resps []*productdto.ProductResp) {
	if s.invSvc == nil || len(resps) == 0 || strings.TrimSpace(projectID) == "" {
		return
	}
	ids := make([]string, 0, len(resps))
	for _, r := range resps {
		if r != nil && r.ID != "" {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	rows, err := s.invSvc.WarehouseStocksByProducts(ctx, projectID, ids)
	if err != nil {

		logger.SceneCtx("product", ctx).With("project", projectID).With("products", len(ids)).
			Error(err, "商品库存投影读取失败（库存列按空值显示；显示口径见 DEC-02）")

		for _, resp := range resps {
			if resp != nil {
				resp.StockUnknown = true
			}
		}
		return
	}
	byProduct := make(map[string][]inventorycontract.ProductWarehouseStock, len(ids))
	for _, row := range rows {
		byProduct[row.ProductID] = append(byProduct[row.ProductID], row)
	}
	for _, resp := range resps {
		if resp == nil {
			continue
		}
		items := byProduct[resp.ID]
		if len(items) == 0 {
			resp.StockState = productenums.StockStateNone
			continue
		}
		state, total := aggregateStockState(items)
		resp.StockState = state
		if state == productenums.StockStateTracked {
			resp.StockTotal = total
		}
		resp.StockWarehouses = warehouseStockRows(items)
		// 详情页变体表的「成本价」按 SKU 的库存成本回填：库存在库存模块，商品侧只知道 SKU。
		costBySKU := make(map[string]*float64, len(items))
		for _, item := range items {
			if item.CostPrice != nil && costBySKU[item.SKUCode] == nil {
				costBySKU[item.SKUCode] = item.CostPrice
			}
		}
		for _, v := range resp.Variants {
			if v == nil || v.CostPrice != nil {
				continue
			}
			if cost, ok := costBySKU[v.SKUCode]; ok {
				v.CostPrice = cost
			}
		}
	}
}

func aggregateStockState(rows []inventorycontract.ProductWarehouseStock) (state string, total int) {
	if len(rows) == 0 {
		return productenums.StockStateNone, 0
	}
	for _, r := range rows {
		if !r.TrackQuantity {
			return productenums.StockStateInfinite, 0
		}
		total += r.Quantity
	}
	return productenums.StockStateTracked, total
}

func warehouseStockRows(rows []inventorycontract.ProductWarehouseStock) []*productdto.ProductWarehouseStockResp {
	order := make([]string, 0, len(rows))
	grouped := make(map[string][]inventorycontract.ProductWarehouseStock, len(rows))
	for _, r := range rows {
		if _, ok := grouped[r.WarehouseID]; !ok {
			order = append(order, r.WarehouseID)
		}
		grouped[r.WarehouseID] = append(grouped[r.WarehouseID], r)
	}
	out := make([]*productdto.ProductWarehouseStockResp, 0, len(order))
	for _, id := range order {
		items := grouped[id]
		state, total := aggregateStockState(items)
		row := &productdto.ProductWarehouseStockResp{WarehouseID: id, State: state}
		for _, it := range items {
			if row.WarehouseCode == "" {
				row.WarehouseCode, row.WarehouseName = it.WarehouseCode, it.WarehouseName
			}
			if row.SKUCode == "" {
				row.SKUCode = it.SKUCode
			}
			if row.CostPrice == nil {
				row.CostPrice = it.CostPrice
			}
		}
		if state == productenums.StockStateTracked {
			row.TrackQuantity = true
			row.Quantity = total
		}
		out = append(out, row)
	}
	return out
}

func (s *Service) fillRelated(ctx context.Context, resp *productdto.ProductResp, e *productmodel.ProductEntity) (err error) {
	ids := decodeStrings(e.CategoryIDs)
	if len(ids) > 0 {
		rows, cerr := s.m.ListCategoriesByIDs(ctx, ids, e.ProjectID)
		if cerr != nil {
			return cerr
		}
		byID := make(map[string]*productmodel.ProductCategoryEntity, len(rows))
		for _, row := range rows {
			byID[row.ID] = row
		}
		for _, id := range ids {
			if row, ok := byID[id]; ok {
				resp.Categories = append(resp.Categories, toCategoryResp(row))
			}
		}
	}
	if e.BrandID != nil && strings.TrimSpace(*e.BrandID) != "" {
		if row, berr := s.m.GetBrand(ctx, *e.BrandID, e.ProjectID); berr == nil {
			resp.Brand = toBrandResp(row)
		}
	}
	tagIDs := decodeStrings(e.TagIDs)
	if len(tagIDs) > 0 {
		rows, terr := s.m.ListTagsByIDs(ctx, tagIDs, e.ProjectID)
		if terr != nil {
			return terr
		}
		byID := make(map[string]*productmodel.ProductTagEntity, len(rows))
		for _, row := range rows {
			byID[row.ID] = row
		}
		for _, id := range tagIDs {
			if row, ok := byID[id]; ok {
				resp.Tags = append(resp.Tags, toTagResp(row))
			}
		}
	}
	return nil
}

func (s *Service) toListResp(e *productmodel.ProductEntity) *productdto.ProductResp {
	resp := &productdto.ProductResp{
		ID: e.ID, ProjectID: e.ProjectID, Name: e.Name, Slug: e.Slug,

		SKUCode: e.SKUCode, ProductType: e.ProductType,

		DefaultPrice: e.DefaultPrice, DefaultImage: mediaURL(e.DefaultImage),
		Status: e.Status, Sort: e.Sort, Images: mediaURLs(decodeStrings(e.Images)),
		ImageAlts: decodeStrings(e.ImageAlts), AttributeIDs: decodeStrings(e.AttributeIDs),
		CategoryIDs: decodeStrings(e.CategoryIDs), TagIDs: decodeStrings(e.TagIDs),
		CreatedAt: utils.NewJSONTime(e.CreatedAt), UpdatedAt: utils.NewJSONTime(e.UpdatedAt),
	}
	if e.PrimaryCategoryID != nil {
		resp.PrimaryCategoryID = *e.PrimaryCategoryID
	}
	if e.BrandID != nil {
		resp.BrandID = *e.BrandID
	}
	if e.ExtraBlockID != nil {
		resp.ExtraBlockID = *e.ExtraBlockID
	}
	if len(resp.Images) == 0 {
		resp.Images = []string{}
	}
	return resp
}

func applyPriceRange(resp *productdto.ProductResp, variants []*productmodel.VariantEntity) {
	resp.VariantCount = len(variants)
	if len(variants) == 0 {
		return
	}

	summary := summarizeVariantPrices(variants, false)
	if !summary.HasAny {
		return
	}
	resp.PriceMin, resp.PriceMax = summary.MinPrice, summary.MaxPrice
}

func variantSKULines(v *productmodel.VariantEntity) []productdto.VariantSKULineResp {
	lines := productmodel.DecodeSKULines(v.SKULines)
	skuLines := make([]productdto.VariantSKULineResp, 0, len(lines))
	for _, l := range lines {
		skuLines = append(skuLines, productdto.VariantSKULineResp{SKUCode: l.SKUCode, Qty: l.Qty})
	}
	return skuLines
}

func toVariantResp(v *productmodel.VariantEntity) *productdto.VariantResp {
	nextEnabled := "1"
	if v.Enabled {
		nextEnabled = "0"
	}
	lines := variantSKULines(v)
	binding := productdto.VariantStockBindingResp{Managed: len(lines) > 0, Composite: len(lines) > 1}
	if len(lines) == 1 {
		binding.VariantSKULineResp = lines[0]
	} else if len(lines) == 0 {
		binding.Qty = 1
	}
	return &productdto.VariantResp{
		StockBinding: binding,
		ID:           v.ID, ProductID: v.ProductID, SKUCode: v.SKUCode, Barcode: v.Barcode,
		Price: v.Price, ComparePrice: v.ComparePrice,
		Image: v.Image, OptionValues: json.Or(v.OptionValues, "{}"),
		SKULines:   lines,
		StockLimit: v.StockLimit,
		Enabled:    v.Enabled, NextEnabled: nextEnabled, Sort: v.Sort,
		CreatedAt: utils.NewJSONTime(v.CreatedAt), UpdatedAt: utils.NewJSONTime(v.UpdatedAt),
	}
}

func productChangeSnapshot(e *productmodel.ProductEntity) masterdatacontract.FieldSnapshot {
	if e == nil {
		return nil
	}
	return masterdatacontract.NewSnapshot(
		"name", e.Name,
		"slug", e.Slug,
		"status", e.Status,
		"default_price", masterdatacontract.FormatPricePtr(e.DefaultPrice),
		"brand_id", masterdatacontract.FormatStringPtr(e.BrandID),
	)
}

func variantChangeSnapshot(v *productmodel.VariantEntity, ref *productcontract.WarehouseRef) masterdatacontract.FieldSnapshot {
	if v == nil {
		return nil
	}
	snap := masterdatacontract.NewSnapshot(
		"sku_code", v.SKUCode,
		"barcode", v.Barcode,
		"price", masterdatacontract.FormatPrice(v.Price),
		"compare_price", masterdatacontract.FormatPricePtr(v.ComparePrice),
		"sku_lines", masterdatacontract.FormatJSON(v.SKULines),
		"enabled", masterdatacontract.FormatBool(v.Enabled),
		"option_values", masterdatacontract.FormatJSON(v.OptionValues),
	)
	if ref != nil {
		snap["home_warehouse_id"] = ref.ID
		snap["home_warehouse_code"] = ref.Code
	}
	return snap
}

func (s *Service) recordChangesTx(ctx context.Context, tx *gorm.DB, inputs ...*masterdatacontract.ChangeInput) (err error) {
	if len(inputs) == 0 {
		return nil
	}
	return s.changes.RecordChangesTx(ctx, tx, inputs)
}

func productChangeInput(e *productmodel.ProductEntity, action, origin, operator string,
	before, after masterdatacontract.FieldSnapshot) *masterdatacontract.ChangeInput {
	if e == nil {
		return nil
	}
	return &masterdatacontract.ChangeInput{
		ProjectID: e.ProjectID, EntityType: masterdataenums.EntityProduct,
		EntityID: e.ID, EntityLabel: e.Name,
		Action: action, Origin: origin, OperatorID: operator,
		Before: before, After: after,
	}
}

func variantChangeInput(projectID string, v *productmodel.VariantEntity, action, origin, operator string,
	before, after masterdatacontract.FieldSnapshot) *masterdatacontract.ChangeInput {
	if v == nil {
		return nil
	}
	return &masterdatacontract.ChangeInput{
		ProjectID: projectID, EntityType: masterdataenums.EntityProductVariant,
		EntityID: v.ID, EntityLabel: v.SKUCode,
		Action: action, Origin: origin, OperatorID: operator,
		Before: before, After: after,
	}
}
