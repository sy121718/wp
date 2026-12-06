package productservice

import (
	"context"
	"errors"
	"fmt"
	mailcontract "go_wp/internal/module/mail/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"gorm.io/gorm"
	"strings"
)

func (s *Service) CatalogWarehouses(ctx context.Context, projectID string) ([]productdto.WarehouseOptionResp, error) {
	if s.pageWarehouses == nil || projectID == "" {
		return []productdto.WarehouseOptionResp{}, nil
	}
	return s.pageWarehouses.WarehouseOptions(ctx, projectID)
}

func (s *Service) CatalogWarehouseSKUs(ctx context.Context, projectID string, warehouses []productdto.WarehouseOptionResp) ([]productdto.WarehouseSKUGroupResp, error) {
	if s.pageWarehouses == nil || projectID == "" {
		return []productdto.WarehouseSKUGroupResp{}, nil
	}
	return s.pageWarehouses.WarehouseSKUOptions(ctx, projectID, warehouses)
}

func (s *Service) CatalogEntityTemplates(ctx context.Context, projectID string) (*productdto.EntityTemplateCatalogResp, error) {
	result := &productdto.EntityTemplateCatalogResp{Items: []productdto.EntityTemplateOptionResp{}}
	if s.pageTemplates == nil || projectID == "" {
		return result, nil
	}
	result.Available = true
	items, defaultID, err := s.pageTemplates.EntityTemplateCatalog(ctx, projectID, productcontract.EntityTypeProduct)
	if err != nil {
		return nil, err
	}
	result.Items = items
	result.DefaultID = defaultID
	return result, nil
}

func (s *Service) QueryDetailTemplatePanel(ctx context.Context, projectID, productID string) (productcontract.DetailTemplatePanelFacts, error) {
	if s.pageDetailTemplates == nil {
		return productcontract.DetailTemplatePanelFacts{}, nil
	}
	return s.pageDetailTemplates.DetailTemplatePanel(ctx, projectID, productcontract.EntityTypeProduct, productID)
}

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

func (s *Service) QueryProducts(ctx context.Context, req *productdto.ListReq) (*productdto.ProductListResp, error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	query := *req
	query.Keyword, query.Status = strings.TrimSpace(query.Keyword), strings.TrimSpace(query.Status)
	paging := pageArgs(&query)
	query.Page, query.Size = paging.Page, paging.Size
	result := &productdto.ProductListResp{Items: []*productdto.ProductResp{}, Page: query.Page, Size: query.Size}
	if query.ProjectID == "" {
		return result, nil
	}
	total, err := s.CountProducts(ctx, &query)
	if err != nil {
		return nil, err
	}
	query.Page = pagination.ClampPage(query.Page, query.Size, total)
	result.Page, result.Total = query.Page, total
	result.Items, err = s.List(ctx, &query)
	if err != nil {
		return nil, err
	}
	if err := s.fillProductListFacts(ctx, query.ProjectID, result.Items); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) fillProductListFacts(ctx context.Context, projectID string, items []*productdto.ProductResp) error {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item != nil && item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ratings, err := s.m.RatingSummariesByProducts(ctx, projectID, ids)
	if err != nil {
		return fmt.Errorf("读取商品评分汇总失败: %w", err)
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		item.Rating = ratingRespOfAgg(ratings[item.ID])
	}
	if err := s.fillProductSkuFacts(ctx, projectID, ids, items); err != nil {
		return err
	}
	return nil
}

func ratingRespOfAgg(agg productmodel.RatingAgg) *productdto.RatingResp {
	return &productdto.RatingResp{Rating: agg.Avg, RatingCount: agg.Count, HasRating: agg.Count > 0}
}

// fillProductSkuFacts 批量补列表页的「未配置 SKU」警示与合计可售。
func (s *Service) fillProductSkuFacts(ctx context.Context, projectID string, ids []string, items []*productdto.ProductResp) error {
	variants, err := s.m.ListVariantsByProductIDs(ctx, projectID, ids)
	if err != nil {
		return err
	}
	byProduct := map[string][]*productmodel.VariantEntity{}
	codes := make([]string, 0)
	seen := map[string]bool{}
	for _, v := range variants {
		if v == nil {
			continue
		}
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
		for _, l := range productmodel.DecodeSKULines(v.SKULines) {
			if !seen[strings.ToUpper(l.SKUCode)] {
				seen[strings.ToUpper(l.SKUCode)] = true
				codes = append(codes, l.SKUCode)
			}
		}
	}
	avail := map[string]int{}
	if s.invSvc != nil && len(codes) > 0 {
		if facts, ferr := s.invSvc.AvailableBySKU(ctx, projectID, codes); ferr == nil {
			for _, f := range facts {
				if f != nil {
					avail[strings.ToUpper(f.SKUCode)] = f.Available
				}
			}
		}
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		total := 0
		for _, v := range byProduct[item.ID] {
			lines := productmodel.DecodeSKULines(v.SKULines)
			if v.Enabled && len(lines) == 0 {
				item.SKUUnconfigured = true
			}
			if v.Enabled {
				total += variantAvailable(lines, avail)
			}
		}
		item.AvailableTotal = total
	}
	return nil
}

// ListProducts 列出商品（概览页枚举全量商品；走同一 List 改名以对齐端口语义）。
func (s *Service) ListProducts(ctx context.Context, req *productdto.ListReq) ([]*productdto.ProductResp, error) {
	return s.List(ctx, req)
}

// ProductOverviewFacts 按商品 ID 批量回读概览事实：当前可售聚合 + 未配置 SKU 体检。
// 走与列表页同一套可售聚合（fillProductStock），口径不分叉。
func (s *Service) ProductOverviewFacts(ctx context.Context, projectID string,
	productIDs []string) (map[string]productcontract.ProductOverviewFact, error) {
	ids := make([]string, 0, len(productIDs))
	for _, id := range productIDs {
		if v := strings.TrimSpace(id); v != "" {
			ids = append(ids, v)
		}
	}
	out := make(map[string]productcontract.ProductOverviewFact, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	size := len(ids)
	if size > maxPageSize {
		size = maxPageSize
	}
	list, err := s.List(ctx, &productdto.ListReq{ProjectID: projectID, IDs: ids, Size: size})
	if err != nil {
		return out, err
	}
	// List 只补库存状态；合计可售（按 SKU 构成）在 fillProductListFacts 里，必须一并补。
	if err := s.fillProductListFacts(ctx, projectID, list); err != nil {
		return out, err
	}
	for _, p := range list {
		if p == nil {
			continue
		}
		out[p.ID] = productcontract.ProductOverviewFact{
			ID: p.ID, Name: p.Name, AvailableTotal: p.AvailableTotal, SKUUnconfigured: p.SKUUnconfigured,
		}
	}
	return out, nil
}

// ProductCardFacts 按商品 ID 返回邮件商品卡片所需的只读事实（名称/默认价格/图片/站点内链接）。
// 价格币种由 site 主币种给出（由调用方注入 fx 读口后传入）；这里只交商品事实。
func (s *Service) ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error) {
	if s == nil || s.m == nil || strings.TrimSpace(productID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	e, err := s.m.Get(ctx, productID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return mailcontract.ProductCardFacts{}, false, nil
		}
		return mailcontract.ProductCardFacts{}, false, err
	}
	facts := mailcontract.ProductCardFacts{
		Title:    strings.TrimSpace(e.Name),
		ImageURL: strings.TrimSpace(e.DefaultImage),
	}
	if e.DefaultPrice != nil {
		facts.Price = *e.DefaultPrice
	}
	if slug := strings.TrimSpace(e.Slug); slug != "" {
		facts.URL = "/p/" + slug
	}
	return facts, true, nil
}

func (s *Service) ResolveCatalogScope(ctx context.Context, projectID string) (*productcontract.CatalogScope, error) {
	projects, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	if projects == nil {
		projects = []projectcontract.ProjectResp{}
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" && len(projects) > 0 {
		projectID = projects[0].ID
	}
	if projectID != "" {
		found := false
		for _, project := range projects {
			if project.ID == projectID {
				found = true
				break
			}
		}
		if !found {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
	}
	return &productcontract.CatalogScope{Projects: projects, ProjectID: projectID}, nil
}

func (s *Service) CatalogBrands(ctx context.Context, projectID string) ([]*productdto.BrandResp, error) {
	if projectID == "" {
		return []*productdto.BrandResp{}, nil
	}
	return s.ListBrands(ctx, &productdto.ListBrandReq{ProjectID: projectID})
}

func (s *Service) CatalogTags(ctx context.Context, projectID string) ([]*productdto.TagResp, error) {
	if projectID == "" {
		return []*productdto.TagResp{}, nil
	}
	return s.ListTags(ctx, &productdto.ListTagReq{ProjectID: projectID})
}

func (s *Service) CatalogAttributes(ctx context.Context, projectID string) ([]*productdto.AttributeResp, error) {
	if projectID == "" {
		return []*productdto.AttributeResp{}, nil
	}
	rows, err := s.m.ListAttributesByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	list := make([]*productdto.AttributeResp, 0, len(rows))
	for _, r := range rows {
		list = append(list, toAttributeResp(r))
	}
	return list, nil
}
