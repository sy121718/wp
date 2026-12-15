package productservice

import (
	"context"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// fillProductPageViews 给列表行补「近 30 天商品详情页浏览量（PV/UV）」。
// 读的是 analytics 的 page_views，通过 presentation 的实例 URLPath 把商品映射到访问路径；
// 未接线或查询失败时保持 0 值，不影响列表主链。
func (s *Service) fillProductPageViews(ctx context.Context, projectID string, items []*productdto.ProductResp) {
	if s.pathViews == nil || s.presentations == nil || len(items) == 0 {
		return
	}
	instances, err := s.presentations.List(ctx, &presentationdto.ListReq{
		ProjectID: projectID, EntityType: productcontract.EntityTypeProduct,
	})
	if err != nil {
		return
	}
	wantIDs := make(map[string]struct{}, len(items))
	for _, it := range items {
		if it != nil && it.ID != "" {
			wantIDs[it.ID] = struct{}{}
		}
	}
	// 一个商品可能有多条实例路径（多语言）；仅汇总当前页商品路径，避免超出 PathViews 200 条上限被截断归零。
	pathsByProduct := make(map[string][]string, len(items))
	paths := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, in := range instances {
		if in == nil || in.EntityID == "" || in.URLPath == "" || seen[in.URLPath] {
			continue
		}
		if _, ok := wantIDs[in.EntityID]; !ok {
			continue
		}
		seen[in.URLPath] = true
		pathsByProduct[in.EntityID] = append(pathsByProduct[in.EntityID], in.URLPath)
		paths = append(paths, in.URLPath)
	}
	if len(paths) == 0 {
		return
	}
	resp, err := s.pathViews.PathViews(ctx, &analyticsdto.PathViewsReq{ProjectID: projectID, Paths: paths})
	if err != nil || resp == nil {
		return
	}
	for _, it := range items {
		if it == nil {
			continue
		}
		var views, visitors int64
		for _, p := range pathsByProduct[it.ID] {
			if c, ok := resp.Paths[p]; ok {
				views += c.Views
				if c.Visitors > visitors {
					visitors = c.Visitors
				}
			}
		}
		it.PageViews, it.Visitors = views, visitors
	}
}

var _ analyticscontract.PathViewReader // 编译期确认端口类型可被引用（由 Service.Link 注入实现）
