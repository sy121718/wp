package productservice

import (
	"context"
	"fmt"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/pagination"
	"strings"
)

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
