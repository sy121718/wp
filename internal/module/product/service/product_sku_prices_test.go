package productservice_test

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/public/test/support"
	"testing"
)

func TestPriceBySKUAtomic(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	project := uuid.NewString()
	support.SeedProjectRow(t, db, project, "整批调价")
	svc := productservice.NewService(db, listPageProjectStub{rows: []projectdto.ProjectResp{{ID: project, Name: "整批调价"}}}, stubMasterDataChanges{}, nil)
	ctx := context.Background()
	req := &productdto.PricingApplyReq{PricingRuleReq: productdto.PricingRuleReq{ProjectID: project}, OperatorID: "test"}
	for i := 1; i <= 16; i++ {
		id := seedListProduct(t, db, project, i)
		sku := fmt.Sprintf("SKU-%03d", i)
		if err := db.Exec("UPDATE products SET default_price=10 WHERE id=?", id).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO product_variants(id,product_id,sku_code,price,enabled,sort,create_time,update_time) VALUES(?,?,?,10,true,1,now(),now())", uuid.NewString(), id, sku).Error; err != nil {
			t.Fatal(err)
		}
		req.Prices = append(req.Prices, productdto.SKUPriceReq{SKU: sku, Expected: "10.00", Price: fmt.Sprintf("%d.58", i)})
	}
	assertCount := func(n int) {
		t.Helper()
		var got int
		if err := db.Raw("SELECT count(*) FROM products p JOIN product_variants v ON v.product_id=p.id WHERE p.project_id=? AND p.default_price=v.price AND v.price=10", project).Scan(&got).Error; err != nil || got != n {
			t.Fatal(err, got, n)
		}
	}
	if res, e := svc.PriceBySKU(ctx, req, true); e != nil || res.Changed != 16 {
		t.Fatal(res, e)
	}
	assertCount(16)
	for _, bad := range []productdto.SKUPriceReq{req.Prices[1], {SKU: "unknown", Expected: "10", Price: "11"}, {SKU: "SKU-016", Expected: "11", Price: "12"}, {SKU: "SKU-016", Expected: "10", Price: "11.001"}} {
		good := req.Prices[15]
		req.Prices[15] = bad
		if _, e := svc.PriceBySKU(ctx, req, false); e == nil {
			t.Fatal(bad)
		}
		req.Prices[15] = good
		assertCount(16)
	}
	if res, e := svc.PriceBySKU(ctx, req, false); e != nil || res.Changed != 16 {
		t.Fatal(res, e)
	}
	assertCount(0)
	if _, e := svc.PriceBySKU(ctx, req, false); e == nil {
		t.Fatal("旧价已变化")
	}
	var matched int
	if err := db.Raw("SELECT count(*) FROM products p JOIN product_variants v ON v.product_id=p.id WHERE p.project_id=? AND p.default_price=v.price AND v.price=p.sort+0.58", project).Scan(&matched).Error; err != nil || matched != 16 {
		t.Fatal(err, matched)
	}
}

func TestImportDraftsAtomic(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	project := uuid.NewString()
	support.SeedProjectRow(t, db, project, "导入草稿")
	svc := productservice.NewService(db, listPageProjectStub{rows: []projectdto.ProjectResp{{ID: project, Name: "导入草稿"}}}, stubMasterDataChanges{}, nil)
	ctx := context.Background()
	req := &productdto.ImportDraftsReq{ProjectID: project, OperatorID: "test"}
	for i := 1; i <= 100; i++ {
		req.Rows = append(req.Rows, productdto.DraftRowReq{Name: "手账", SKU: fmt.Sprintf("PN-%03d", i), Slug: fmt.Sprintf("pn-%03d", i), Price: "16.58"})
	}
	count := func(want int) {
		t.Helper()
		var n int
		if err := db.Raw("SELECT count(*) FROM products p JOIN product_variants v ON v.product_id=p.id WHERE p.project_id=? AND p.sku_code=v.sku_code AND p.status='draft' AND p.default_price=v.price AND v.price=16.58", project).Scan(&n).Error; err != nil || n != want {
			t.Fatal(err, n, want)
		}
	}
	if res, err := svc.ImportDrafts(ctx, req, true); err != nil || res.Created != 0 {
		t.Fatal(err, res)
	}
	count(0)
	if res, err := svc.ImportDrafts(ctx, req, false); err != nil || res.Created != 100 {
		t.Fatal(err, res)
	}
	count(100)
	req.Rows[0].SKU = "FRESH"
	req.Rows[0].Slug = "fresh"
	for _, preview := range []bool{true, false} {
		if _, err := svc.ImportDrafts(ctx, req, preview); err == nil {
			t.Fatal("冲突应整批拒绝")
		}
	}
	count(100)
}
