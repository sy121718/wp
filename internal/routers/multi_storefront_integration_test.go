package routers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	analyticsmodel "go_wp/internal/module/analytics/model"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/pkg/web"
	"go_wp/public/test/support"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestMultiStorefrontEndToEndDB(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)

	// 1. 创建工程 A 与 B：各自同事务建立默认草稿站（可无域名）
	projA, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "工程A-" + uuid.NewString()[:6], DefaultLang: "zh-CN"})
	if err != nil {
		t.Fatalf("create project A failed: %v", err)
	}
	projB, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "工程B-" + uuid.NewString()[:6], DefaultLang: "zh-CN"})
	if err != nil {
		t.Fatalf("create project B failed: %v", err)
	}
	defA, err := siteSvc.GetDefaultSite(ctx, projA.ID)
	if err != nil || !defA.IsDefault || defA.Status != projectdto.SiteStatusDraft || defA.PrimaryDomain != "" {
		t.Fatalf("expected default draft site with empty domain for project A, got %+v err=%v", defA, err)
	}

	// 2. 手动新增站点缺失/非法域名必须失败且不留残记录
	for _, badDomain := range []string{"", "   ", "*.example.com", "127.0.0.1", "notadomain"} {
		_, cerr := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
			ProjectID:     projA.ID,
			Code:          "bad-" + uuid.NewString()[:6],
			Name:          "Bad",
			PrimaryDomain: badDomain,
		})
		if cerr == nil {
			t.Fatalf("expected error creating site with domain %q", badDomain)
		}
	}

	// 3. 创建皮肤并给站点 A、B 拷贝外观；修改 A、删除皮肤后两站仍保留各自外观
	skin, err := projSvc.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projA.ID,
		Name:      "基础白-" + uuid.NewString()[:6],
		Settings:  json.RawMessage(`{"themeId":"legacy","mobileToolbar":{"enabled":"mobile"},"colors":{"primary":"#ffffff"}}`),
	})
	if err != nil {
		t.Fatalf("create skin failed: %v", err)
	}

	domainA := "site-a-" + uuid.NewString()[:6] + ".example"
	domainB := "site-b-" + uuid.NewString()[:6] + ".example"
	siteA, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     projA.ID,
		Code:          "official",
		Name:          "品牌官网",
		PrimaryDomain: domainA,
		ThemeID:       skin.ID,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
	})
	if err != nil {
		t.Fatalf("create site A failed: %v", err)
	}
	siteB, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     projA.ID,
		Code:          "shop",
		Name:          "品牌商城",
		PrimaryDomain: domainB,
		ThemeID:       skin.ID,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
	})
	if err != nil {
		t.Fatalf("create site B failed: %v", err)
	}

	// 4. 跨工程重复域名必须冲突失败（domain_claims 全局主键）
	_, err = siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     projB.ID,
		Code:          "hijack",
		Name:          "冲突站",
		PrimaryDomain: domainA,
	})
	if err == nil {
		t.Fatalf("expected global domain conflict across projects")
	}

	// 5. 修改站点 A 外观并删除原皮肤：B 不变，A 与 B 均无 themeId 关联
	siteA, err = siteSvc.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{
		ProjectID:       projA.ID,
		SiteID:          siteA.ID,
		Appearance:      json.RawMessage(`{"colors":{"primary":"#000000"}}`),
		ExpectedVersion: siteA.ConfigVersion,
	})
	if err != nil {
		t.Fatalf("apply appearance on site A failed: %v", err)
	}
	if err := projSvc.DeleteTheme(ctx, skin.ID); err != nil {
		t.Fatalf("deleting unused skin should succeed even after sites copied it: %v", err)
	}
	gotA, err := siteSvc.GetSite(ctx, projA.ID, siteA.ID)
	if err != nil || string(gotA.Appearance) == "" {
		t.Fatalf("site A should retain appearance after skin deletion: %v", err)
	}
	gotB, err := siteSvc.GetSite(ctx, projA.ID, siteB.ID)
	if err != nil || string(gotB.Appearance) == "" {
		t.Fatalf("site B should retain appearance after skin deletion: %v", err)
	}
	var mapA, mapB map[string]any
	_ = json.Unmarshal(gotA.Appearance, &mapA)
	_ = json.Unmarshal(gotB.Appearance, &mapB)
	if _, has := mapB["themeId"]; has {
		t.Fatalf("site B appearance must not carry themeId")
	}
	if mapA["colors"].(map[string]any)["primary"] != "#000000" {
		t.Fatalf("site A primary color expected #000000, got %v", mapA)
	}
	if mapB["colors"].(map[string]any)["primary"] != "#ffffff" {
		t.Fatalf("site B primary color expected #ffffff, got %v", mapB)
	}

	// 6. 默认站切换与停用约束
	if err := siteSvc.SetDefaultSite(ctx, projA.ID, siteA.ID); err != nil {
		t.Fatalf("set default site A failed: %v", err)
	}
	if err := siteSvc.DisableSite(ctx, projA.ID, siteA.ID); err == nil {
		t.Fatalf("expected disabling default site to fail")
	}

	// 7. 激活并验证域名后加载 HostRegistry 快照（未知域名返回 false）
	if err := siteSvc.ActivateSite(ctx, projA.ID, siteA.ID); err != nil {
		t.Fatalf("activate site A failed: %v", err)
	}
	if err := siteSvc.ActivateSite(ctx, projA.ID, siteB.ID); err != nil {
		t.Fatalf("activate site B failed: %v", err)
	}
	siteModel := projectmodel.NewSiteModel(db)
	now := time.Now().UTC()
	if err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := siteModel.MarkDomainVerifiedTx(ctx, tx, projA.ID, domainA, 1, now); err != nil {
			return err
		}
		_, err := siteModel.MarkDomainVerifiedTx(ctx, tx, projA.ID, domainB, 1, now)
		return err
	}); err != nil {
		t.Fatalf("mark domains verified failed: %v", err)
	}
	bindings, err := projectservice.LoadHostBindings(ctx, db, true)
	if err != nil {
		t.Fatalf("LoadHostBindings failed: %v", err)
	}
	registry.Replace(0, bindings)
	if b, ok := registry.ResolveHost(domainA); !ok || b.SiteID != siteA.ID {
		t.Fatalf("expected %s -> %s, got %+v ok=%v", domainA, siteA.ID, b, ok)
	}
	if _, ok := registry.ResolveHost("unknown.example"); ok {
		t.Fatalf("unknown host must fail closed")
	}

	// 8. 私有蓝图跨工程隔离
	bpModel := blueprintmodel.NewModel(db)
	bpID := uuid.NewString()
	verID := uuid.NewString()
	pidA := projA.ID
	doc := json.RawMessage(`{"root":[],"settings":{}}`)
	if err := bpModel.CreateWithVersion(ctx,
		&blueprintmodel.BlueprintEntity{
			ID: bpID, Name: "私有模板A", Kind: "page", DraftDocument: doc, DraftVersion: 1,
			CreatedAt: now, UpdatedAt: now, ProjectID: &pidA, Visibility: "private", Status: "active",
		},
		&blueprintmodel.VersionEntity{
			ID: verID, BlueprintID: bpID, Version: 1, Document: doc,
			CreatedAt: now, ProjectID: &pidA, Visibility: "private",
		},
	); err != nil {
		t.Fatalf("create private blueprint failed: %v", err)
	}
	if _, err := bpModel.GetVisibleVersion(ctx, projA.ID, verID); err != nil {
		t.Fatalf("project A must read its own private blueprint version: %v", err)
	}
	if _, err := bpModel.GetVisibleVersion(ctx, projB.ID, verID); err == nil {
		t.Fatalf("project B must NOT read project A private blueprint version")
	}

	// 9. site_publish_targets revision 递增
	ptModel := presentationmodel.NewPublishTargetModel(db)
	entityID := uuid.NewString()
	if err := rls.InProjectScope(ctx, db, projA.ID, func(tx *gorm.DB) error {
		return ptModel.UpsertTx(ctx, tx, &presentationmodel.SitePublishTargetEntity{
			ProjectID: projA.ID, SiteID: siteA.ID, EntityType: "product", EntityID: entityID,
			Enabled: true, CreatedAt: now, UpdatedAt: now,
		})
	}); err != nil {
		t.Fatalf("upsert publish target failed: %v", err)
	}
	pt1, err := ptModel.Get(ctx, projA.ID, siteA.ID, "product", entityID)
	if err != nil || pt1.Revision != 1 || !pt1.Enabled {
		t.Fatalf("unexpected target after upsert: %+v err=%v", pt1, err)
	}
	if err := rls.InProjectScope(ctx, db, projA.ID, func(tx *gorm.DB) error {
		_, derr := ptModel.DisableTx(ctx, tx, projA.ID, siteA.ID, "product", entityID, now)
		return derr
	}); err != nil {
		t.Fatalf("disable publish target failed: %v", err)
	}
	pt2, err := ptModel.Get(ctx, projA.ID, siteA.ID, "product", entityID)
	if err != nil || pt2.Revision != 2 || pt2.Enabled {
		t.Fatalf("expected disabled target with revision=2, got %+v err=%v", pt2, err)
	}

	// 10. site_template_bindings 解析顺序（显式 → 本站默认 → 工程默认）
	ctModel := contenttemplatemodel.NewSiteTemplateBindingModel(db)
	resolved, err := ctModel.ResolveTemplateID(ctx, projA.ID, siteA.ID, "product", "detail", "explicit-id", "proj-default-id")
	if err != nil || resolved != "explicit-id" {
		t.Fatalf("expected explicit-id, got %q err=%v", resolved, err)
	}
	resolved, err = ctModel.ResolveTemplateID(ctx, projA.ID, siteA.ID, "product", "detail", "", "proj-default-id")
	if err != nil || resolved != "proj-default-id" {
		t.Fatalf("expected proj-default-id fallback, got %q err=%v", resolved, err)
	}

	// 11. analytics 站点日汇总与工程日汇总对账（同访客访问两站：各站 PV=1 UV=1，重复汇总幂等）
	anModel := analyticsmodel.NewModel(db)
	visitor := "vis-" + uuid.NewString()[:8]
	day := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)
	for _, sid := range []string{siteA.ID, siteB.ID} {
		s := sid
		if err := rls.InProjectScope(ctx, db, projA.ID, func(tx *gorm.DB) error {
			return tx.Create(&analyticsmodel.PageViewEntity{
				ProjectID: projA.ID, SiteID: &s, Path: "/", Lang: "zh-CN",
				VisitorHash: visitor, ViewedAt: day,
			}).Error
		}); err != nil {
			t.Fatalf("insert page view failed: %v", err)
		}
	}
	for i := 0; i < 2; i++ { // 连续执行两次验证幂等
		if err := anModel.RollupDay(ctx, projA.ID, []string{siteA.ID, siteB.ID}, dayStart, dayStart, dayEnd); err != nil {
			t.Fatalf("RollupDay iteration %d failed: %v", i, err)
		}
	}
	var stats []analyticsmodel.DailyStatEntity
	if err := rls.InProjectScope(ctx, db, projA.ID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND site_id IS NOT NULL AND scope = 'all'", projA.ID).Find(&stats).Error
	}); err != nil {
		t.Fatalf("query page_views_daily failed: %v", err)
	}
	if len(stats) != 2 || stats[0].Views != 1 || stats[0].Visitors != 1 || stats[1].Views != 1 || stats[1].Visitors != 1 {
		t.Fatalf("expected 2 site rows with PV=1 UV=1 each, got %+v", stats)
	}

	// 12. 停用站点 B 后不影响站点 A
	if err := siteSvc.DisableSite(ctx, projA.ID, siteB.ID); err != nil {
		t.Fatalf("disable site B failed: %v", err)
	}
	bindings, err = projectservice.LoadHostBindings(ctx, db, true)
	if err != nil {
		t.Fatalf("reload HostBindings failed: %v", err)
	}
	registry.Replace(0, bindings)
	if _, ok := registry.ResolveHost(domainB); ok {
		t.Fatalf("disabled site B must not resolve")
	}
	if _, ok := registry.ResolveHost(domainA); !ok {
		t.Fatalf("site A must remain active after disabling site B")
	}

	// 13. HostContextMiddleware 与发布空间隔离（无 DB 查询）
	baseDir := t.TempDir()
	spaceA, _ := publish.SpaceRoot(baseDir, siteA.ID)
	_ = os.MkdirAll(spaceA, 0o755)
	_ = os.WriteFile(filepath.Join(spaceA, "index.html"), []byte("site-a-ok"), 0o644)

	r := web.New(nil)
	r.GET("/", routers.HostContextMiddleware(registry), func(c *web.Ctx) {
		b, ok := routers.HostBindingFromCtx(c)
		if !ok {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.String(http.StatusOK, b.SiteID)
	})
	reqA := httptest.NewRequest(http.MethodGet, "/", nil)
	reqA.Host = domainA
	recA := httptest.NewRecorder()
	r.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK || recA.Body.String() != siteA.ID {
		t.Fatalf("expected 200 %s for %s, got %d %q", siteA.ID, domainA, recA.Code, recA.Body.String())
	}

	reqUnknown := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUnknown.Host = "unknown.example"
	recUnknown := httptest.NewRecorder()
	r.ServeHTTP(recUnknown, reqUnknown)
	if recUnknown.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown host, got %d", recUnknown.Code)
	}
}
