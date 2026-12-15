package feature

import (
	"context"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	json "go_wp/pkg/jsonx"
)

// 商品列表按变体选项筛（attrKey + attrValue）：只有带该选项值的商品命中。
func TestProductListFiltersByVariantOption(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	isVariation := true
	if _, err := f.svc.CreateAttribute(ctx, &productdto.CreateAttributeReq{
		ProjectID: f.projectID, Key: "color", Name: "颜色", IsVariation: &isVariation,
		Values: []productdto.AttributeValueReq{{Key: "black", Label: "黑"}, {Key: "white", Label: "白"}},
	}); err != nil {
		t.Fatalf("建属性失败: %v", err)
	}
	price := 10.0
	black, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "黑色商品", DefaultPrice: &price})
	if err != nil {
		t.Fatalf("建黑色商品失败: %v", err)
	}
	white, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "白色商品", DefaultPrice: &price})
	if err != nil {
		t.Fatalf("建白色商品失败: %v", err)
	}
	if _, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "无选项商品", DefaultPrice: &price}); err != nil {
		t.Fatalf("建无选项商品失败: %v", err)
	}
	if _, err := f.svc.UpdateVariant(ctx, &productdto.UpdateVariantReq{
		ProjectID: f.projectID, ID: black.Variants[0].ID, OptionValues: json.RawMessage(`{"color":"black"}`),
	}); err != nil {
		t.Fatalf("写黑色选项值失败: %v", err)
	}
	if _, err := f.svc.UpdateVariant(ctx, &productdto.UpdateVariantReq{
		ProjectID: f.projectID, ID: white.Variants[0].ID, OptionValues: json.RawMessage(`{"color":"white"}`),
	}); err != nil {
		t.Fatalf("写白色选项值失败: %v", err)
	}

	hit, err := f.svc.QueryProducts(ctx, &productdto.ListReq{
		ProjectID: f.projectID, AttrKey: "color", AttrValue: "black", Page: 1, Size: 20,
	})
	if err != nil {
		t.Fatalf("按属性筛商品失败: %v", err)
	}
	if hit.Total != 1 || len(hit.Items) != 1 || hit.Items[0].ID != black.ID {
		t.Fatalf("按属性筛选应只命中黑色商品，实际 total=%d items=%d", hit.Total, len(hit.Items))
	}
	// 只给 key 不给 value 不生效：仍返回全部 3 个商品。
	all, err := f.svc.QueryProducts(ctx, &productdto.ListReq{
		ProjectID: f.projectID, AttrKey: "color", Page: 1, Size: 20,
	})
	if err != nil {
		t.Fatalf("不带属性值查询失败: %v", err)
	}
	if all.Total != 3 {
		t.Fatalf("只给 attrKey 不应过滤，实际 total=%d", all.Total)
	}
}
