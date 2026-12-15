package feature

import (
	"context"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
)

func TestBulkUpdateVariantPricesRejectsForeignVariant(t *testing.T) {
	f := newCrossRefFixture(t)
	if f == nil {
		return
	}
	ownProduct := f.mkProduct(t, f.projectID, "本工程商品", "bulk-own")
	foreignProduct := f.mkProduct(t, f.otherProjectID, "对端商品", "bulk-foreign")
	otherOwnProduct := f.mkProduct(t, f.projectID, "本工程另一商品", "bulk-other-own")

	ownVariant := ownProduct.Variants[0].ID
	foreignVariant := foreignProduct.Variants[0].ID
	var ownBefore, foreignBefore productmodel.VariantEntity
	if err := f.db.First(&ownBefore, "id = ?", ownVariant).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.First(&foreignBefore, "id = ?", foreignVariant).Error; err != nil {
		t.Fatal(err)
	}

	// 混入跨工程变体：整事务拒绝，本工程变体也不得被部分写入。
	err := f.svc.BulkUpdateVariantPrices(context.Background(), &productdto.BulkVariantPriceReq{
		ProjectID: f.projectID, ProductID: ownProduct.ID,
		VariantIDs: []string{ownVariant, foreignVariant}, Price: 12.5,
	})
	if err == nil {
		t.Fatal("混入跨工程变体必须整事务拒绝")
	}
	var ownAfter, foreignAfter productmodel.VariantEntity
	if err := f.db.First(&ownAfter, "id = ?", ownVariant).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.First(&foreignAfter, "id = ?", foreignVariant).Error; err != nil {
		t.Fatal(err)
	}
	if ownAfter.Price != ownBefore.Price {
		t.Fatalf("拒绝后本工程变体不应被写入: before=%v after=%v", ownBefore.Price, ownAfter.Price)
	}
	if foreignAfter.Price != foreignBefore.Price {
		t.Fatalf("对端工程变体价格不应被修改: before=%v after=%v", foreignBefore.Price, foreignAfter.Price)
	}

	// 变体属于同工程另一商品，但不属于请求声明的 ProductID：同样拒绝。
	err = f.svc.BulkUpdateVariantPrices(context.Background(), &productdto.BulkVariantPriceReq{
		ProductID: otherOwnProduct.ID, VariantIDs: []string{ownVariant}, Price: 9.9,
	})
	if err == nil {
		t.Fatal("变体不属于请求声明的商品时必须拒绝")
	}
}
