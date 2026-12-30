package feature

import (
	"context"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
)

type stubAvailabilityPort struct {
	inventorycontract.ProductStockPort
	data  map[string]int
	calls []string
}

func (s *stubAvailabilityPort) AvailableBySKU(_ context.Context, projectID string, codes []string) ([]*inventorycontract.SKUAvailability, error) {
	s.calls = append(s.calls, projectID)
	out := make([]*inventorycontract.SKUAvailability, 0, len(codes))
	for _, code := range codes {
		if n, ok := s.data[code]; ok {
			out = append(out, &inventorycontract.SKUAvailability{SKUCode: code, Known: true, Available: n})
		}
	}
	return out, nil
}

func TestVariantAvailabilitiesLookup(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	pid := f.createProduct(t, "夏季衬衫", "summer-shirt", "", 99, 199)
	detail, derr := f.products.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: pid})
	if derr != nil {
		t.Fatalf("读商品失败: %v", derr)
	}
	if len(detail.Variants) < 2 {
		t.Fatalf("夹具应建出 2 个变体，实际 %d", len(detail.Variants))
	}
	v1, v2 := detail.Variants[0].ID, detail.Variants[1].ID

	got, err := f.products.VariantAvailabilities(ctx, f.projectID, []string{v1})
	if err != nil {
		t.Fatalf("端口未注入不该报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("端口未注入应返回空结果，实际 %+v", got)
	}

	if _, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{
		ProjectID: f.projectID, ID: v1, SKULines: []productdto.SKULineReq{
			{SKUCode: "SHIRT", Qty: 2}, {SKUCode: "BAG", Qty: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}
	port := &stubAvailabilityPort{data: map[string]int{"SHIRT": 15, "BAG": 17}}
	f.products.Link(productservice.ProductLinkDeps{Inventory: port})
	got, err = f.products.VariantAvailabilities(ctx, f.projectID, []string{v1, v1, " ", v2, "does-not-exist"})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if got[v1] != 7 {
		t.Fatalf("v1 可用量应为 7，实际 %+v", got)
	}
	if len(port.calls) != 1 {
		t.Fatalf("同一工程的多个变体应合并成一次查询，实际 %d 次（%+v）", len(port.calls), port.calls)
	}
	if port.calls[0] != f.projectID {
		t.Fatalf("应按变体反查到的工程查询，期望 %s，实际 %q", f.projectID, port.calls[0])
	}

	if _, ok := got[v2]; ok {
		t.Fatalf("桩里没有的变体不该凭空出现: %+v", got)
	}
	if _, ok := got["does-not-exist"]; ok {
		t.Fatalf("未知 id 不该出现在结果里: %+v", got)
	}
}
