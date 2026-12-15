package feature

import (
	"context"
	"errors"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	"go_wp/public/test/support"
)

// TestArticleCategoryHierarchyGuards：父子层级是分类的核心事实，两种破坏方式都必须被拦住——
// 把上级指回自己（或自己的后代）形成环、以及删除还有子分类的节点留下悬空 parentId。
func TestArticleCategoryHierarchyGuards(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := core.WithBuildProjectID(context.Background(), projectID)

	create := func(slug, title, parentID string) *contentdto.ContentResp {
		t.Helper()
		res, err := svc.Create(ctx, &contentdto.CreateReq{
			ProjectID:  projectID,
			EntityType: "article_category",
			Slug:       slug,
			Data: map[string]any{
				"title": title, "parentId": parentID, "sortOrder": 0,
			},
		})
		if err != nil {
			t.Fatalf("创建分类失败(%s): %v", title, err)
		}
		return res
	}

	root := create("cat-root", "根分类", "")
	child := create("cat-child", "子分类", root.ID)
	grandchild := create("cat-grand", "孙分类", child.ID)

	// 分类与文章共享内容表，但分类 ID 不能进入详情批量发布或下线。
	if _, err := svc.ArticlePublishInputs(ctx, &contentdto.ArticleBulkDeleteReq{ProjectID: projectID, IDs: []string{root.ID}}); !errors.Is(err, contentenums.Err(contentenums.ErrNotFound)) {
		t.Fatalf("分类不应被识别为文章：%v", err)
	}

	// 树序：孙 → 子 → 根，深度由父链推出。
	nodes, err := svc.ArticleCategoryTreeOrder(ctx, projectID, "")
	if err != nil {
		t.Fatalf("读取分类树失败: %v", err)
	}
	depthOf := map[string]int{}
	seen := map[string]bool{}
	for _, n := range nodes {
		depthOf[n.ID] = n.Depth
		seen[n.ID] = true
	}
	if !seen[root.ID] || !seen[child.ID] || !seen[grandchild.ID] {
		t.Fatalf("三个分类都必须在树序里：%+v", nodes)
	}
	if depthOf[root.ID] != 0 || depthOf[child.ID] != 1 || depthOf[grandchild.ID] != 2 {
		t.Fatalf("层级深度不对：根=%d 子=%d 孙=%d", depthOf[root.ID], depthOf[child.ID], depthOf[grandchild.ID])
	}

	// 指回自己：直接成环。
	if _, err := svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: projectID, ID: root.ID,
		Data: map[string]any{"title": "根分类", "parentId": root.ID},
	}); !errors.Is(err, contentenums.Err(contentenums.ErrCatCycle)) {
		t.Fatalf("分类指回自己必须报环错误，实际 %v", err)
	}

	// 指回自己的后代：同样是环。
	if _, err := svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: projectID, ID: root.ID,
		Data: map[string]any{"title": "根分类", "parentId": grandchild.ID},
	}); !errors.Is(err, contentenums.Err(contentenums.ErrCatCycle)) {
		t.Fatalf("分类指回自己的后代必须报环错误，实际 %v", err)
	}

	// 上级不存在：报父分类错误，而不是静默挂空。
	if _, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: "article_category", Slug: "cat-orphan",
		Data: map[string]any{"title": "孤儿分类", "parentId": "00000000-0000-7000-8000-000000000000"},
	}); !errors.Is(err, contentenums.Err(contentenums.ErrCatParent)) {
		t.Fatalf("上级不存在必须报父分类错误，实际 %v", err)
	}

	// 还有子分类时不能删。
	if err := svc.Delete(ctx, &contentdto.DeleteReq{ProjectID: projectID, ID: child.ID}); !errors.Is(err, contentenums.Err(contentenums.ErrCatChild)) {
		t.Fatalf("含子分类的分类删除必须被拦住，实际 %v", err)
	}

	independent := create("cat-separate", "独立分类", "")
	err = svc.BulkDeleteArticleCategories(ctx, projectID, []string{independent.ID, child.ID})
	var blocked facing.BlockedError
	if !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].ID != child.ID {
		t.Fatalf("混合删除应拒绝并定位仍有子分类的目标：%v", err)
	}
	if _, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: independent.ID}); err != nil {
		t.Fatalf("独立分类不应被混合批次删除：%v", err)
	}
	if err := svc.BulkDeleteArticleCategories(ctx, projectID, []string{independent.ID}); err != nil {
		t.Fatalf("合法分类批次应可删除：%v", err)
	}

	// 叶子可以删。
	if err := svc.Delete(ctx, &contentdto.DeleteReq{ProjectID: projectID, ID: grandchild.ID}); err != nil {
		t.Fatalf("叶子分类应可删除: %v", err)
	}
}

func TestArticleCategoryInUseDeleteGuards(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := core.WithBuildProjectID(context.Background(), projectID)

	createCat := func(slug, title string) *contentdto.ContentResp {
		t.Helper()
		res, err := svc.Create(ctx, &contentdto.CreateReq{
			ProjectID:  projectID,
			EntityType: "article_category",
			Slug:       slug,
			Data:       map[string]any{"title": title, "sortOrder": 0},
		})
		if err != nil {
			t.Fatalf("创建分类失败(%s): %v", title, err)
		}
		return res
	}

	catUsed := createCat("cat-used", "已用分类")
	catFree := createCat("cat-free", "空闲分类")

	art, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID:  projectID,
		EntityType: "article",
		Slug:       "art-with-cat",
		Data:       map[string]any{"title": "绑定分类文章", "categoryIds": []string{catUsed.ID}},
	})
	if err != nil {
		t.Fatalf("创建文章失败: %v", err)
	}

	counts, err := svc.ArticleCategoryCounts(ctx, projectID)
	if err != nil {
		t.Fatalf("统计分类文章数失败: %v", err)
	}
	if counts[catUsed.ID] != 1 || counts[catFree.ID] != 0 {
		t.Fatalf("分类计数不对：used=%d free=%d", counts[catUsed.ID], counts[catFree.ID])
	}

	if err := svc.Delete(ctx, &contentdto.DeleteReq{ProjectID: projectID, ID: catUsed.ID}); !errors.Is(err, contentenums.Err(contentenums.ErrCatInUse)) {
		t.Fatalf("有文章引用时单删必须报 ErrCatInUse，实际 %v", err)
	}

	err = svc.BulkDeleteArticleCategories(ctx, projectID, []string{catFree.ID, catUsed.ID})
	if !errors.Is(err, contentenums.Err(contentenums.ErrCatInUse)) {
		t.Fatalf("有文章引用时批量删除主错误应为 ErrCatInUse，实际 %v", err)
	}
	var blocked facing.BlockedError
	if !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].ID != catUsed.ID || blocked.BlockedItems()[0].ReasonKey != contentenums.ErrCatInUse {
		t.Fatalf("批量删除拒绝明细应精确定位被引用分类：%v", err)
	}
	if _, gerr := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: catFree.ID}); gerr != nil {
		t.Fatalf("整批拒绝后空闲分类不应被误删：%v", gerr)
	}

	// 清空文章分类引用后计数归零且可正常删除。
	if _, uerr := svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: projectID,
		ID:        art.ID,
		Data:      map[string]any{"title": "绑定分类文章", "categoryIds": []string{}},
	}); uerr != nil {
		t.Fatalf("清空文章分类失败: %v", uerr)
	}
	counts, err = svc.ArticleCategoryCounts(ctx, projectID)
	if err != nil {
		t.Fatalf("复查分类计数失败: %v", err)
	}
	if counts[catUsed.ID] != 0 {
		t.Fatalf("移除引用后计数应归零，实际 %d", counts[catUsed.ID])
	}
	if err := svc.Delete(ctx, &contentdto.DeleteReq{ProjectID: projectID, ID: catUsed.ID}); err != nil {
		t.Fatalf("移除引用后单删应成功: %v", err)
	}
	if err := svc.BulkDeleteArticleCategories(ctx, projectID, []string{catFree.ID}); err != nil {
		t.Fatalf("空闲分类批量删除应成功: %v", err)
	}
}
