package productservice

import (
	"context"
	"fmt"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	productdto "go_wp/internal/module/product/dto"
)

type pvPresentationStub struct {
	presentationcontract.PresentationService
	list []*presentationdto.InstanceResp
}

func (s *pvPresentationStub) List(_ context.Context, _ *presentationdto.ListReq) ([]*presentationdto.InstanceResp, error) {
	return s.list, nil
}

type pvAnalyticsStub struct {
	analyticscontract.PathViewReader
	lastPaths []string
	counts    map[string]analyticsdto.PathCount
}

func (s *pvAnalyticsStub) PathViews(_ context.Context, req *analyticsdto.PathViewsReq) (*analyticsdto.PathViewsResp, error) {
	s.lastPaths = append([]string(nil), req.Paths...)
	out := make(map[string]analyticsdto.PathCount, len(req.Paths))
	for _, p := range req.Paths {
		if c, ok := s.counts[p]; ok {
			out[p] = c
		}
	}
	return &analyticsdto.PathViewsResp{Paths: out}, nil
}

func TestFillProductPageViewsFiltersCurrentPageItems(t *testing.T) {
	// 构造 250 个发布实例（超过 200 条批处理上限），把当前页商品放在尾部 #245。
	instances := make([]*presentationdto.InstanceResp, 0, 250)
	for i := 0; i < 250; i++ {
		instances = append(instances, &presentationdto.InstanceResp{
			EntityID: fmt.Sprintf("prod-%03d", i),
			URLPath:  fmt.Sprintf("/p/prod-%03d", i),
		})
	}
	pv := &pvAnalyticsStub{
		counts: map[string]analyticsdto.PathCount{
			"/p/prod-245": {Path: "/p/prod-245", Views: 42, Visitors: 19},
		},
	}
	svc := &Service{
		presentations: &pvPresentationStub{list: instances},
		pathViews:     pv,
	}
	items := []*productdto.ProductResp{{ID: "prod-245"}}
	svc.fillProductPageViews(context.Background(), "proj-1", items)

	if len(pv.lastPaths) != 1 || pv.lastPaths[0] != "/p/prod-245" {
		t.Fatalf("应只查询当前页商品路径，实际传入 Paths=%v", pv.lastPaths)
	}
	if items[0].PageViews != 42 || items[0].Visitors != 19 {
		t.Fatalf("期望 PV=42 UV=19，实际 PV=%d UV=%d", items[0].PageViews, items[0].Visitors)
	}
}
