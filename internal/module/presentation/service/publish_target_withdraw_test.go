package presentationservice_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockservice "go_wp/internal/module/block/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	l10nservice "go_wp/internal/module/l10n/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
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
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

type spyPublicationService struct {
	pubcontract.PublicationService
	refreshedDirs []string
}

func (s *spyPublicationService) RefreshSiteFiles(ctx context.Context, projectID, baseURL, dir string,
	langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) error {
	s.refreshedDirs = append(s.refreshedDirs, dir)
	return s.PublicationService.RefreshSiteFiles(ctx, projectID, baseURL, dir, langs, defaultLang, siteLangMode, sitemapMode, notFoundHTML)
}

func containsCatalogProduct(res *productdto.PublicCatalogResp, productID string) bool {
	if res == nil {
		return false
	}
	for _, it := range res.Items {
		if it.ID == productID {
			return true
		}
	}
	return false
}

func TestPublishTargetWithdraw(t *testing.T) {
	ctx := context.Background()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())

	db := support.NewMigratedPGTestDB(t)
	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)

	suffix := uuid.NewString()[:6]
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{
		Name:        "投放撤回闭环-" + suffix,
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
		Code:          "site-a-" + suffix,
		Name:          "Site A",
		PrimaryDomain: "a-" + suffix + ".example.com",
	})
	if err != nil {
		t.Fatalf("create site A failed: %v", err)
	}
	siteB, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "site-b-" + suffix,
		Name:          "Site B",
		PrimaryDomain: "b-" + suffix + ".example.com",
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
	spyPub := &spyPublicationService{PublicationService: realPubSvc}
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

	// 创建共享商品并上架
	price := 199.0
	slug := "shared-prod-" + suffix
	prod, err := prodSvc.Create(ctx, &productdto.CreateReq{
		ProjectID:    proj.ID,
		Name:         "共享商品P",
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
	// 启用 A、B 投放并真实发布两个站点的展示实例
	targetABefore, err := targetSvc.SetTarget(ctx, proj.ID, siteA.ID, "product", prod.ID, true, json.RawMessage(`{}`))
	if err != nil {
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

	// 记录 instA 的编辑配置（保留断言）
	overrideDoc := json.RawMessage(`{"version":1,"nodes":[]}`)
	if err := rls.InProjectScope(ctx, db, proj.ID, func(tx *gorm.DB) error {
		return tx.Model(&presentationmodel.InstanceEntity{}).
			Where("id = ? AND project_id = ?", instA.ID, proj.ID).
			Update("override_document", overrideDoc).Error
	}); err != nil {
		t.Fatalf("seed override_document failed: %v", err)
	}

	// 前置断言：A、B 物理符号链接、page_routes、PublicCatalog 均存在且可见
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
	if st, err := pubA.Inspect(urlPath); err != nil || st.Kind == publish.PublicationNone {
		t.Fatalf("expected site A symlink present before withdraw, state=%+v err=%v", st, err)
	}
	if st, err := pubB.Inspect(urlPath); err != nil || st.Kind == publish.PublicationNone {
		t.Fatalf("expected site B symlink present before withdraw, state=%+v err=%v", st, err)
	}
	checkCatalog := func(siteID string) bool {
		t.Helper()
		cat, cerr := prodSvc.PublicCatalog(ctx, &productdto.PublicCatalogReq{
			ProjectID: proj.ID,
			SiteID:    siteID,
			Lang:      "zh-CN",
			Page:      1,
			PageSize:  20,
		})
		if cerr != nil {
			t.Fatalf("PublicCatalog(%s) failed: %v", siteID, cerr)
		}
		return containsCatalogProduct(cat, prod.ID)
	}
	if !checkCatalog(siteA.ID) || !checkCatalog(siteB.ID) {
		t.Fatalf("expected shared product visible in both A and B catalogs before withdraw")
	}

	// 同一路径在两个站点独立激活。中文产物不能充当其他语言或其他工程的证据。
	checkPublications := func(projectID string, stateA, stateB string) {
		t.Helper()
		targets := []presentationcontract.PublicationTarget{{SiteID: siteB.ID, Lang: "zh-CN"}, {SiteID: siteA.ID, Lang: "fr-FR"}, {SiteID: siteA.ID, Lang: "zh-CN"}}
		got, err := presSvc.CheckEntityPublications(ctx, projectID, "product", prod.ID, targets)
		if err != nil || len(got) != len(targets) {
			t.Fatalf("核验发布记录失败 %v，结果 %+v", err, got)
		}
		for i, state := range []string{stateB, presentationcontract.PublicationMissing, stateA} {
			path := ""
			if state == presentationcontract.PublicationActive {
				path = urlPath
			}
			want := presentationcontract.PublicationCheck{SiteID: targets[i].SiteID, Lang: targets[i].Lang, State: state, Path: path}
			if got[i] != want {
				t.Fatalf("核验结果 %+v，预期 %+v", got[i], want)
			}
		}
	}
	checkPublications(proj.ID, presentationcontract.PublicationActive, presentationcontract.PublicationActive)
	checkPublications(uuid.NewString(), presentationcontract.PublicationMissing, presentationcontract.PublicationMissing)

	// 动作：取消站点 A 投放
	spyPub.refreshedDirs = nil
	resA, err := targetSvc.SetTarget(ctx, proj.ID, siteA.ID, "product", prod.ID, false, json.RawMessage(`{"noindex":true}`))
	if err != nil {
		t.Fatalf("SetTarget(siteA, false) failed: %v", err)
	}
	if resA.Enabled {
		t.Fatalf("expected targetA enabled=false")
	}
	if resA.Revision <= targetABefore.Revision {
		t.Fatalf("expected targetA revision incremented: before=%d after=%d", targetABefore.Revision, resA.Revision)
	}

	// 断言 1：A 的 SpaceRoot 下原路径物理符号链接已撤销
	stateA, err := pubA.Inspect(urlPath)
	if err != nil {
		t.Fatalf("Inspect(A) after withdraw failed: %v", err)
	}
	if stateA.Kind != publish.PublicationNone {
		t.Fatalf("expected site A symlink removed at %s, got state=%+v", urlPath, stateA)
	}

	// 断言 2：page_routes 中 A 的路由已下线
	countActiveRoutes := func(siteID string) int64 {
		t.Helper()
		var cnt int64
		if err := rls.InProjectScope(ctx, db, proj.ID, func(tx *gorm.DB) error {
			return tx.Table("page_routes").
				Where("project_id = ? AND site_id = ? AND path = ? AND route_kind = 'active'", proj.ID, siteID, urlPath).
				Count(&cnt).Error
		}); err != nil {
			t.Fatalf("count page_routes(%s) failed: %v", siteID, err)
		}
		return cnt
	}
	if cnt := countActiveRoutes(siteA.ID); cnt != 0 {
		t.Fatalf("expected site A page_routes count=0 after withdraw, got %d", cnt)
	}

	// 断言 3：A 的展示实例保留（未软删、编辑配置完好），且 stale=true、active_artifact_id=NULL
	presModel := presentationmodel.NewModel(db)
	afterInstA, err := presModel.GetInstance(ctx, proj.ID, instA.ID)
	if err != nil {
		t.Fatalf("expected instA preserved in DB, got err=%v", err)
	}
	if afterInstA.DeletedAt != nil {
		t.Fatalf("expected instA not deleted")
	}
	if !afterInstA.Stale {
		t.Fatalf("expected instA stale=true after withdraw")
	}
	if afterInstA.ActiveArtifactID != nil {
		t.Fatalf("expected instA active_artifact_id cleared, got %v", *afterInstA.ActiveArtifactID)
	}
	if afterInstA.URLPath != urlPath || afterInstA.TemplateID != instA.TemplateID || string(afterInstA.OverrideDocument) == "" {
		t.Fatalf("expected instA editing config preserved, got %+v", afterInstA)
	}

	// 断言 4：A 的 presentation_publications artifact_id 已清空，PublicCatalog 不再可见 A
	pubRowA, err := presModel.GetPublication(ctx, instA.ID, "zh-CN")
	if err != nil {
		t.Fatalf("GetPublication(A) failed: %v", err)
	}
	if pubRowA.ArtifactID != nil {
		t.Fatalf("expected publication A artifact_id=NULL, got %v", *pubRowA.ArtifactID)
	}
	if checkCatalog(siteA.ID) {
		t.Fatalf("expected product NOT visible in site A PublicCatalog after withdraw")
	}
	checkPublications(proj.ID, presentationcontract.PublicationMissing, presentationcontract.PublicationActive)

	// 断言 5：仅刷新了站点 A 的 SpaceRoot
	if len(spyPub.refreshedDirs) != 1 || spyPub.refreshedDirs[0] != spaceA {
		t.Fatalf("expected RefreshSiteFiles called strictly for site A %q, got %v", spaceA, spyPub.refreshedDirs)
	}

	// 断言 6：重新尝试激活/重建 A 被投放资格屏障拒绝（409），不得复活路由/账本/符号链接
	rerr := presSvc.RebuildInstance(ctx, instA.ID)
	if rerr == nil {
		t.Fatalf("expected RebuildInstance(siteA) to be rejected when target is disabled")
	}
	if status, _ := facing.StatusOf(rerr); status != 409 && !strings.Contains(rerr.Error(), "已取消") {
		t.Fatalf("expected 409 target-disabled rejection, got status=%d err=%v", status, rerr)
	}
	if stateARetry, err := pubA.Inspect(urlPath); err != nil || stateARetry.Kind != publish.PublicationNone {
		t.Fatalf("expected site A symlink to stay absent after rejected rebuild, state=%+v err=%v", stateARetry, err)
	}
	if cnt := countActiveRoutes(siteA.ID); cnt != 0 {
		t.Fatalf("expected site A routes to stay offline after rejected rebuild, got %d", cnt)
	}
	if checkCatalog(siteA.ID) {
		t.Fatalf("expected site A catalog to stay hidden after rejected rebuild")
	}

	// 断言 7：B 的物理符号链接、page_routes、site_publish_targets、PublicCatalog 完好无损
	if stateB, err := pubB.Inspect(urlPath); err != nil || stateB.Kind == publish.PublicationNone {
		t.Fatalf("expected site B symlink intact, state=%+v err=%v", stateB, err)
	}
	if cnt := countActiveRoutes(siteB.ID); cnt != 1 {
		t.Fatalf("expected site B page_routes count=1 intact, got %d", cnt)
	}
	targetB, err := presentationmodel.NewPublishTargetModel(db).Get(ctx, proj.ID, siteB.ID, "product", prod.ID)
	if err != nil || !targetB.Enabled {
		t.Fatalf("expected site B target still enabled, target=%+v err=%v", targetB, err)
	}
	if !checkCatalog(siteB.ID) {
		t.Fatalf("expected product still visible in site B PublicCatalog")
	}

	// 断言 8：ReplaceTargets 校验非法 UUID，并支持批量替换真实撤回 B
	if _, err := targetSvc.ReplaceTargets(ctx, proj.ID, "product", prod.ID, []string{"invalid-uuid"}); err == nil {
		t.Fatalf("expected ReplaceTargets to reject invalid UUID")
	}
	if _, err := targetSvc.ReplaceTargets(ctx, proj.ID, "product", prod.ID, []string{"  "}); err == nil {
		t.Fatalf("expected ReplaceTargets to reject blank UUID")
	}
	disabled, err := targetSvc.ReplaceTargets(ctx, proj.ID, "product", prod.ID, []string{})
	if err != nil {
		t.Fatalf("ReplaceTargets([]) failed: %v", err)
	}
	if len(disabled) != 1 || disabled[0] != siteB.ID {
		t.Fatalf("expected disabled=[%s], got %v", siteB.ID, disabled)
	}
	if stateBAfter, err := pubB.Inspect(urlPath); err != nil || stateBAfter.Kind != publish.PublicationNone {
		t.Fatalf("expected site B symlink removed after ReplaceTargets([]), state=%+v err=%v", stateBAfter, err)
	}
	if cnt := countActiveRoutes(siteB.ID); cnt != 0 {
		t.Fatalf("expected site B page_routes=0 after ReplaceTargets([]), got %d", cnt)
	}
	if checkCatalog(siteB.ID) {
		t.Fatalf("expected product NOT visible in site B PublicCatalog after ReplaceTargets([])")
	}

	// 断言 9：ListTargetSiteIDsByEntity 返回空切片
	remaining, err := targetSvc.ListTargetSiteIDsByEntity(ctx, proj.ID, "product", prod.ID)
	if err != nil {
		t.Fatalf("ListTargetSiteIDsByEntity failed: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected no remaining enabled targets, got %v", remaining)
	}
	_ = instB
}
