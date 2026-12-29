package presentationservice_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockservice "go_wp/internal/module/block/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	l10nservice "go_wp/internal/module/l10n/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

type safeSpyPublicationService struct {
	pubcontract.PublicationService
	mu            sync.Mutex
	refreshedDirs []string
	failRefresh   atomic.Bool
}

var errInjectedRefreshFailed = errors.New("injected RefreshSiteFiles failure")

func (s *safeSpyPublicationService) RefreshSiteFiles(ctx context.Context, projectID, baseURL, dir string,
	langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) error {
	s.mu.Lock()
	s.refreshedDirs = append(s.refreshedDirs, dir)
	s.mu.Unlock()
	if s.failRefresh.Load() {
		return errInjectedRefreshFailed
	}
	return s.PublicationService.RefreshSiteFiles(ctx, projectID, baseURL, dir, langs, defaultLang, siteLangMode, sitemapMode, notFoundHTML)
}

func (s *safeSpyPublicationService) resetRefreshedDirs() {
	s.mu.Lock()
	s.refreshedDirs = nil
	s.mu.Unlock()
}

func (s *safeSpyPublicationService) getRefreshedDirs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.refreshedDirs))
	copy(out, s.refreshedDirs)
	return out
}

type withdrawRaceEnv struct {
	ctx       context.Context
	db        *gorm.DB
	projID    string
	siteAID   string
	siteBID   string
	prodID    string
	urlPath   string
	instA     *presentationdto.InstanceResp
	instB     *presentationdto.InstanceResp
	spaceA    string
	pubA      *publish.LocalPublicationStore
	pubB      *publish.LocalPublicationStore
	presSvc   *presentationservice.Service
	targetSvc *presentationservice.PublishTargetService
	prodSvc   *productservice.Service
	spyPub    *safeSpyPublicationService
}

func setupWithdrawRaceEnv(t *testing.T) *withdrawRaceEnv {
	t.Helper()
	ctx := context.Background()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())

	db := support.NewMigratedPGTestDB(t)
	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)

	suffix := uuid.NewString()[:6]
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{
		Name:        "投放撤回并发-" + suffix,
		DefaultLang: "zh-CN",
	})
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("schema.Apply failed: %v", err)
	}
	siteA, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "race-a-" + suffix,
		Name:          "Site A",
		PrimaryDomain: "race-a-" + suffix + ".example.com",
	})
	if err != nil {
		t.Fatalf("create site A failed: %v", err)
	}
	siteB, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "race-b-" + suffix,
		Name:          "Site B",
		PrimaryDomain: "race-b-" + suffix + ".example.com",
	})
	if err != nil {
		t.Fatalf("create site B failed: %v", err)
	}

	entityReg := core.NewEntitySourceRegistry()
	collectionReg := core.NewCollectionRegistry()
	mdSvc := masterdataservice.NewService(db, projSvc)
	l10nSvc := l10nservice.New(l10nservice.Deps{DB: db, Registry: l10n.NewRegistry()})
	prodSvc := productservice.NewService(db, projSvc, mdSvc, l10nSvc)
	producthttp.RegisterProductSources(entityReg, collectionReg, prodSvc)
	tplSvc := contenttemplateservice.NewService(db, projSvc, entityReg)
	blockSvc := blockservice.NewService(db, projSvc, nil)
	realPubSvc := publicationservice.NewService(db)
	spyPub := &safeSpyPublicationService{PublicationService: realPubSvc}
	presSvc := presentationservice.NewService(db, tplSvc, entityReg, projSvc, blockSvc, spyPub, presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{
		Collections: collectionReg,
		Sites:       siteSvc,
	})
	prodSvc.Link(productservice.ProductLinkDeps{
		Templates:     tplSvc,
		Presentations: presSvc,
	})

	targetSvc := presentationservice.NewPublishTargetService(db)
	targetSvc.Link(presentationservice.PublishTargetLinkDeps{
		Routes:   spyPub,
		Projects: projSvc,
	})

	price := 299.0
	slug := "race-prod-" + suffix
	prod, err := prodSvc.Create(ctx, &productdto.CreateReq{
		ProjectID:    proj.ID,
		Name:         "并发测试商品",
		Slug:         slug,
		DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	published := productenums.StatusPublished
	if _, err := prodSvc.Update(ctx, &productdto.UpdateReq{
		ID:        prod.ID,
		ProjectID: proj.ID,
		Status:    &published,
	}); err != nil {
		t.Fatalf("publish product failed: %v", err)
	}

	urlPath := "/products/" + slug
	if _, err := targetSvc.SetTarget(ctx, proj.ID, siteA.ID, "product", prod.ID, true, json.RawMessage(`{}`)); err != nil {
		t.Fatalf("SetTarget(A, true) failed: %v", err)
	}
	if _, err := targetSvc.SetTarget(ctx, proj.ID, siteB.ID, "product", prod.ID, true, json.RawMessage(`{}`)); err != nil {
		t.Fatalf("SetTarget(B, true) failed: %v", err)
	}
	instA, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID:    proj.ID,
		SiteID:       siteA.ID,
		EntityType:   "product",
		EntityID:     prod.ID,
		URLPath:      urlPath,
		InstanceRole: "detail",
	})
	if err != nil {
		t.Fatalf("CreateInstance(siteA) failed: %v", err)
	}
	instB, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID:    proj.ID,
		SiteID:       siteB.ID,
		EntityType:   "product",
		EntityID:     prod.ID,
		URLPath:      urlPath,
		InstanceRole: "detail",
	})
	if err != nil {
		t.Fatalf("CreateInstance(siteB) failed: %v", err)
	}

	spaceA, err := publish.SpaceRoot(publish.ActiveRoot(), siteA.ID)
	if err != nil {
		t.Fatalf("SpaceRoot(A) failed: %v", err)
	}
	pubA, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteA.ID)
	if err != nil {
		t.Fatalf("PublicationStoreForSpace(A) failed: %v", err)
	}
	pubB, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteB.ID)
	if err != nil {
		t.Fatalf("PublicationStoreForSpace(B) failed: %v", err)
	}

	return &withdrawRaceEnv{
		ctx:       ctx,
		db:        db,
		projID:    proj.ID,
		siteAID:   siteA.ID,
		siteBID:   siteB.ID,
		prodID:    prod.ID,
		urlPath:   urlPath,
		instA:     instA,
		instB:     instB,
		spaceA:    spaceA,
		pubA:      pubA,
		pubB:      pubB,
		presSvc:   presSvc,
		targetSvc: targetSvc,
		prodSvc:   prodSvc,
		spyPub:    spyPub,
	}
}

func (e *withdrawRaceEnv) countActiveRoutes(t *testing.T, siteID string) int64 {
	t.Helper()
	var cnt int64
	if err := rls.InProjectScope(e.ctx, e.db, e.projID, func(tx *gorm.DB) error {
		return tx.Table("page_routes").
			Where("project_id = ? AND site_id = ? AND path = ? AND route_kind = 'active'", e.projID, siteID, e.urlPath).
			Count(&cnt).Error
	}); err != nil {
		t.Fatalf("count page_routes(%s) failed: %v", siteID, err)
	}
	return cnt
}

func (e *withdrawRaceEnv) productVisibleInCatalog(t *testing.T, siteID string) bool {
	t.Helper()
	cat, err := e.prodSvc.PublicCatalog(e.ctx, &productdto.PublicCatalogReq{
		ProjectID: e.projID,
		SiteID:    siteID,
		Lang:      "zh-CN",
		Page:      1,
		PageSize:  20,
	})
	if err != nil {
		t.Fatalf("PublicCatalog(%s) failed: %v", siteID, err)
	}
	return containsCatalogProduct(cat, e.prodID)
}

func (e *withdrawRaceEnv) assertSiteBIntact(t *testing.T) {
	t.Helper()
	if st, err := e.pubB.Inspect(e.urlPath); err != nil || st.Kind == publish.PublicationNone {
		t.Fatalf("expected site B symlink intact, state=%+v err=%v", st, err)
	}
	if cnt := e.countActiveRoutes(t, e.siteBID); cnt != 1 {
		t.Fatalf("expected site B active routes=1, got %d", cnt)
	}
	targetB, err := presentationmodel.NewPublishTargetModel(e.db).Get(e.ctx, e.projID, e.siteBID, "product", e.prodID)
	if err != nil || !targetB.Enabled {
		t.Fatalf("expected site B target enabled=true, target=%+v err=%v", targetB, err)
	}
}

func symlinkPathForActive(spaceRoot, urlPath string) (string, error) {
	norm, err := publish.NormalizeURL(urlPath)
	if err != nil {
		return "", err
	}
	trimmed := norm
	for len(trimmed) > 0 && trimmed[0] == '/' {
		trimmed = trimmed[1:]
	}
	if trimmed == "" {
		return filepath.Join(spaceRoot, "index"), nil
	}
	return filepath.Join(spaceRoot, filepath.FromSlash(trimmed)), nil
}

// TestPublishTargetWithdrawConcurrentWithRebuild 验证并发执行 RebuildInstance 与 SetTarget(A, false)
// 在 -race 下零数据竞争，且每轮最终若 site_publish_targets.enabled == false，
// 站点 A 绝无残留软链、page_routes 无 active 路由、presentation_publications.artifact_id 必为 NULL，站点 B 不受影响。
func TestPublishTargetWithdrawConcurrentWithRebuild(t *testing.T) {
	env := setupWithdrawRaceEnv(t)
	targetModel := presentationmodel.NewPublishTargetModel(env.db)
	presModel := presentationmodel.NewModel(env.db)

	const rounds = 8
	const rebuildWorkers = 3
	const withdrawWorkers = 2

	var totalRebuildOK, totalRebuildRejected atomic.Int64

	for round := 1; round <= rounds; round++ {
		// 每轮开始前确保站点 A 处于启用并已发布状态，制造真实的发布-撤回竞态窗口
		if _, err := env.targetSvc.SetTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID, true, json.RawMessage(`{}`)); err != nil {
			t.Fatalf("round %d: SetTarget(A, true) failed: %v", round, err)
		}
		if err := env.presSvc.RebuildInstance(env.ctx, env.instA.ID); err != nil {
			t.Fatalf("round %d: initial RebuildInstance(A) failed: %v", round, err)
		}
		if st, err := env.pubA.Inspect(env.urlPath); err != nil || st.Kind == publish.PublicationNone {
			t.Fatalf("round %d: expected site A symlink present before race, state=%+v err=%v", round, st, err)
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		var withdrawErrs sync.Map

		for i := 0; i < rebuildWorkers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				// 允许因撤回导致的 409 / 状态推进拒绝，但不允许出现未预期损坏
				if err := env.presSvc.RebuildInstance(env.ctx, env.instA.ID); err != nil {
					totalRebuildRejected.Add(1)
				} else {
					totalRebuildOK.Add(1)
				}
			}()
		}

		for i := 0; i < withdrawWorkers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-start
				if _, err := env.targetSvc.SetTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID, false, json.RawMessage(`{}`)); err != nil {
					withdrawErrs.Store(idx, err)
				}
			}(i)
		}

		close(start)
		wg.Wait()

		withdrawErrs.Range(func(k, v any) bool {
			t.Fatalf("round %d: SetTarget(A, false) worker %v failed: %v", round, k, v)
			return true
		})

		targetA, err := targetModel.Get(env.ctx, env.projID, env.siteAID, "product", env.prodID)
		if err != nil {
			t.Fatalf("round %d: Get targetA failed: %v", round, err)
		}
		if targetA.Enabled {
			t.Fatalf("round %d: expected targetA enabled=false after concurrent withdraws", round)
		}

		// 核心不变量：只要 enabled == false，物理面、路由、账本与实例状态必须一致下线（旧发布绝未复活）
		if st, err := env.pubA.Inspect(env.urlPath); err != nil || st.Kind != publish.PublicationNone {
			t.Fatalf("round %d: expected site A symlink removed when enabled=false, state=%+v err=%v", round, st, err)
		}
		if cnt := env.countActiveRoutes(t, env.siteAID); cnt != 0 {
			t.Fatalf("round %d: expected site A active routes=0 when enabled=false, got %d", round, cnt)
		}
		pubRowA, err := presModel.GetPublication(env.ctx, env.instA.ID, "zh-CN")
		if err != nil {
			t.Fatalf("round %d: GetPublication(A) failed: %v", round, err)
		}
		if pubRowA.ArtifactID != nil {
			t.Fatalf("round %d: expected publication A artifact_id=NULL when enabled=false, got %v", round, *pubRowA.ArtifactID)
		}
		instRowA, err := presModel.GetInstance(env.ctx, env.projID, env.instA.ID)
		if err != nil {
			t.Fatalf("round %d: GetInstance(A) failed: %v", round, err)
		}
		if instRowA.ActiveArtifactID != nil || !instRowA.Stale {
			t.Fatalf("round %d: expected instA active_artifact_id=NULL and stale=true, got active=%v stale=%v",
				round, instRowA.ActiveArtifactID, instRowA.Stale)
		}

		env.assertSiteBIntact(t)
	}
	t.Logf("concurrent race summary: rounds=%d rebuildOK=%d rebuildRejected=%d",
		rounds, totalRebuildOK.Load(), totalRebuildRejected.Load())
}

// TestPublishTargetWithdrawIdempotentRecovery 验证撤回后置失败后的幂等恢复能力与代次语义：
// 1. RefreshSiteFiles 失败后 DB 已停用且 revision 已递增；
// 2. 物理软链残留时再次调用 DisableTarget 不会因已停用而跳过，能幂等清理残留物理软链并刷新站点文件；
// 3. 站点 B 全程不受影响；
// 4. 重新 SetTarget(A, true) 不会自动把已清空/已下线的旧产物重新上线。
func TestPublishTargetWithdrawIdempotentRecovery(t *testing.T) {
	env := setupWithdrawRaceEnv(t)
	targetModel := presentationmodel.NewPublishTargetModel(env.db)
	presModel := presentationmodel.NewModel(env.db)

	targetBefore, err := targetModel.Get(env.ctx, env.projID, env.siteAID, "product", env.prodID)
	if err != nil {
		t.Fatalf("Get targetA before withdraw failed: %v", err)
	}

	// 记录原物理软链的路径与目标，用于模拟首次撤回后物理软链残留
	linkPath, err := symlinkPathForActive(env.spaceA, env.urlPath)
	if err != nil {
		t.Fatalf("symlinkPathForActive failed: %v", err)
	}
	linkTarget, err := os.Readlink(linkPath)
	if err != nil {
		t.Fatalf("Readlink(%s) failed: %v", linkPath, err)
	}

	// 1. 注入 RefreshSiteFiles 失败执行首次撤回
	env.spyPub.failRefresh.Store(true)
	env.spyPub.resetRefreshedDirs()
	if _, err := env.targetSvc.SetTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID, false, json.RawMessage(`{}`)); err == nil {
		t.Fatalf("expected SetTarget(A, false) to fail when RefreshSiteFiles fails")
	} else if !errors.Is(err, errInjectedRefreshFailed) {
		t.Fatalf("expected injected refresh error, got: %v", err)
	}

	targetAfterFail, err := targetModel.Get(env.ctx, env.projID, env.siteAID, "product", env.prodID)
	if err != nil {
		t.Fatalf("Get targetA after failed refresh failed: %v", err)
	}
	if targetAfterFail.Enabled {
		t.Fatalf("expected targetA enabled=false even when RefreshSiteFiles fails")
	}
	if targetAfterFail.Revision <= targetBefore.Revision {
		t.Fatalf("expected targetA revision incremented on failed refresh: before=%d after=%d",
			targetBefore.Revision, targetAfterFail.Revision)
	}
	if cnt := env.countActiveRoutes(t, env.siteAID); cnt != 0 {
		t.Fatalf("expected site A active routes=0 after DB commit, got %d", cnt)
	}
	pubAfterFail, err := presModel.GetPublication(env.ctx, env.instA.ID, "zh-CN")
	if err != nil {
		t.Fatalf("GetPublication(A) after failed refresh failed: %v", err)
	}
	if pubAfterFail.ArtifactID != nil {
		t.Fatalf("expected publication A artifact_id=NULL after DB commit, got %v", *pubAfterFail.ArtifactID)
	}

	// 2. 人工放回物理软链，模拟首次撤回时物理删除也失败/残留
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if _, err := os.Lstat(linkPath); os.IsNotExist(err) {
		if err := os.Symlink(linkTarget, linkPath); err != nil {
			t.Fatalf("restore residual symlink failed: %v", err)
		}
	}
	if st, err := env.pubA.Inspect(env.urlPath); err != nil || st.Kind == publish.PublicationNone {
		t.Fatalf("expected residual symlink present before recovery, state=%+v err=%v", st, err)
	}

	// 3. 恢复 RefreshSiteFiles 并再次调用 DisableTarget（幂等恢复）
	env.spyPub.failRefresh.Store(false)
	env.spyPub.resetRefreshedDirs()
	if err := env.targetSvc.DisableTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID); err != nil {
		t.Fatalf("DisableTarget(A) recovery failed: %v", err)
	}

	targetAfterRecovery, err := targetModel.Get(env.ctx, env.projID, env.siteAID, "product", env.prodID)
	if err != nil {
		t.Fatalf("Get targetA after recovery failed: %v", err)
	}
	if targetAfterRecovery.Enabled {
		t.Fatalf("expected targetA enabled=false after recovery")
	}
	if targetAfterRecovery.Revision <= targetAfterFail.Revision {
		t.Fatalf("expected targetA revision monotonically incremented on DisableTarget recovery: fail=%d recovery=%d",
			targetAfterFail.Revision, targetAfterRecovery.Revision)
	}
	if st, err := env.pubA.Inspect(env.urlPath); err != nil || st.Kind != publish.PublicationNone {
		t.Fatalf("expected residual symlink cleaned by idempotent DisableTarget, state=%+v err=%v", st, err)
	}
	refreshed := env.spyPub.getRefreshedDirs()
	if len(refreshed) != 1 || refreshed[0] != env.spaceA {
		t.Fatalf("expected RefreshSiteFiles called strictly for site A %q on recovery, got %v", env.spaceA, refreshed)
	}
	env.assertSiteBIntact(t)

	// 4. 模拟物理软链删除本身失败（非空目录占位触发 os.Remove 错误），验证 DB 已停用、revision 已递增且 RefreshSiteFiles 仍被执行
	if err := os.MkdirAll(filepath.Join(linkPath, "stuck"), 0o755); err != nil {
		t.Fatalf("create blocking dir failed: %v", err)
	}
	env.spyPub.resetRefreshedDirs()
	if err := env.targetSvc.DisableTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID); err == nil {
		t.Fatalf("expected DisableTarget(A) to fail when physical path cannot be removed")
	}
	targetAfterDeactFail, err := targetModel.Get(env.ctx, env.projID, env.siteAID, "product", env.prodID)
	if err != nil {
		t.Fatalf("Get targetA after physical deactivate failure failed: %v", err)
	}
	if targetAfterDeactFail.Enabled || targetAfterDeactFail.Revision <= targetAfterRecovery.Revision {
		t.Fatalf("expected targetA disabled with incremented revision after physical failure: prev=%d got=%+v",
			targetAfterRecovery.Revision, targetAfterDeactFail)
	}
	if refreshedAfterDeactFail := env.spyPub.getRefreshedDirs(); len(refreshedAfterDeactFail) != 1 || refreshedAfterDeactFail[0] != env.spaceA {
		t.Fatalf("expected RefreshSiteFiles still called for site A %q even when physical deactivate fails, got %v",
			env.spaceA, refreshedAfterDeactFail)
	}
	// 移除阻塞目录并放回残留软链，再用 SetTarget(A, false) 验证幂等恢复
	if err := os.RemoveAll(linkPath); err != nil {
		t.Fatalf("remove blocking dir failed: %v", err)
	}
	if err := os.Symlink(linkTarget, linkPath); err != nil {
		t.Fatalf("restore residual symlink for SetTarget recovery failed: %v", err)
	}
	resSetFalse, err := env.targetSvc.SetTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID, false, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("SetTarget(A, false) idempotent recovery failed: %v", err)
	}
	if resSetFalse.Enabled || resSetFalse.Revision <= targetAfterDeactFail.Revision {
		t.Fatalf("unexpected targetA state after SetTarget(false) recovery: %+v", resSetFalse)
	}
	if st, err := env.pubA.Inspect(env.urlPath); err != nil || st.Kind != publish.PublicationNone {
		t.Fatalf("expected residual symlink cleaned by SetTarget(false), state=%+v err=%v", st, err)
	}

	// 5. 重新勾选 SetTarget(A, true)，确认旧发布不会自动重新上线
	resReenable, err := env.targetSvc.SetTarget(env.ctx, env.projID, env.siteAID, "product", env.prodID, true, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("SetTarget(A, true) failed: %v", err)
	}
	if !resReenable.Enabled || resReenable.Revision <= resSetFalse.Revision {
		t.Fatalf("expected targetA enabled=true with incremented revision, got %+v", resReenable)
	}
	if st, err := env.pubA.Inspect(env.urlPath); err != nil || st.Kind != publish.PublicationNone {
		t.Fatalf("expected site A symlink NOT auto-restored after SetTarget(true), state=%+v err=%v", st, err)
	}
	if cnt := env.countActiveRoutes(t, env.siteAID); cnt != 0 {
		t.Fatalf("expected site A active routes=0 after SetTarget(true), got %d", cnt)
	}
	pubAfterReenable, err := presModel.GetPublication(env.ctx, env.instA.ID, "zh-CN")
	if err != nil {
		t.Fatalf("GetPublication(A) after SetTarget(true) failed: %v", err)
	}
	if pubAfterReenable.ArtifactID != nil {
		t.Fatalf("expected publication A artifact_id=NULL after SetTarget(true), got %v", *pubAfterReenable.ArtifactID)
	}
	instAfterReenable, err := presModel.GetInstance(env.ctx, env.projID, env.instA.ID)
	if err != nil {
		t.Fatalf("GetInstance(A) after SetTarget(true) failed: %v", err)
	}
	if instAfterReenable.ActiveArtifactID != nil || !instAfterReenable.Stale {
		t.Fatalf("expected instA to stay unpublished/stale after SetTarget(true), got active=%v stale=%v",
			instAfterReenable.ActiveArtifactID, instAfterReenable.Stale)
	}
	if env.productVisibleInCatalog(t, env.siteAID) {
		t.Fatalf("expected product NOT auto-visible in site A PublicCatalog after SetTarget(true)")
	}
	env.assertSiteBIntact(t)
}
