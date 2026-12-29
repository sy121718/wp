package presentationservice_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

// TestSaveEntityAndTargetsAtomicRollback 验证文章与商品保存的投放关联已下沉到 service 同事务：
// 当 targetSiteIds 包含非法或跨工程站点时，整个实体创建/更新回滚，不留重复实体或脏投放。
func TestSaveEntityAndTargetsAtomicRollback(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projects := projectservice.NewService(db)
	siteSvc := projectservice.NewSiteService(db, nil)
	projA, err := projects.Create(ctx, &projectdto.CreateReq{Name: "事务工程A"})
	if err != nil {
		t.Fatal(err)
	}
	projB, err := projects.Create(ctx, &projectdto.CreateReq{Name: "事务工程B"})
	if err != nil {
		t.Fatal(err)
	}
	siteA, err := siteSvc.GetDefaultSite(ctx, projA.ID)
	if err != nil {
		t.Fatal(err)
	}
	foreignSite, err := siteSvc.GetDefaultSite(ctx, projB.ID)
	if err != nil {
		t.Fatal(err)
	}

	pubSvc := pubservice.NewService(db)
	targets := presentationservice.NewPublishTargetService(db)
	targets.Link(presentationservice.PublishTargetLinkDeps{
		Routes: pubSvc, Projects: projects, PathLocker: publish.DefaultPathLocker(),
	})

	contentSvc := contentservice.NewService(db, nil, nil)
	contentSvc.Link(contentservice.ContentLinkDeps{Targets: targets})

	// 1. 文章创建携跨工程 siteId → 整笔事务回滚，contents 中 0 行。
	if _, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projA.ID, EntityType: "article", Slug: "tx-rollback-art",
		Data:               map[string]any{"title": "应回滚文章"},
		TargetSitesPresent: "1", TargetSiteIDs: []string{siteA.ID, foreignSite.ID},
	}); err == nil {
		t.Fatalf("跨工程 targetSiteIds 创建文章必须失败并回滚")
	}
	var artCount int64
	if err := db.Raw(`SELECT COUNT(*) FROM contents WHERE project_id = ? AND slug = ?`, projA.ID, "tx-rollback-art").Scan(&artCount).Error; err != nil {
		t.Fatal(err)
	}
	if artCount != 0 {
		t.Fatalf("文章创建失败后应完全回滚，实际残留 %d 行", artCount)
	}

	// 2. 正常创建文章仅投 siteA，再以跨工程 siteId 更新 → 标题与投放均保持原值。
	art, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projA.ID, EntityType: "article", Slug: "tx-ok-art",
		Data:               map[string]any{"title": "原始标题"},
		TargetSitesPresent: "1", TargetSiteIDs: []string{siteA.ID},
	})
	if err != nil {
		t.Fatalf("正常创建文章失败: %v", err)
	}
	if _, err := contentSvc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: projA.ID, ID: art.ID,
		Data:               map[string]any{"title": "不应落库的新标题"},
		TargetSitesPresent: "1", TargetSiteIDs: []string{foreignSite.ID},
	}); err == nil {
		t.Fatalf("跨工程 targetSiteIds 更新文章必须失败并回滚")
	}
	var savedTitle string
	if err := db.Raw(`SELECT data->>'title' FROM contents WHERE id = ?`, art.ID).Scan(&savedTitle).Error; err != nil {
		t.Fatal(err)
	}
	if savedTitle != "原始标题" {
		t.Fatalf("文章更新回滚失败，标题变成 %q", savedTitle)
	}

	// 3. 商品创建携跨工程 siteId → 整笔事务回滚，products 中 0 行。
	invSvc := inventoryservice.NewService(db, projects, "", nil)
	sellable := true
	if _, err := invSvc.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: projA.ID, Code: "WHTX", Name: "事务仓", IsDefault: true, Sellable: &sellable,
	}); err != nil {
		t.Fatal(err)
	}
	prodSvc := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	prodSvc.Link(productservice.ProductLinkDeps{Inventory: invSvc, Targets: targets})
	if _, err := prodSvc.Create(ctx, &productdto.CreateReq{
		ProjectID: projA.ID, Name: "应回滚商品", Slug: "tx-rollback-prod", ProductType: "simple",
		TargetSitesPresent: "1", TargetSiteIDs: []string{siteA.ID, foreignSite.ID},
	}); err == nil {
		t.Fatalf("跨工程 targetSiteIds 创建商品必须失败并回滚")
	}
	var prodCount int64
	if err := db.Raw(`SELECT COUNT(*) FROM products WHERE project_id = ? AND slug = ?`, projA.ID, "tx-rollback-prod").Scan(&prodCount).Error; err != nil {
		t.Fatal(err)
	}
	if prodCount != 0 {
		t.Fatalf("商品创建失败后应完全回滚，实际残留 %d 行", prodCount)
	}
}

// TestWithdrawTargetReceiptRecoveryAndGuards 验证撤回回执的持久化、重启收敛与防误删守卫：
// 1. 物理撤链失败时 withdraw_target 回执保持 pending；
// 2. 阻塞解除后调用 ConvergePendingWithdrawals（启动恢复同源）清理软链并结案；
// 3. 已重投/新代次或路径已改属其他实例时，过期撤回回执不得删除新产物。
func TestWithdrawTargetReceiptRecoveryAndGuards(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projects := projectservice.NewService(db)
	siteSvc := projectservice.NewSiteService(db, nil)
	proj, err := projects.Create(ctx, &projectdto.CreateReq{Name: "撤回回执恢复工程"})
	if err != nil {
		t.Fatal(err)
	}
	siteA, err := siteSvc.GetDefaultSite(ctx, proj.ID)
	if err != nil {
		t.Fatal(err)
	}

	contentSvc := contentservice.NewService(db, nil, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contentSvc.RegisterEntityTypes(registry); err != nil {
		t.Fatal(err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	if _, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: proj.ID, EntityType: "article", Name: "文章模板",
		DraftDocument: []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"hello"}}]}`),
	}); err != nil {
		t.Fatal(err)
	}
	pubSvc := pubservice.NewService(db)
	targets := presentationservice.NewPublishTargetService(db)
	targets.Link(presentationservice.PublishTargetLinkDeps{
		Routes: pubSvc, Projects: projects, PathLocker: publish.DefaultPathLocker(),
	})
	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil, pubSvc, presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{Sites: siteSvc, Targets: targets})

	art, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: proj.ID, EntityType: "article", Slug: "withdraw-rec", Data: map[string]any{"title": "恢复文章"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targets.SetTarget(ctx, proj.ID, siteA.ID, "article", art.ID, true, nil); err != nil {
		t.Fatal(err)
	}
	inst, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: proj.ID, SiteID: siteA.ID, EntityType: "article", EntityID: art.ID, URLPath: "/articles/withdraw-rec",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := presSvc.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: proj.ID, SiteID: siteA.ID, EntityID: art.ID}); err != nil {
		t.Fatal(err)
	}

	spaceA, err := publish.SpaceRoot(publish.ActiveRoot(), siteA.ID)
	if err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(spaceA, "articles", "withdraw-rec")
	origTarget, err := os.Readlink(linkPath)
	if err != nil {
		t.Fatalf("前置不成立：未生成物理软链 %s: %v", linkPath, err)
	}

	// 用非空目录占位制造物理撤链失败。
	if err := os.Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(linkPath, "blocker"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linkPath, "blocker", "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 首次撤回：DB 事务提交但物理清理失败，回执必须保持 pending。
	if _, err := targets.SetTarget(ctx, proj.ID, siteA.ID, "article", art.ID, false, nil); err == nil {
		t.Fatalf("物理删除被目录阻塞时 SetTarget(false) 应返回错误")
	}
	var pendingCount int64
	if err := db.Raw(`SELECT COUNT(*) FROM publication_receipts WHERE action = ? AND receipt_state = 'pending' AND receipt_data->>'siteId' = ?`,
		pubcontract.ReceiptActionWithdrawTarget, siteA.ID).Scan(&pendingCount).Error; err != nil || pendingCount != 1 {
		t.Fatalf("撤回失败后应保留 1 条 pending 回执，实际 count=%d err=%v", pendingCount, err)
	}

	// 解除阻塞并还原旧软链，模拟进程重启后执行启动恢复 ConvergePendingWithdrawals。
	if err := os.RemoveAll(linkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(origTarget, linkPath); err != nil {
		t.Fatal(err)
	}
	done, cerr := targets.ConvergePendingWithdrawals(ctx)
	if cerr != nil || done != 1 {
		t.Fatalf("启动恢复收敛撤回回执失败: done=%d err=%v", done, cerr)
	}
	if _, err := os.Lstat(linkPath); !os.IsNotExist(err) {
		t.Fatalf("启动恢复后物理软链应被彻底清理: err=%v", err)
	}
	if err := db.Raw(`SELECT COUNT(*) FROM publication_receipts WHERE action = ? AND receipt_state = 'pending' AND receipt_data->>'siteId' = ?`,
		pubcontract.ReceiptActionWithdrawTarget, siteA.ID).Scan(&pendingCount).Error; err != nil || pendingCount != 0 {
		t.Fatalf("恢复成功后不应残留 pending 回执，实际 count=%d err=%v", pendingCount, err)
	}

	// 场景 2：重新启用投放并重新发布新代次后，手工塞入一条过期 revision 的 withdraw_target 回执 → 不得误删新产物！
	if _, err := targets.SetTarget(ctx, proj.ID, siteA.ID, "article", art.ID, true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := presSvc.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: proj.ID, SiteID: siteA.ID, EntityID: art.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(linkPath); err != nil {
		t.Fatalf("重新发布后物理软链应存在: %v", err)
	}
	owner := pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourceProject, SourceID: proj.ID}
	staleID, err := pubSvc.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID: proj.ID, SiteID: siteA.ID, Path: "/articles/withdraw-rec",
		Action: pubcontract.ReceiptActionWithdrawTarget, EntityType: "article", EntityID: art.ID,
		TargetRevision: 1, OldPaths: []string{"/articles/withdraw-rec"}, OldPath: "/articles/withdraw-rec",
		PathArtifacts: map[string]pubcontract.ReceiptPathIdentity{
			"/articles/withdraw-rec": {ArtifactID: inst.ID, Locator: "local:artifacts/stale"},
		},
		Owner: &owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targets.ConvergePendingWithdrawals(ctx); err != nil {
		t.Fatalf("过期回执收敛不应报错: %v", err)
	}
	if _, err := os.Lstat(linkPath); err != nil {
		t.Fatalf("过期撤回回执不得误删新代次物理软链: %v", err)
	}
	var state string
	if err := db.Raw(`SELECT receipt_state FROM publication_receipts WHERE id = ?`, staleID).Scan(&state).Error; err != nil || state != "committed" {
		t.Fatalf("过期回执应安全结案为 committed，实际 state=%q err=%v", state, err)
	}

	// 场景 3：缺少 siteId 的 withdraw_target 回执必须拒绝操作物理访问面且保留 pending。
	noSiteID, err := pubSvc.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID: proj.ID, Path: "/articles/withdraw-rec",
		Action: pubcontract.ReceiptActionWithdrawTarget, EntityType: "article", EntityID: uuid.NewString(),
		TargetRevision: 1, OldPaths: []string{"/articles/withdraw-rec"}, OldPath: "/articles/withdraw-rec",
		Owner: &owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targets.ConvergePendingWithdrawals(ctx); err == nil || !strings.Contains(err.Error(), "siteId") {
		t.Fatalf("缺少 siteId 的撤回回执必须拒绝执行并报 siteId 错误，实际: %v", err)
	}
	if err := db.Raw(`SELECT receipt_state FROM publication_receipts WHERE id = ?`, noSiteID).Scan(&state).Error; err != nil || state != "pending" {
		t.Fatalf("缺少 siteId 的回执应保持 pending，实际 state=%q err=%v", state, err)
	}
	// 场景 4：路径已改属同站点其他实例时，过期撤回回执必须跳过物理删除并安全结案。
	art2, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: proj.ID, EntityType: "article", Slug: "withdraw-reassign", Data: map[string]any{"title": "新归属文章"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targets.SetTarget(ctx, proj.ID, siteA.ID, "article", art2.ID, true, nil); err != nil {
		t.Fatal(err)
	}
	reassignedPath := "/articles/withdraw-reassign"
	if _, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: proj.ID, SiteID: siteA.ID, EntityType: "article", EntityID: art2.ID, URLPath: reassignedPath,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := presSvc.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: proj.ID, SiteID: siteA.ID, EntityID: art2.ID}); err != nil {
		t.Fatal(err)
	}
	reassignedLink := filepath.Join(spaceA, "articles", "withdraw-reassign")
	if _, err := os.Lstat(reassignedLink); err != nil {
		t.Fatalf("前置不成立：新归属软链应存在: %v", err)
	}
	// 制造一条归属旧实体 art 但指向 reassignedPath 的撤回回执（revision 低于或等于当前 art）。
	reassignReceiptID, err := pubSvc.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID: proj.ID, SiteID: siteA.ID, Path: reassignedPath,
		Action: pubcontract.ReceiptActionWithdrawTarget, EntityType: "article", EntityID: art.ID,
		TargetRevision: 99, OldPaths: []string{reassignedPath}, OldPath: reassignedPath,
		PathArtifacts: map[string]pubcontract.ReceiptPathIdentity{
			reassignedPath: {ArtifactID: inst.ID, Locator: "local:artifacts/old-owner"},
		},
		Owner: &owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targets.ConvergePendingWithdrawals(ctx); err == nil || !strings.Contains(err.Error(), "siteId") {
		t.Fatalf("仅场景 3 缺少 siteId 的回执应报错，实际: %v", err)
	}
	if _, err := os.Lstat(reassignedLink); err != nil {
		t.Fatalf("路径已改属其他实例时，过期撤回回执不得删除新产物: %v", err)
	}
	if err := db.Raw(`SELECT receipt_state FROM publication_receipts WHERE id = ?`, reassignReceiptID).Scan(&state).Error; err != nil || state != "committed" {
		t.Fatalf("路径改属回执应安全结案为 committed，实际 state=%q err=%v", state, err)
	}

	// 场景 5：撤回没有任何展示实例的商品投放时，不得伪造 primaryPath="/" 或误删同站点首页软链。
	homeLink := filepath.Join(spaceA, "index")
	if err := os.Symlink(origTarget, homeLink); err != nil {
		t.Fatal(err)
	}
	dummyEntityID := uuid.NewString()
	if _, err := targets.SetTarget(ctx, proj.ID, siteA.ID, "product", dummyEntityID, true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := targets.SetTarget(ctx, proj.ID, siteA.ID, "product", dummyEntityID, false, nil); err != nil {
		t.Fatalf("撤回无实例商品投放失败: %v", err)
	}
	if _, err := os.Lstat(homeLink); err != nil {
		t.Fatalf("撤回无实例商品投放不得误删同站点首页 index 软链: %v", err)
	}
	var rootWithdrawCount int64
	if err := db.Raw(`SELECT COUNT(*) FROM publication_receipts WHERE action = ? AND receipt_data->>'entityId' = ?`,
		pubcontract.ReceiptActionWithdrawTarget, dummyEntityID).Scan(&rootWithdrawCount).Error; err != nil || rootWithdrawCount != 0 {
		t.Fatalf("无实例撤回不应登记伪造 / 回执，实际 count=%d err=%v", rootWithdrawCount, err)
	}
	_ = presentationmodel.NewModel(db)
}
