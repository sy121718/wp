package productservice

import (
	"context"

	productdto "go_wp/internal/module/product/dto"
)

// ProductEditPageResp 一次取齐编辑页全部事实（含套装明细与候选、SKU 候选）。
func (s *Service) ProductEditPageResp(ctx context.Context, projectID, productID string) (*productdto.EditPageResp, error) {
	product, err := s.Get(ctx, &productdto.GetReq{ProjectID: projectID, ID: productID})
	if err != nil {
		return nil, err
	}
	facts := &productdto.EditPageResp{Product: product}
	if facts.Categories, err = s.CategoryNodes(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.Brands, err = s.CatalogBrands(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.Tags, err = s.CatalogTags(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.Attributes, err = s.CatalogAttributes(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.WarehouseOptions, err = s.CatalogWarehouses(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.WarehouseSKUOptions, err = s.CatalogWarehouseSKUs(ctx, projectID, facts.WarehouseOptions); err != nil {
		return nil, err
	}
	if facts.TplPanel, err = s.QueryDetailTemplatePanel(ctx, projectID, product.ID); err != nil {
		return nil, err
	}
	if s.invSvc != nil {
		entries, serr := s.invSvc.SKUCatalogEntries(ctx, projectID)
		if serr == nil {
			for _, e := range entries {
				facts.SKUCatalog = append(facts.SKUCatalog, &productdto.SKUCatalogEntryResp{
					SKUCode: e.SKUCode, Name: e.Name, SpecValue: e.SpecValue, Available: e.Available,
				})
			}
		}
	}
	if product.ProductType == "bundle" {
		if facts.BundleItems, err = s.BundleItems(ctx, projectID, product.ID); err != nil {
			return nil, err
		}
		if facts.BundleCandidates, err = s.BundleCandidates(ctx, projectID, product.ID); err != nil {
			return nil, err
		}
		facts.BundleRows = mergeBundleRows(facts.BundleCandidates, facts.BundleItems)
	}
	return facts, nil
}

// mergeBundleRows 把候选商品与现有明细合并成编辑表的行（已选行带出数量）。
func mergeBundleRows(cands []*productdto.BundleCandidateResp, items []*productdto.BundleItemResp) []*productdto.BundleRowResp {
	byProduct := map[string]*productdto.BundleItemResp{}
	for _, it := range items {
		byProduct[it.ItemProductID] = it
	}
	out := make([]*productdto.BundleRowResp, 0, len(cands))
	for _, c := range cands {
		row := &productdto.BundleRowResp{ProductID: c.ID, Name: c.Name, MinQty: 1, DefaultQty: 1}
		if cur, ok := byProduct[c.ID]; ok {
			row.Selected = true
			row.MinQty = cur.MinQty
			row.DefaultQty = cur.DefaultQty
			row.MaxQty = cur.MaxQty
			row.HasMaxQty = cur.HasMaxQty
		}
		out = append(out, row)
	}
	return out
}
