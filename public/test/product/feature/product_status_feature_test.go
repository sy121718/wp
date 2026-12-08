package feature

import (
	"context"
	"errors"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
)

// TestUpdateStatusGuardsPublish 行内上架必须过可发布校验：没有变体/SKU 构成的商品不能直接上架。
func TestUpdateStatusGuardsPublish(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "待上架商品", Slug: "to-publish"})
	if err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}
	if err = f.svc.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: p.ID, Status: productenums.StatusPublished}); err == nil {
		t.Fatalf("没有 SKU 构成的商品不应被上架")
	}
	got, gerr := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if gerr != nil {
		t.Fatalf("读商品失败：%v", gerr)
	}
	if got.Status != productenums.StatusDraft {
		t.Fatalf("校验失败后状态必须保持不变，实际 %q", got.Status)
	}

	// 不需要可发布校验的归档可以直接落地。
	if err = f.svc.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: p.ID, Status: productenums.StatusArchived}); err != nil {
		t.Fatalf("归档失败：%v", err)
	}
	got, gerr = f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if gerr != nil {
		t.Fatalf("读商品失败：%v", gerr)
	}
	if got.Status != productenums.StatusArchived {
		t.Fatalf("归档后状态应为 archived，实际 %q", got.Status)
	}
}

// TestBulkStatusIsAtomic 批量上下架要么全成要么全败：混入不存在的 id 时整批不动。
func TestBulkStatusIsAtomic(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	a, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "批量一", Slug: "bulk-one"})
	if err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}
	b, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "批量二", Slug: "bulk-two"})
	if err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}

	res, err := f.svc.BulkUpdateStatus(ctx, &productdto.BulkProductStatusReq{
		ProjectID: f.projectID, IDs: []string{a.ID, b.ID}, Status: productenums.StatusArchived,
	})
	if err != nil {
		t.Fatalf("批量归档失败：%v", err)
	}
	if res.Done != 2 {
		t.Fatalf("批量归档应改到 2 条，实际 %d", res.Done)
	}
	for _, id := range []string{a.ID, b.ID} {
		got, gerr := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: id})
		if gerr != nil {
			t.Fatalf("读商品失败：%v", gerr)
		}
		if got.Status != productenums.StatusArchived {
			t.Fatalf("商品 %s 应为 archived，实际 %q", id, got.Status)
		}
	}

	// 再批量改成 draft，但混入一个不存在的 id：整批必须回滚。
	var rejected *productdto.BulkRejectedError
	err = func() error {
		_, berr := f.svc.BulkUpdateStatus(ctx, &productdto.BulkProductStatusReq{
			ProjectID: f.projectID, IDs: []string{a.ID, "00000000-0000-0000-0000-000000000000"}, Status: productenums.StatusDraft,
		})
		return berr
	}()
	if err == nil || !errors.As(err, &rejected) {
		t.Fatalf("混入不存在的 id 应返回逐条拒绝，实际 %v", err)
	}
	got, gerr := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: a.ID})
	if gerr != nil {
		t.Fatalf("读商品失败：%v", gerr)
	}
	if got.Status != productenums.StatusArchived {
		t.Fatalf("整批拒绝后不应有部分写入，实际 %q", got.Status)
	}
}

// TestBulkCategorySetsAndClears 批量改分类：主分类取首项，空列表即清空。
func TestBulkCategorySetsAndClears(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	category, err := f.svc.CreateCategory(ctx, &productdto.CreateCategoryReq{ProjectID: f.projectID, Name: "批量分类", Slug: "bulk-cat"})
	if err != nil {
		t.Fatalf("创建分类失败：%v", err)
	}
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "改分类商品", Slug: "recat"})
	if err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}
	res, err := f.svc.BulkUpdateCategory(ctx, &productdto.BulkProductCategoryReq{
		ProjectID: f.projectID, IDs: []string{p.ID}, CategoryIDs: []string{category.ID},
	})
	if err != nil {
		t.Fatalf("批量改分类失败：%v", err)
	}
	if res.Done != 1 {
		t.Fatalf("批量改分类应改到 1 条，实际 %d", res.Done)
	}
	got, gerr := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if gerr != nil {
		t.Fatalf("读商品失败：%v", gerr)
	}
	if len(got.CategoryIDs) != 1 || got.CategoryIDs[0] != category.ID {
		t.Fatalf("分类应写为 %s，实际 %v", category.ID, got.CategoryIDs)
	}
	if got.PrimaryCategoryID != category.ID {
		t.Fatalf("主分类应取首项 %s，实际 %q", category.ID, got.PrimaryCategoryID)
	}

	if _, err = f.svc.BulkUpdateCategory(ctx, &productdto.BulkProductCategoryReq{
		ProjectID: f.projectID, IDs: []string{p.ID}, CategoryIDs: nil,
	}); err != nil {
		t.Fatalf("清空分类失败：%v", err)
	}
	got, gerr = f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if gerr != nil {
		t.Fatalf("读商品失败：%v", gerr)
	}
	if len(got.CategoryIDs) != 0 || got.PrimaryCategoryID != "" {
		t.Fatalf("清空后不应残留分类，实际 %v / %q", got.CategoryIDs, got.PrimaryCategoryID)
	}
}

// TestProductListFiltersByCategoryAndStatusCounts 列表筛选与状态计数共用同一份条件：
// 选了已上架时「全部」仍是不限状态的总数，分类过滤对两者同时生效。
func TestProductListFiltersByCategoryAndStatusCounts(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	category, err := f.svc.CreateCategory(ctx, &productdto.CreateCategoryReq{ProjectID: f.projectID, Name: "筛选用分类", Slug: "filter-cat"})
	if err != nil {
		t.Fatalf("创建分类失败：%v", err)
	}
	inCategory, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "分类内商品", Slug: "in-cat", CategoryIDs: []string{category.ID}})
	if err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}
	if _, err = f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "分类外商品", Slug: "out-cat"}); err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}
	if err = f.svc.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: inCategory.ID, Status: productenums.StatusArchived}); err != nil {
		t.Fatalf("归档失败：%v", err)
	}

	filtered := &productdto.ListReq{ProjectID: f.projectID, CategoryID: category.ID}
	page, err := f.svc.QueryProducts(ctx, filtered)
	if err != nil {
		t.Fatalf("按分类查列表失败：%v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != inCategory.ID {
		t.Fatalf("按分类过滤应只剩 1 条，实际 total=%d items=%d", page.Total, len(page.Items))
	}

	counts, err := f.svc.ProductStatusCounts(ctx, &productdto.ListReq{ProjectID: f.projectID, CategoryID: category.ID, Status: productenums.StatusArchived})
	if err != nil {
		t.Fatalf("状态计数失败：%v", err)
	}
	if counts[""] != 1 {
		t.Fatalf("「全部」计数必须不带状态条件，期望 1，实际 %d", counts[""])
	}
	if counts[productenums.StatusArchived] != 1 {
		t.Fatalf("已下架计数期望 1，实际 %d", counts[productenums.StatusArchived])
	}
	if counts[productenums.StatusPublished] != 0 {
		t.Fatalf("已上架计数期望 0，实际 %d", counts[productenums.StatusPublished])
	}
}
