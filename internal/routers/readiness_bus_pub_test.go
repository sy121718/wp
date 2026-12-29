package routers_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	blockservice "go_wp/internal/module/block/service"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	blueprintservice "go_wp/internal/module/blueprint/service"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	carthttp "go_wp/internal/module/cart/http"
	cartservice "go_wp/internal/module/cart/service"
	templatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderhttp "go_wp/internal/module/order/http"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	paymentdto "go_wp/internal/module/payment/dto"
	paymentenums "go_wp/internal/module/payment/enums"
	paymentmodel "go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	paymentservice "go_wp/internal/module/payment/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func openNonSuperAppDB(t *testing.T, admin *gorm.DB, roleName string) *gorm.DB {
	t.Helper()
	password := roleName + "_pw"
	createSQL := fmt.Sprintf(`DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '%s') THEN
			CREATE ROLE %s LOGIN PASSWORD '%s' NOSUPERUSER NOBYPASSRLS;
		END IF;
	END $$`, roleName, roleName, password)
	if err := admin.Exec(createSQL).Error; err != nil {
		t.Fatalf("create role %s: %v", roleName, err)
	}
	if err := admin.Exec(fmt.Sprintf(`ALTER ROLE %s LOGIN PASSWORD '%s' NOSUPERUSER NOBYPASSRLS`, roleName, password)).Error; err != nil {
		t.Fatalf("alter role %s: %v", roleName, err)
	}
	for _, stmt := range []string{
		"GRANT USAGE ON SCHEMA public TO " + roleName,
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO " + roleName,
		"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO " + roleName,
	} {
		if err := admin.Exec(stmt).Error; err != nil {
			t.Fatalf("grant %q: %v", stmt, err)
		}
	}
	var dbName string
	if err := admin.Raw("SELECT current_database()").Scan(&dbName).Error; err != nil {
		t.Fatalf("current_database: %v", err)
	}
	host := os.Getenv("PGHOST")
	if strings.TrimSpace(host) == "" {
		host = support.DefaultPGHost
	}
	port := os.Getenv("PGPORT")
	if strings.TrimSpace(port) == "" {
		port = support.DefaultPGPort
	}
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Asia/Shanghai search_path=public,ext_shared",
		host, roleName, password, dbName, port)
	appDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open non-superuser DB: %v", err)
	}
	sqlDB, err := appDB.DB()
	if err != nil {
		t.Fatalf("appDB.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	var currentUser string
	if err := appDB.Raw("SELECT current_user").Scan(&currentUser).Error; err != nil {
		t.Fatalf("current_user: %v", err)
	}
	if currentUser != roleName {
		t.Fatalf("期望 current_user=%q，实际 %q", roleName, currentUser)
	}
	bypass, err := rls.BypassedRole(context.Background(), appDB)
	if err != nil {
		t.Fatalf("BypassedRole: %v", err)
	}
	if bypass {
		t.Fatalf("测试角色 %s 不得具有 superuser 或 BYPASSRLS 属性", roleName)
	}
	return appDB
}

// TestPUB003BlueprintRLSAndPageCreateIsolation 在真实非超管 RLS 角色下验证：
// 同工程私有蓝图与全局公共蓝图可正常读取与初始化；跨工程私有蓝图被拒绝且不创建半成品页面。
func TestPUB003BlueprintRLSAndPageCreateIsolation(t *testing.T) {
	admin := support.NewMigratedPGTestDB(t)
	appDB := openNonSuperAppDB(t, admin, "wp_test_pub003_rls")
	ctx := context.Background()

	projA, siteA, _ := seedProjectAndSite(t, admin)
	projB, siteB, _ := seedProjectAndSite(t, admin)

	bpSvc := blueprintservice.NewService(appDB)
	bpModel := blueprintmodel.NewModel(admin)
	routes := pubservice.NewService(appDB)
	projSvc := projectservice.NewService(appDB)
	pageSvc := pageservice.NewService(appDB, nil, routes, projSvc, nil, nil, nil, nil)
	pageSvc.Link(pageservice.PageLinkDeps{Blueprints: bpSvc, Sites: projectservice.NewSiteService(appDB, nil)})

	const validDoc = `{"settings":{"layout":{"mode":"full"}},"root":[]}`

	// 1. 插入全局公共蓝图（admin 种子）
	pubBPID := uuid.NewString()
	pubVerID := uuid.NewString()
	if err := bpModel.CreateWithVersion(ctx,
		&blueprintmodel.BlueprintEntity{
			ID: pubBPID, Name: "公共蓝图", Kind: "page",
			DraftDocument: []byte(validDoc), DraftVersion: 1,
			CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			Visibility: "public", Status: "active",
		},
		&blueprintmodel.VersionEntity{
			ID: pubVerID, BlueprintID: pubBPID, Version: 1,
			Document: []byte(validDoc), CreatedAt: time.Now().UTC(),
			Visibility: "public",
		},
	); err != nil {
		t.Fatalf("seed public blueprint: %v", err)
	}

	// 2. 使用非超管 RLS 连接为工程 A 创建私有蓝图
	privA, err := bpSvc.CreatePrivateFromPage(ctx, projA, "工程A私有蓝图", "page", []byte(validDoc))
	if err != nil {
		t.Fatalf("non-superuser CreatePrivateFromPage(projA): %v", err)
	}
	var privAVerID string
	if err := admin.Raw(`SELECT id FROM blueprint_versions WHERE blueprint_id = ? ORDER BY version DESC LIMIT 1`, privA.ID).Scan(&privAVerID).Error; err != nil || privAVerID == "" {
		t.Fatalf("query privA version id: err=%v id=%q", err, privAVerID)
	}

	// 3. ListVisibleForProject：A 看到公共 + 私有A；B 仅看到公共，看不到私有A。
	visA, err := bpSvc.ListVisibleForProject(ctx, projA, "page")
	if err != nil {
		t.Fatalf("ListVisibleForProject(projA): %v", err)
	}
	if !hasBlueprint(visA, pubBPID) || !hasBlueprint(visA, privA.ID) {
		t.Fatalf("工程 A 应同时看到公共蓝图与本工程私有蓝图，实际 %+v", visA)
	}
	visB, err := bpSvc.ListVisibleForProject(ctx, projB, "page")
	if err != nil {
		t.Fatalf("ListVisibleForProject(projB): %v", err)
	}
	if !hasBlueprint(visB, pubBPID) {
		t.Fatalf("工程 B 应看到公共蓝图")
	}
	if hasBlueprint(visB, privA.ID) {
		t.Fatalf("工程 B 不得看到工程 A 私有蓝图 %s", privA.ID)
	}

	// 4. InitPageDocumentForProject / InitLatestPageDocumentForProject 在非超管角色下校验
	if _, err := bpSvc.InitPageDocumentForProject(ctx, projA, privAVerID); err != nil {
		t.Fatalf("工程 A 初始化本工程私有蓝图版本应成功: %v", err)
	}
	if _, err := bpSvc.InitPageDocumentForProject(ctx, projB, pubVerID); err != nil {
		t.Fatalf("工程 B 初始化公共蓝图版本应成功: %v", err)
	}
	if _, err := bpSvc.InitPageDocumentForProject(ctx, projB, privAVerID); err == nil {
		t.Fatalf("工程 B 不得读取工程 A 私有蓝图版本")
	}
	if _, err := bpSvc.InitLatestPageDocumentForProject(ctx, projB, privA.ID); err == nil {
		t.Fatalf("工程 B 不得读取工程 A 私有蓝图最新版本")
	}

	// 5. pageSvc.Create：同工程私有蓝图成功、公共蓝图成功、跨工程私有蓝图失败且零半成品。
	if _, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projA, SiteID: siteA, Kind: "home", ContentTargetType: "none",
		DraftPath: "/from-priv-a", BlueprintID: privA.ID,
	}); err != nil {
		t.Fatalf("工程 A 用私有蓝图创建页面应成功: %v", err)
	}
	if _, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projB, SiteID: siteB, Kind: "home", ContentTargetType: "none",
		DraftPath: "/from-pub", BlueprintID: pubBPID,
	}); err != nil {
		t.Fatalf("工程 B 用公共蓝图创建页面应成功: %v", err)
	}
	if _, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projB, SiteID: siteB, Kind: "home", ContentTargetType: "none",
		DraftPath: "/should-fail-cross-proj", BlueprintID: privA.ID,
	}); err == nil {
		t.Fatalf("工程 B 用工程 A 私有蓝图创建页面必须失败")
	}

	var pageCnt, revCnt, routeCnt int64
	if err := admin.Raw(`SELECT COUNT(*) FROM pages WHERE project_id = ? AND draft_path = '/should-fail-cross-proj'`, projB).Scan(&pageCnt).Error; err != nil {
		t.Fatal(err)
	}
	if err := admin.Raw(`SELECT COUNT(*) FROM page_revisions WHERE draft_path = '/should-fail-cross-proj'`).Scan(&revCnt).Error; err != nil {
		t.Fatal(err)
	}
	if err := admin.Raw(`SELECT COUNT(*) FROM page_routes WHERE project_id = ? AND path = '/should-fail-cross-proj'`, projB).Scan(&routeCnt).Error; err != nil {
		t.Fatal(err)
	}
	if pageCnt != 0 || revCnt != 0 || routeCnt != 0 {
		t.Fatalf("跨工程蓝图创建失败后不得遗留半成品: pages=%d revisions=%d routes=%d", pageCnt, revCnt, routeCnt)
	}
}

func hasBlueprint(list []*blueprintdto.BlueprintResp, id string) bool {
	for _, item := range list {
		if item != nil && item.ID == id {
			return true
		}
	}
	return false
}

// TestPUB005CustomLocalizedPathRecoveryAndIdempotency 验证本地化自定义路径账本已提交但物理切换失败时，
// 恢复不按默认规则反推误终结，能补齐自定义路径软链且重复恢复幂等、旧回执不覆盖新发布。
func TestPUB005CustomLocalizedPathRecoveryAndIdempotency(t *testing.T) {
	artifactRoot := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", artifactRoot)
	activeRoot := publish.ActiveRoot()

	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, siteID, adminID := seedProjectAndSite(t, db)
	if err := db.Exec(`UPDATE projects SET settings = '{"langUrlMode":"prefix","defaultLocale":"en-US","enabledLocales":["en-US","fr-FR"]}'::jsonb WHERE id = ?`, projID).Error; err != nil {
		t.Fatalf("update project settings: %v", err)
	}

	tplID := uuid.NewString()
	verID := uuid.NewString()
	instID := uuid.NewString()
	entityID := uuid.NewString()
	snapID := uuid.NewString()
	artNewID := uuid.NewString()
	artOldID := uuid.NewString()
	const customPath = "/fr/produits/chaise-personnalisee"
	const oldPath = "/fr/produits/ancienne-chaise"

	// 在真实 ArtifactStore 中落盘两份不同哈希的产物。
	store := &publish.LocalStore{Root: artifactRoot}
	putArt := func(body, canonicalPath string) string {
		t.Helper()
		html := []byte(body)
		manifest := []byte(`{"canonicalPath":"` + canonicalPath + `"}`)
		art := &publish.Artifact{
			Hash:          publish.SHA256(append(append([]byte{}, manifest...), html...)),
			CanonicalPath: canonicalPath,
			Entries:       map[string][]byte{"index.html": html, "manifest.json": manifest},
		}
		if _, err := store.PutArtifact(art); err != nil {
			t.Fatalf("store.PutArtifact(%s): %v", canonicalPath, err)
		}
		return art.Hash
	}
	newHash := putArt("<html><body>new custom fr</body></html>", customPath)
	oldHash := putArt("<html><body>old fr</body></html>", oldPath)

	routes := pubservice.NewService(db)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO content_templates
			(id, project_id, name, entity_type, template_role, draft_document, create_time, update_time)
			VALUES (?, ?, 'ProdDetail', 'product', 'detail', '{}'::jsonb, now(), now())`, tplID, projID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO content_template_versions
			(id, template_id, version, document, source_hash, created_by, create_time)
			VALUES (?, ?, 1, '{}'::jsonb, 'h1', ?, now())`, verID, tplID, adminID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO presentation_instances
			(id, project_id, site_id, entity_type, entity_id, url_path, template_id, instance_role, render_mode, input_version, create_time, update_time)
			VALUES (?, ?, ?, 'product', ?, '/products/chair', ?, 'detail', 'template', 2, now(), now())`,
			instID, projID, siteID, entityID, tplID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO document_snapshots
			(id, presentation_instance_id, source_template_version_id, source_entity_revision_id, document, create_time)
			VALUES (?, ?, ?, ?, '{}'::jsonb, now())`, snapID, instID, verID, uuid.NewString()).Error; err != nil {
			return err
		}
		for _, a := range []struct {
			id   string
			ver  int64
			hash string
		}{
			{artOldID, 1, oldHash},
			{artNewID, 2, newHash},
		} {
			if err := tx.Exec(`INSERT INTO presentation_artifacts
				(id, presentation_instance_id, snapshot_id, version, source_hash, build_input_hash, artifact_provider, artifact_key, artifact_hash, compiler_version, registry_version, manifest, created_by, create_time, lang)
				VALUES (?, ?, ?, ?, ?, ?, 'local', ?, ?, 'v1', 'v1', '{}'::jsonb, ?, now(), 'fr-FR')`,
				a.id, instID, snapID, a.ver, a.hash, a.hash, "artifacts/"+a.hash, a.hash, adminID).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seed presentation fixtures: %v", err)
	}

	// 登记新发布回执（自定义翻译路径），并模拟“先账本后切链”时物理软链尚未切换。
	newReceiptID, err := routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID:            projID,
		SiteID:               siteID,
		PresentationID:       instID,
		Path:                 customPath,
		Lang:                 "fr-FR",
		ToArtifactID:         artNewID,
		Action:               pubcontract.ReceiptActionSwitchActive,
		CapturedInputVersion: 2,
	})
	if err != nil {
		t.Fatalf("BeginPublishReceipt(new): %v", err)
	}
	if err := db.Exec(`INSERT INTO presentation_publications
		(presentation_id, lang, active_path, path_pending, artifact_id, artifact_hash, published_at, update_time, receipt_id)
		VALUES (?, 'fr-FR', ?, false, ?, ?, now(), now(), ?)`, instID, customPath, artNewID, newHash, newReceiptID).Error; err != nil {
		t.Fatalf("seed presentation_publications: %v", err)
	}

	// 再插一条旧的过期回执（模拟迟到的旧 attempt），确保它不能覆盖新的自定义路径。
	staleReceiptID, err := routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID:            projID,
		SiteID:               siteID,
		PresentationID:       instID,
		Path:                 oldPath,
		Lang:                 "fr-FR",
		ToArtifactID:         artOldID,
		Action:               pubcontract.ReceiptActionSwitchActive,
		CapturedInputVersion: 1,
	})
	if err != nil {
		t.Fatalf("BeginPublishReceipt(stale): %v", err)
	}

	projSvc := projectservice.NewService(db)
	tplSvc := contenttemplateservice.NewService(db, projSvc, nil)
	presSvc := presentationservice.NewService(db, tplSvc, nil, projSvc, nil, routes)

	// 首次收敛：恢复应识别已提交的自定义翻译路径并补齐物理软链，旧回执应被终结而不覆盖新发布。
	if _, err := presSvc.ConvergePendingReceipts(ctx); err != nil {
		t.Fatalf("ConvergePendingReceipts(1): %v", err)
	}
	scopedPub, err := publish.PublicationStoreForSpace(activeRoot, siteID)
	if err != nil {
		t.Fatalf("PublicationStoreForSpace: %v", err)
	}
	st, err := scopedPub.Inspect(customPath)
	if err != nil || st == nil || st.Kind != publish.PublicationPage || st.Locator == nil {
		t.Fatalf("恢复后自定义翻译路径应已激活，实际 st=%+v err=%v", st, err)
	}
	if got := strings.TrimPrefix(st.Locator.Key, "artifacts/"); got != newHash {
		t.Fatalf("自定义路径应指向新产物 %s，实际 %s", newHash, got)
	}
	if oldSt, _ := scopedPub.Inspect(oldPath); oldSt != nil && oldSt.Kind != publish.PublicationNone {
		t.Fatalf("旧回执不得把旧路径 %s 重新激活，实际 %+v", oldPath, oldSt)
	}

	assertReceiptState := func(id, want string) {
		t.Helper()
		var state string
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			return tx.Raw(`SELECT receipt_state FROM publication_receipts WHERE id = ?`, id).Scan(&state).Error
		}); err != nil {
			t.Fatalf("query receipt %s: %v", id, err)
		}
		if state != want {
			t.Fatalf("回执 %s 期望状态 %q，实际 %q", id, want, state)
		}
	}
	assertReceiptState(newReceiptID, "committed")
	assertReceiptState(staleReceiptID, "rolled_back")

	// 重复恢复必须幂等且不改变当前已激活路径。
	if _, err := presSvc.ConvergePendingReceipts(ctx); err != nil {
		t.Fatalf("ConvergePendingReceipts(2): %v", err)
	}
	st2, err := scopedPub.Inspect(customPath)
	if err != nil || st2 == nil || st2.Locator == nil || strings.TrimPrefix(st2.Locator.Key, "artifacts/") != newHash {
		t.Fatalf("重复恢复不应影响已激活自定义路径，实际 %+v err=%v", st2, err)
	}
	// 确认物理产物目录真实存在（避免仅内存假象）。
	if _, err := os.Stat(filepath.Join(artifactRoot, "artifacts", newHash, "index.html")); err != nil {
		t.Fatalf("期望物理产物文件存在: %v", err)
	}
}

type failingCheckoutGateway struct {
	calls atomic.Int32
}

func (g *failingCheckoutGateway) Initiate(context.Context, *paymentdto.InitiateReq) (*paymentdto.PaymentAction, error) {
	g.calls.Add(1)
	return nil, errors.New("模拟支付网关瞬时故障")
}

// TestBUS003CheckoutPortFailFastAndModes 验证：
// 1. 组合根 NewOrderModule / NewCartModule 缺少必需端口时启动期 fail-fast panic；
// 2. 目录模式在建单前被拒绝（零订单写入）；
// 3. 零元订单无需调用支付网关即可完成；
// 4. 订货模式网关故障时已创建订单与库存预占一致，返回 PaymentError 且不清空购物车。
func TestBUS003CheckoutPortFailFastAndModes(t *testing.T) {
	assertPanics := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s 缺少必需端口时必须 panic fail-fast", name)
			}
		}()
		fn()
	}

	dummyLink := func(membershipcontract.PurchaseSource) {}
	assertPanics("NewOrderModule(Product=nil)", func() {
		orderhttp.NewOrderModule(orderhttp.OrderDeps{LinkMembership: dummyLink})
	})
	assertPanics("NewOrderModule(Inventory=nil)", func() {
		orderhttp.NewOrderModule(orderhttp.OrderDeps{LinkMembership: dummyLink, Product: (*productservice.Service)(nil)})
	})
	assertPanics("NewCartModule(Orders=nil)", func() {
		carthttp.NewCartModule(carthttp.CartDeps{})
	})

	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projSvc := projectservice.NewService(db)
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "BUS-003 工程"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	invSvc := inventoryservice.NewService(db, projSvc, "", nil)
	sellable := true
	wh, err := invSvc.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: proj.ID, Code: "WHBUS3", Name: "主仓", IsDefault: true, Sellable: &sellable,
	})
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	mdSvc := masterdataservice.NewService(db, projSvc)
	prodSvc := productservice.NewService(db, projSvc, mdSvc, nil)
	prodSvc.Link(productservice.ProductLinkDeps{Inventory: invSvc})
	ordSvc := orderservice.NewService(orderservice.ServiceDeps{
		DB: db, Product: prodSvc, Inventory: invSvc, Projects: projSvc,
	})

	assertPanics("NewOrderModule(Inventory=nil, Product!=nil)", func() {
		orderhttp.NewOrderModule(orderhttp.OrderDeps{Platform: &platform.Platform{DB: db}, Product: prodSvc, LinkMembership: dummyLink})
	})
	assertPanics("NewCartModule(Payments=nil)", func() {
		carthttp.NewCartModule(carthttp.CartDeps{Platform: &platform.Platform{DB: db}, Orders: ordSvc, Product: prodSvc})
	})

	// 正式销售事实：真实SKU与默认规格，上架并投放到已激活站点；不靠裸库存或状态字段绕过资格。
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	domain := "bus3.example.test"
	siteID := support.ActivateBrowserSite(t, db, proj.ID, domain)
	entities, collections := core.NewEntitySourceRegistry(), core.NewCollectionRegistry()
	producthttp.RegisterProductSources(entities, collections, prodSvc)
	templateSvc := contenttemplateservice.NewService(db, projSvc, entities)
	presSvc := presentationservice.NewService(db, templateSvc, entities, projSvc, blockservice.NewService(db, projSvc, nil), pubservice.NewService(db), presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{Collections: collections, Products: prodSvc, Sites: projectservice.NewSiteService(db, nil)})
	tpl, err := templateSvc.Create(ctx, &templatedto.CreateReq{ProjectID: proj.ID, Name: "BUS003 商品详情", EntityType: "product", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading","type":"core.heading","props":{"text":"商品"},"bindings":{"text":{"field":"product.name"}}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := templateSvc.Activate(ctx, &templatedto.ActivateReq{ID: tpl.ID}); err != nil {
		t.Fatal(err)
	}
	targets := presentationservice.NewPublishTargetService(db)
	paidPrice, freePrice := 100.0, 0.0
	makeVariant := func(slug string, price float64) string {
		t.Helper()
		code := strings.ToUpper(slug + "-SKU")
		if _, err := invSvc.CreateSKU(ctx, &inventorydto.CreateSKUReq{ProjectID: proj.ID, SKUCode: code, Name: slug}); err != nil {
			t.Fatal(err)
		}
		p, err := prodSvc.Create(ctx, &productdto.CreateReq{ProjectID: proj.ID, Name: slug, Slug: slug, ProductType: "simple", DefaultPrice: &price, SimpleSKULines: []productdto.SKULineReq{{SKUCode: code, Qty: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		detail, err := prodSvc.Get(ctx, &productdto.GetReq{ProjectID: proj.ID, ID: p.ID})
		if err != nil || len(detail.Variants) != 1 {
			t.Fatalf("默认规格: %+v %v", detail, err)
		}
		v, err := prodSvc.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: proj.ID, ID: detail.Variants[0].ID, SKUCode: &code})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := invSvc.ChangeStock(ctx, &inventorydto.ChangeStockReq{ProjectID: proj.ID, Direction: "in", ReasonCode: "purchase_in", SourceType: "manual", Lines: []inventorydto.StockChangeLineReq{{SKUCode: code, WarehouseID: wh.ID, Quantity: 10}}}); err != nil {
			t.Fatal(err)
		}
		if err := prodSvc.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: proj.ID, ID: p.ID, Status: productenums.StatusPublished}); err != nil {
			t.Fatal(err)
		}
		if _, err := targets.SetTarget(ctx, proj.ID, siteID, "product", p.ID, true, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: proj.ID, SiteID: siteID, TemplateID: tpl.ID, EntityType: "product", EntityID: p.ID, URLPath: "/products/" + slug}); err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	paidVarID := makeVariant("bus3-paid", paidPrice)
	freeVarID := makeVariant("bus3-free", freePrice)

	ctx = cartservice.WithSiteScope(ctx, siteID, domain)
	gw := &failingCheckoutGateway{}
	cartSvc := cartservice.NewService(ordSvc, prodSvc, gw, "bus003-secret-32-bytes-key-12345", projSvc, db, nil, nil)

	ship := ordercontract.OrderAddress{Name: "测试买家", Phone: "13800000000", Country: "CN", City: "上海", Address: "南京路 1 号"}

	// 1. 订货模式网关故障：订单已建、库存已预占、返回 PaymentError 且购物车不被清空。
	snapPaid, err := cartSvc.Add(ctx, &cartdto.CartAddReq{ProjectID: proj.ID, VariantID: paidVarID, Quantity: 2})
	if err != nil {
		t.Fatalf("add paid item: %v", err)
	}
	resPaid, err := cartSvc.Checkout(ctx, &cartdto.CartCheckoutReq{
		ProjectID: proj.ID, Cookie: snapPaid.Cookie, Email: "paid@example.com", Name: "买家", Phone: "13800000000",
		Shipping: ship, PaymentMethod: "fake", RequestID: "bus3-paid-1",
	})
	if err != nil {
		t.Fatalf("网关故障时应区分「订单已创建但支付失败」，不应丢失订单句柄: %v", err)
	}
	if resPaid.OrderID == 0 || resPaid.PaymentError != cartenums.ErrPaymentFailed || resPaid.Paid {
		t.Fatalf("网关故障响应异常: %+v", resPaid)
	}
	if resPaid.Cookie != "" {
		t.Fatalf("支付发起失败不得返回空购物车 Cookie 覆盖用户原购物车")
	}
	if gw.calls.Load() != 1 {
		t.Fatalf("期望支付网关调用 1 次，实际 %d", gw.calls.Load())
	}
	var paidReserved int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, proj.ID); err != nil {
			return err
		}
		return tx.Raw(`SELECT reserved_quantity FROM inventory_stocks WHERE project_id = ? AND sku_code = 'BUS3-PAID-SKU'`, proj.ID).Scan(&paidReserved).Error
	}); err != nil {
		t.Fatal(err)
	}
	if paidReserved != 2 {
		t.Fatalf("网关故障时已创建订单应保留库存预占 2，实际 %d", paidReserved)
	}

	// 2. 零元模式：无需调用支付网关直接完成。
	snapFree, err := cartSvc.Add(ctx, &cartdto.CartAddReq{ProjectID: proj.ID, VariantID: freeVarID, Quantity: 1})
	if err != nil {
		t.Fatalf("add free item: %v", err)
	}
	resFree, err := cartSvc.Checkout(ctx, &cartdto.CartCheckoutReq{
		ProjectID: proj.ID, Cookie: snapFree.Cookie, Email: "free@example.com", Name: "买家", Phone: "13800000000",
		Shipping: ship, RequestID: "bus3-free-1",
	})
	if err != nil {
		t.Fatalf("零元订单结账失败: %v", err)
	}
	if !resFree.Paid || resFree.PaymentError != "" {
		t.Fatalf("零元订单应直接入账成功: %+v", resFree)
	}
	if gw.calls.Load() != 1 {
		t.Fatalf("零元订单不应调用支付网关，调用次数=%d", gw.calls.Load())
	}

	// 3. 目录模式：在建单前直接拒绝，不产生订单。
	// 走商品设置的真实写入口，提交后必须立即失效此前加购和结账读到的设置。
	settings, err := prodSvc.GetProductSettings(ctx, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	settings.CatalogMode = true
	if err := prodSvc.SaveProductSettings(ctx, proj.ID, settings, "1", "测试管理员"); err != nil {
		t.Fatalf("switch catalog mode: %v", err)
	}
	var beforeOrders int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, proj.ID); err != nil {
			return err
		}
		return tx.Raw(`SELECT COUNT(*) FROM orders WHERE project_id = ?`, proj.ID).Scan(&beforeOrders).Error
	}); err != nil {
		t.Fatal(err)
	}
	resCatalog, err := cartSvc.Checkout(ctx, &cartdto.CartCheckoutReq{
		ProjectID: proj.ID, Cookie: snapPaid.Cookie, Email: "cat@example.com", Name: "买家", Phone: "13800000000",
		Shipping: ship, RequestID: "bus3-catalog-1",
	})
	if fact, ok := facing.FactOf(err); !ok || fact.Key != cartenums.ErrInvalidParam || resCatalog != nil {
		t.Fatalf("目录模式必须拒绝结账，实际 result=%+v err=%v", resCatalog, err)
	}
	if calls := gw.calls.Load(); calls != 1 {
		t.Fatalf("目录模式不得发起支付，网关累计调用 %d 次", calls)
	}
	var afterOrders int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, proj.ID); err != nil {
			return err
		}
		return tx.Raw(`SELECT COUNT(*) FROM orders WHERE project_id = ?`, proj.ID).Scan(&afterOrders).Error
	}); err != nil {
		t.Fatal(err)
	}
	if afterOrders != beforeOrders {
		t.Fatalf("目录模式拒绝结账不得产生新订单: before=%d after=%d", beforeOrders, afterOrders)
	}
}

type fakeRefundGateway struct {
	driver      string
	refundCalls atomic.Int32
	refundFn    func(*outbound.RefundReq) (*outbound.RefundResp, error)
	webhookFn   func(*outbound.RawWebhookReq) (*outbound.WebhookEvent, error)
}

func (g *fakeRefundGateway) Driver() string { return g.driver }
func (g *fakeRefundGateway) Spec() outbound.DriverSpec {
	return outbound.DriverSpec{Driver: g.driver, Title: "Fake", ActionMode: paymentdto.ActionRedirect}
}
func (g *fakeRefundGateway) ValidateConfig(map[string]any, map[string]string) error { return nil }
func (g *fakeRefundGateway) TestConnection(context.Context, outbound.ChannelRuntimeConfig) error {
	return nil
}
func (g *fakeRefundGateway) Initiate(context.Context, outbound.ChannelRuntimeConfig, *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	return nil, outbound.ErrUnsupported
}
func (g *fakeRefundGateway) VerifyWebhook(_ context.Context, _ outbound.ChannelRuntimeConfig, in *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	return g.webhookFn(in)
}
func (g *fakeRefundGateway) Query(context.Context, outbound.ChannelRuntimeConfig, *outbound.QueryReq) (*outbound.QueryResp, error) {
	return nil, outbound.ErrUnsupported
}
func (g *fakeRefundGateway) Refund(_ context.Context, _ outbound.ChannelRuntimeConfig, in *outbound.RefundReq) (*outbound.RefundResp, error) {
	g.refundCalls.Add(1)
	return g.refundFn(in)
}
func (g *fakeRefundGateway) SupportsRefund() bool { return true }

// TestBUS004RefundConvergenceAndIdempotency 用模拟支付驱动（零真实网络）覆盖：
// 超时/未知、明确拒绝（释放额度并清 ref）、迟到成功 webhook（非 external_app 驱动）、
// 重复 webhook、冲突交易号拒绝、订单重试收敛至终态且不重复退款。
func TestBUS004RefundConvergenceAndIdempotency(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projSvc := projectservice.NewService(db)
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "BUS-004 工程"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	ordSvc := orderservice.NewService(orderservice.ServiceDeps{DB: db, Projects: projSvc})

	var nextWebhook *outbound.WebhookEvent
	gw := &fakeRefundGateway{
		driver: "stripe",
		webhookFn: func(*outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
			return nextWebhook, nil
		},
	}
	paySvc := paymentservice.NewService(db, ordSvc, map[string]outbound.Gateway{"stripe": gw}, "bus004-cipher-secret-32-bytes!!")
	ordSvc.LinkRefund(paySvc)

	if err := paySvc.SaveChannel(ctx, &paymentdto.ChannelWriteReq{
		ProjectID: proj.ID, Code: "fake_card", Driver: "stripe", Title: "Fake Card",
		Mode: "sandbox", Enabled: true, Currencies: []string{"USD"},
	}); err != nil {
		t.Fatalf("SaveChannel: %v", err)
	}

	seedPaidOrder := func(orderNo, tradeNo string, amount int64) uint64 {
		t.Helper()
		var orderID uint64
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			now := time.Now().UTC()
			ord := &ordermodel.OrderEntity{
				ProjectID: proj.ID, OrderNo: orderNo, Status: ordermodel.OrderStatusPaid,
				Currency: "USD", Total: amount, Subtotal: amount, NetSubtotal: amount, CustomerEmail: "buyer@example.com",
				TransactionID: tradeNo, PaymentMethod: "fake_card", PaidAt: &now, CreateTime: now, UpdateTime: now,
				Attribution: []byte("{}"), DiscountDetails: []byte("[]"),
			}
			if err := ordermodel.NewOrderModel(db).CreateTx(ctx, tx, ord); err != nil {
				return err
			}
			orderID = ord.ID
			var chID string
			if err := tx.Raw(`SELECT id FROM payment_channels WHERE project_id = ? AND code = 'fake_card'`, proj.ID).Scan(&chID).Error; err != nil {
				return err
			}
			charge := &paymentmodel.Transaction{
				ID: uuid.NewString(), ProjectID: proj.ID, OrderID: orderID, OrderNo: orderNo,
				ChannelID: chID, ChannelCode: "fake_card", Driver: "stripe", Kind: "charge",
				Status: "succeeded", Currency: "USD", AmountMinor: amount,
				IdempotencyKey: "charge:" + orderNo, ProviderTradeNo: tradeNo,
				ActionPayload: map[string]any{}, PaidAt: &now, CreateTime: now, UpdateTime: now,
			}
			return tx.Create(charge).Error
		}); err != nil {
			t.Fatalf("seed paid order %s: %v", orderNo, err)
		}
		return orderID
	}

	getOrder := func(id uint64) ordermodel.OrderEntity {
		t.Helper()
		var ord ordermodel.OrderEntity
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			return tx.Where("id = ?", id).First(&ord).Error
		}); err != nil {
			t.Fatalf("get order %d: %v", id, err)
		}
		return ord
	}
	getRefundTx := func(refundNo string) paymentmodel.Transaction {
		t.Helper()
		var row paymentmodel.Transaction
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			return tx.Where("idempotency_key = ?", "refund:"+refundNo).First(&row).Error
		}); err != nil {
			t.Fatalf("get refund tx %s: %v", refundNo, err)
		}
		return row
	}

	// 场景 A：明确拒绝 -> 退款 tx=failed（不占额度），订单清 original_refund_ref 保持 paid。
	rejectOrderID := seedPaidOrder("ORD-BUS4-REJ", "ch_rej", 5000)
	gw.refundFn = func(*outbound.RefundReq) (*outbound.RefundResp, error) {
		return &outbound.RefundResp{Status: "failed"}, nil
	}
	err = ordSvc.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: rejectOrderID, Original: true, Reason: "拒退测试"})
	if !errors.Is(err, orderenums.Err(orderenums.ErrOriginalRefundFailed)) {
		t.Fatalf("明确拒绝应返回 ErrOriginalRefundFailed，实际 %v", err)
	}
	if ord := getOrder(rejectOrderID); ord.Status != ordermodel.OrderStatusPaid || ord.OriginalRefundRef != "" {
		t.Fatalf("明确拒绝后订单应保持 paid 且清空 original_refund_ref，实际 %+v", ord)
	}
	if rtx := getRefundTx("order-ORD-BUS4-REJ"); rtx.Status != "failed" {
		t.Fatalf("明确拒绝后退款流水应为 failed，实际 %s", rtx.Status)
	}
	var reserved int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, proj.ID); err != nil {
			return err
		}
		var rerr error
		reserved, rerr = paymentmodel.NewStore(db).ReservedRefundsTx(tx, proj.ID, rejectOrderID)
		return rerr
	}); err != nil || reserved != 0 {
		t.Fatalf("failed 退款不应继续占用额度: reserved=%d err=%v", reserved, err)
	}

	// 场景 B：超时/未知 -> pending -> 重试不重复调网关 -> 迟到成功 webhook -> 重复 webhook 幂等 -> 订单收敛 refunded。
	timeoutOrderID := seedPaidOrder("ORD-BUS4-TMO", "ch_tmo", 8800)
	gw.refundCalls.Store(0)
	gw.refundFn = func(*outbound.RefundReq) (*outbound.RefundResp, error) {
		return nil, context.DeadlineExceeded
	}
	err = ordSvc.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: timeoutOrderID, Original: true, Reason: "超时测试"})
	if !errors.Is(err, orderenums.Err(orderenums.ErrOriginalRefundPending)) {
		t.Fatalf("网关超时应返回 ErrOriginalRefundPending，实际 %v", err)
	}
	if ord := getOrder(timeoutOrderID); ord.Status != ordermodel.OrderStatusPaid || ord.OriginalRefundRef != "order-ORD-BUS4-TMO" {
		t.Fatalf("超时后订单应保持 paid 并记录 original_refund_ref，实际 %+v", ord)
	}
	if rtx := getRefundTx("order-ORD-BUS4-TMO"); rtx.Status != "pending" || rtx.ProviderTradeNo != "" {
		t.Fatalf("超时后退款流水应保持 pending 且无 provider_trade_no，实际 %+v", rtx)
	}

	// 未知状态下重复发起：不得重复调用网关。
	err = ordSvc.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: timeoutOrderID, Original: true, Reason: "重复重试"})
	if !errors.Is(err, orderenums.Err(orderenums.ErrOriginalRefundPending)) {
		t.Fatalf("pending 重试应继续返回 ErrOriginalRefundPending，实际 %v", err)
	}
	if gw.refundCalls.Load() != 1 {
		t.Fatalf("同一退款号重试不得重复调用网关，实际 %d", gw.refundCalls.Load())
	}

	// 迟到成功 webhook 到达（非 external_app 驱动）。
	nextWebhook = &outbound.WebhookEvent{
		EventType:       outbound.EventRefunded,
		OrderNo:         "ORD-BUS4-TMO",
		RefundNo:        "order-ORD-BUS4-TMO",
		ProviderTradeNo: "re_late_001",
		Currency:        "USD",
		AmountMinor:     8800,
		AckBody:         "ok",
	}
	if _, err := paySvc.HandleWebhook(ctx, proj.ID, "fake_card", &outbound.RawWebhookReq{Direction: "webhook"}); err != nil {
		t.Fatalf("迟到成功退款 webhook 应匹配 pending 流水并成功处理: %v", err)
	}
	// 重复 webhook 必须幂等。
	if _, err := paySvc.HandleWebhook(ctx, proj.ID, "fake_card", &outbound.RawWebhookReq{Direction: "webhook"}); err != nil {
		t.Fatalf("重复退款 webhook 必须幂等通过: %v", err)
	}
	// 冲突交易号必须拒绝（防重退/串单）。
	nextWebhook = &outbound.WebhookEvent{
		EventType:       outbound.EventRefunded,
		OrderNo:         "ORD-BUS4-TMO",
		RefundNo:        "order-ORD-BUS4-TMO",
		ProviderTradeNo: "re_conflict_999",
		Currency:        "USD",
		AmountMinor:     8800,
	}
	if _, err := paySvc.HandleWebhook(ctx, proj.ID, "fake_card", &outbound.RawWebhookReq{Direction: "webhook"}); err == nil {
		t.Fatalf("同一退款号携不同 provider_trade_no 的回执必须被拒绝")
	} else if !errors.Is(err, paymentenums.Err(paymentenums.Mismatch)) {
		t.Fatalf("冲突退款回执期望 %s，实际 %v", paymentenums.Mismatch, err)
	}

	// 再次执行 RefundOrder 收敛订单终态（不得再次调用网关）。
	if err := ordSvc.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: timeoutOrderID, Original: true, Reason: "收敛"}); err != nil {
		t.Fatalf("迟到成功后收敛订单失败: %v", err)
	}
	// 已终态再次调用必须幂等。
	if err := ordSvc.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: timeoutOrderID, Original: true, Reason: "终态幂等"}); err != nil {
		t.Fatalf("终态订单重复 RefundOrder 应幂等成功: %v", err)
	}
	if gw.refundCalls.Load() != 1 {
		t.Fatalf("整个收敛生命周期网关只能被调用 1 次，实际 %d", gw.refundCalls.Load())
	}
	finalOrd := getOrder(timeoutOrderID)
	if finalOrd.Status != ordermodel.OrderStatusRefunded || finalOrd.OriginalRefundRef != "" || finalOrd.TransactionID != "re_late_001" {
		t.Fatalf("订单应收敛为 refunded 且记录退款单号，实际 %+v", finalOrd)
	}
	var feeCnt int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, proj.ID); err != nil {
			return err
		}
		return tx.Raw(`SELECT COUNT(*) FROM order_fees WHERE order_id = ? AND kind = 'refund'`, timeoutOrderID).Scan(&feeCnt).Error
	}); err != nil {
		t.Fatal(err)
	}
	if feeCnt != 1 {
		t.Fatalf("退款费用记录应恰好 1 条（不重复记账），实际 %d", feeCnt)
	}
}
