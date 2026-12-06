package feature

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/rls"
)

func countProductSQLQueries(t *testing.T, db *gorm.DB, fn func()) int64 {
	t.Helper()
	var n atomic.Int64
	name := fmt.Sprintf("t66:prod:count:%s:%d", t.Name(), time.Now().UnixNano())
	if err := db.Callback().Query().Before("gorm:query").Register(name, func(_ *gorm.DB) {
		n.Add(1)
	}); err != nil {
		t.Fatalf("注册查询计数回调失败: %v", err)
	}
	defer func() {
		_ = db.Callback().Query().Remove(name)
	}()
	fn()
	return n.Load()
}

func TestProductBasicByIDsBySKUsAndEmptySliceO1SQL(t *testing.T) {
	f := newSKUFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	const total = 10
	ids := make([]string, 0, total)
	skus := make([]string, 0, total)
	for i := 0; i < total; i++ {
		sku := fmt.Sprintf("T66-BASIC-%02d", i)
		p, err := f.products.Create(ctx, &productdto.CreateReq{
			ProjectID: f.projectID,
			Name:      fmt.Sprintf("轻量投影测试品-%02d", i),
			Slug:      fmt.Sprintf("t66-basic-%02d", i),
			SKUCode:   sku,
		})
		if err != nil {
			t.Fatalf("创建商品失败: %v", err)
		}
		ids = append(ids, p.ID)
		skus = append(skus, sku)
	}

	// 1. 空切片早退不发任何 SQL。
	emptyQueries := countProductSQLQueries(t, f.db, func() {
		m1, err := f.products.ByIDs(ctx, f.projectID, nil)
		if err != nil || len(m1) != 0 {
			t.Fatalf("空 ids 应返回空 map 且无错误，got (%v, %v)", m1, err)
		}
		m2, err := f.products.BySKUs(ctx, f.projectID, []string{"", "  "})
		if err != nil || len(m2) != 0 {
			t.Fatalf("全空白 skus 应返回空 map 且无错误，got (%v, %v)", m2, err)
		}
	})
	if emptyQueries != 0 {
		t.Fatalf("空切片应 0 次 SQL 查询，实际=%d", emptyQueries)
	}

	// 2. 10 个商品（含重复 ID / 空白）走 O(1) 常量查询。
	dupIDs := append(append([]string(nil), ids...), ids[0], "", ids[1])
	var byID map[string]*productcontract.ProductBasic
	idQueries := countProductSQLQueries(t, f.db, func() {
		var err error
		byID, err = f.products.ByIDs(ctx, f.projectID, dupIDs)
		if err != nil {
			t.Fatalf("ByIDs 失败: %v", err)
		}
	})
	if len(byID) != total {
		t.Fatalf("ByIDs 应返回 %d 条，实际 %d", total, len(byID))
	}
	if idQueries > 4 {
		t.Fatalf("ByIDs(10 件) 应为常量 O(1) SQL，实际 SELECT=%d", idQueries)
	}

	// 3. BySKUs 常量查询。
	var bySKU map[string]*productcontract.ProductBasic
	skuQueries := countProductSQLQueries(t, f.db, func() {
		var err error
		bySKU, err = f.products.BySKUs(ctx, f.projectID, skus)
		if err != nil {
			t.Fatalf("BySKUs 失败: %v", err)
		}
	})
	if len(bySKU) != total {
		t.Fatalf("BySKUs 应命中 %d 条，实际 %d", total, len(bySKU))
	}
	if skuQueries > 5 {
		t.Fatalf("BySKUs(10 个 SKU) 应为常量 O(1) SQL，实际 SELECT=%d", skuQueries)
	}

	// 4. ListAllBasic 常量查询。
	var all []*productcontract.ProductBasic
	allQueries := countProductSQLQueries(t, f.db, func() {
		var err error
		all, err = f.products.ListAllBasic(ctx, f.projectID)
		if err != nil {
			t.Fatalf("ListAllBasic 失败: %v", err)
		}
	})
	if len(all) < total {
		t.Fatalf("ListAllBasic 至少应返回 %d 条，实际 %d", total, len(all))
	}
	if allQueries > 4 {
		t.Fatalf("ListAllBasic 应为常量 O(1) SQL，实际 SELECT=%d", allQueries)
	}
}

func TestProductBatchTxPartialFailureRollback(t *testing.T) {
	f := newSKUFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	m := productmodel.NewModel(f.db)

	now := time.Now().UTC()
	id1, id2 := uuid.NewString(), uuid.NewString()
	rows := []*productmodel.ProductEntity{
		{
			ID: id1, ProjectID: f.projectID, Name: "回滚品A", Slug: "rb-a-" + id1[:8],
			Status: "draft", SKUCode: "RB-A-" + id1[:8], ProductType: "simple",
			Description: []byte("{}"), Images: []byte("[]"), ImageAlts: []byte("[]"),
			AttributeIDs: []byte("[]"), CategoryIDs: []byte("[]"), TagIDs: []byte("[]"),
			RelatedIDs: []byte("[]"), CustomAttributes: []byte("[]"), BundleConfig: []byte("{}"),
			Metadata: []byte("{}"), CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: id2, ProjectID: f.projectID, Name: "回滚品B", Slug: "rb-b-" + id2[:8],
			Status: "draft", SKUCode: "RB-B-" + id2[:8], ProductType: "simple",
			Description: []byte("{}"), Images: []byte("[]"), ImageAlts: []byte("[]"),
			AttributeIDs: []byte("[]"), CategoryIDs: []byte("[]"), TagIDs: []byte("[]"),
			RelatedIDs: []byte("[]"), CustomAttributes: []byte("[]"), BundleConfig: []byte("{}"),
			Metadata: []byte("{}"), CreatedAt: now, UpdatedAt: now,
		},
	}

	injectedErr := errors.New("simulated step failure")
	_, txErr := rls.InProjectScopeTx(ctx, f.db, f.projectID, func(tx *gorm.DB) (struct{}, error) {
		if err := m.CreateBatchTx(ctx, tx, rows); err != nil {
			return struct{}{}, err
		}
		if _, err := m.UpdateBatchTx(ctx, tx, f.projectID, []string{id2, id1}, map[string]any{"status": "published"}); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, injectedErr
	})
	if !errors.Is(txErr, injectedErr) {
		t.Fatalf("事务应返回注入错误，实际=%v", txErr)
	}
	got, err := f.products.ByIDs(ctx, f.projectID, []string{id1, id2})
	if err != nil {
		t.Fatalf("复查回滚状态失败: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("部分失败后整批写入必须全部回滚，实际残留 %d 条: %+v", len(got), got)
	}
}
