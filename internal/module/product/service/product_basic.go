package productservice

import (
	"context"
	"errors"
	"strings"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"gorm.io/gorm"
)

var _ productcontract.BasicProductReader = (*Service)(nil)

// GetBasic 返回单个商品的统一轻量基础投影（含基础变体与最低价格）。
func (s *Service) GetBasic(ctx context.Context, projectID, id string) (*productdto.ProductBasic, error) {
	pid := strings.TrimSpace(projectID)
	pidResolved, err := s.resolveProjectID(ctx, pid)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return nil, productenums.Err(productenums.ErrNotFound)
	}
	row, err := s.m.GetBasic(ctx, pidResolved, cleanID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, productenums.Err(productenums.ErrNotFound)
		}
		return nil, err
	}
	items, err := s.assembleBasicProducts(ctx, []*productmodel.ProductEntity{row})
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return items[0], nil
}

// ByIDs 批量读取商品轻量基础投影（空切片早退、去重、500 分片），按 productID 建 map。
func (s *Service) ByIDs(ctx context.Context, projectID string, ids []string) (map[string]*productdto.ProductBasic, error) {
	out := make(map[string]*productdto.ProductBasic)
	clean := normalizeNonEmptyTrimmed(ids)
	if len(clean) == 0 {
		return out, nil
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.m.ListBasicByIDs(ctx, pid, clean)
	if err != nil {
		return nil, err
	}
	items, err := s.assembleBasicProducts(ctx, rows)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.ID] = item
	}
	return out, nil
}

// BySKUs 按商品/变体 SKU 批量读取命中商品的轻量基础投影（按输入 SKU 键映射）。
func (s *Service) BySKUs(ctx context.Context, projectID string, skus []string) (map[string]*productdto.ProductBasic, error) {
	out := make(map[string]*productdto.ProductBasic)
	clean := normalizeNonEmptyTrimmed(skus)
	if len(clean) == 0 {
		return out, nil
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, skuToProductID, err := s.m.ListBasicBySKUs(ctx, pid, clean)
	if err != nil {
		return nil, err
	}
	items, err := s.assembleBasicProducts(ctx, rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*productdto.ProductBasic, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	for sku, productID := range skuToProductID {
		if p, ok := byID[productID]; ok {
			out[sku] = p
		}
	}
	return out, nil
}

// ListAllBasic 一次性读出当前工程全部商品的轻量基础投影，供下拉、概览与非分页场景复用。
func (s *Service) ListAllBasic(ctx context.Context, projectID string) ([]*productdto.ProductBasic, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.m.ListAllBasic(ctx, pid)
	if err != nil {
		return nil, err
	}
	return s.assembleBasicProducts(ctx, rows)
}

func (s *Service) assembleBasicProducts(ctx context.Context, rows []*productmodel.ProductEntity) ([]*productdto.ProductBasic, error) {
	if len(rows) == 0 {
		return []*productdto.ProductBasic{}, nil
	}
	pids := make([]string, 0, len(rows))
	for _, r := range rows {
		pids = append(pids, r.ID)
	}
	variants, err := s.m.ListVariantBasicByProducts(ctx, pids)
	if err != nil {
		return nil, err
	}
	variantsByProduct := make(map[string][]productdto.VariantBasic, len(rows))
	minPriceByProduct := make(map[string]float64, len(rows))
	for _, v := range variants {
		variantsByProduct[v.ProductID] = append(variantsByProduct[v.ProductID], productdto.VariantBasic{
			ID:           v.ID,
			ProductID:    v.ProductID,
			SKUCode:      v.SKUCode,
			Price:        v.Price,
			ComparePrice: v.ComparePrice,
			Image:        v.Image,
			Enabled:      v.Enabled,
			Sort:         v.Sort,
		})
		if v.Enabled && v.Price > 0 {
			if cur, ok := minPriceByProduct[v.ProductID]; !ok || v.Price < cur {
				minPriceByProduct[v.ProductID] = v.Price
			}
		}
	}
	out := make([]*productdto.ProductBasic, 0, len(rows))
	for _, r := range rows {
		minPrice := minPriceByProduct[r.ID]
		if minPrice == 0 && r.DefaultPrice != nil {
			minPrice = *r.DefaultPrice
		}
		out = append(out, &productdto.ProductBasic{
			ID:                  r.ID,
			ProjectID:           r.ProjectID,
			Name:                r.Name,
			Slug:                r.Slug,
			SKUCode:             r.SKUCode,
			Status:              r.Status,
			DefaultImage:        r.DefaultImage,
			DefaultPrice:        r.DefaultPrice,
			DefaultComparePrice: r.DefaultComparePrice,
			MinPrice:            minPrice,
			ProductType:         r.ProductType,
			Variants:            variantsByProduct[r.ID],
		})
	}
	return out, nil
}

func normalizeNonEmptyTrimmed(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, raw := range values {
		if v := strings.TrimSpace(raw); v != "" {
			out = append(out, v)
		}
	}
	return out
}
