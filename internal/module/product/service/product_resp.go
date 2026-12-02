package productservice

import (
	"context"
	"fmt"
	inventorycontract "go_wp/internal/module/inventory/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	"strconv"
	"strings"
)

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

		SKUCode: e.SKUCode,

		DefaultPrice: e.DefaultPrice, DefaultImage: e.DefaultImage,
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

func toVariantResp(v *productmodel.VariantEntity) *productdto.VariantResp {
	lines := productmodel.DecodeSKULines(v.SKULines)
	skuLines := make([]productdto.VariantSKULineResp, 0, len(lines))
	for _, l := range lines {
		skuLines = append(skuLines, productdto.VariantSKULineResp{SKUCode: l.SKUCode, Qty: l.Qty})
	}
	return &productdto.VariantResp{
		ID: v.ID, ProductID: v.ProductID, SKUCode: v.SKUCode, Barcode: v.Barcode,
		Price: v.Price, ComparePrice: v.ComparePrice,
		Image: v.Image, OptionValues: json.Or(v.OptionValues, "{}"),
		SKULines: skuLines,
		Enabled:  v.Enabled, Sort: v.Sort,
		CreatedAt: utils.NewJSONTime(v.CreatedAt), UpdatedAt: utils.NewJSONTime(v.UpdatedAt),
	}
}
