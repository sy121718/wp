package productservice

import (
	"context"
	"strings"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
)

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
