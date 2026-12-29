package routers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	artifactservice "go_wp/internal/module/artifact/service"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	projectservice "go_wp/internal/module/project/service"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/internal/routers"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
	"go_wp/public/test/support"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func buildHomeDocJSON(marker string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
		"settings": {"layout": {"mode": "full"}, "seo": {"title": %q}},
		"root": [
			{
				"id": "h1-home",
				"type": "core.heading",
				"props": {"text": %q, "tag": "h1"}
			}
		]
	}`, marker, marker))
}

func TestMultiStorefrontRealPublishAndHostIsolation(t *testing.T) {
	artifactRoot := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", artifactRoot)

	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)
	artifactSvc := artifactservice.NewService(db)
	pubSvc := publicationservice.NewService(db)

	pageSvc := pageservice.NewService(db, artifactSvc, pubSvc, projSvc, nil, nil, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pageSvc.Link(pageservice.PageLinkDeps{
		Sites: siteSvc,
	})

	// 1. 创建工程
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{
		Name:        "双站真实发布工程-" + uuid.NewString()[:6],
		DefaultLang: "zh-CN",
	})
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}

	// 2. 创建同一皮肤，初始化官网 A（showcase）与商城 B（commerce），分别绑定不同域名
	skin, err := projSvc.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: proj.ID,
		Name:      "共享皮肤-" + uuid.NewString()[:6],
		Settings:  json.RawMessage(`{"colors":{"primary":"#ffffff"}}`),
	})
	if err != nil {
		t.Fatalf("create skin failed: %v", err)
	}

	domainA := "site-a-" + uuid.NewString()[:6] + ".example"
	domainB := "site-b-" + uuid.NewString()[:6] + ".example"

	siteA, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "official-a",
		Name:          "官网A",
		PrimaryDomain: domainA,
		ThemeID:       skin.ID,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
		Settings:      json.RawMessage(`{"salesMode":"showcase"}`),
	})
	if err != nil {
		t.Fatalf("create site A failed: %v", err)
	}
	siteB, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "shop-b",
		Name:          "商城B",
		PrimaryDomain: domainB,
		ThemeID:       skin.ID,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
		Settings:      json.RawMessage(`{"salesMode":"commerce"}`),
	})
	if err != nil {
		t.Fatalf("create site B failed: %v", err)
	}

	// 3. 各自修改主色 appearance
	colorA := "#1122aa"
	colorB := "#cc3311"
	siteA, err = siteSvc.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{
		ProjectID:       proj.ID,
		SiteID:          siteA.ID,
		Appearance:      json.RawMessage(fmt.Sprintf(`{"colors":{"primary":%q}}`, colorA)),
		ExpectedVersion: siteA.ConfigVersion,
	})
	if err != nil {
		t.Fatalf("apply appearance on site A failed: %v", err)
	}
	siteB, err = siteSvc.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{
		ProjectID:       proj.ID,
		SiteID:          siteB.ID,
		Appearance:      json.RawMessage(fmt.Sprintf(`{"colors":{"primary":%q}}`, colorB)),
		ExpectedVersion: siteB.ConfigVersion,
	})
	if err != nil {
		t.Fatalf("apply appearance on site B failed: %v", err)
	}

	// 激活并验证域名，经过真实 LoadHostBindings + HostRegistry
	if err := siteSvc.ActivateSite(ctx, proj.ID, siteA.ID); err != nil {
		t.Fatalf("activate site A failed: %v", err)
	}
	if err := siteSvc.ActivateSite(ctx, proj.ID, siteB.ID); err != nil {
		t.Fatalf("activate site B failed: %v", err)
	}
	siteModel := projectmodel.NewSiteModel(db)
	now := time.Now().UTC()
	if err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := siteModel.MarkDomainVerifiedTx(ctx, tx, proj.ID, domainA, 1, now); err != nil {
			return err
		}
		_, err := siteModel.MarkDomainVerifiedTx(ctx, tx, proj.ID, domainB, 1, now)
		return err
	}); err != nil {
		t.Fatalf("mark domains verified failed: %v", err)
	}
	bindings, err := projectservice.LoadHostBindings(ctx, db, true)
	if err != nil {
		t.Fatalf("LoadHostBindings failed: %v", err)
	}
	registry.Replace(0, bindings)

	// 4. 各自创建路径均为 "/" 的首页
	pageA, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID:         proj.ID,
		SiteID:            siteA.ID,
		Kind:              pageenums.PageKindHome,
		ContentTargetType: "none",
		DraftPath:         "/",
		DraftDocument:     buildHomeDocJSON("SITE-A-HOME"),
	})
	if err != nil {
		t.Fatalf("create page A failed: %v", err)
	}
	pageB, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID:         proj.ID,
		SiteID:            siteB.ID,
		Kind:              pageenums.PageKindHome,
		ContentTargetType: "none",
		DraftPath:         "/",
		DraftDocument:     buildHomeDocJSON("SITE-B-HOME"),
	})
	if err != nil {
		t.Fatalf("create page B failed: %v", err)
	}

	// 走真实 Build + Publish 编译与激活管线
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageA.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("build page A v1 failed: %v", err)
	}
	pubA1, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageA.ID, Lang: "zh-CN"})
	if err != nil {
		t.Fatalf("publish page A v1 failed: %v", err)
	}
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageB.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("build page B v1 failed: %v", err)
	}
	pubB1, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageB.ID, Lang: "zh-CN"})
	if err != nil {
		t.Fatalf("publish page B v1 failed: %v", err)
	}
	t.Logf("published v1: A=%s B=%s", pubA1.ActiveHash, pubB1.ActiveHash)

	// 构建走真实 HostContextMiddleware + builtin.SiteResponseFile 的访客路由
	r := web.New(nil)
	r.GET("/", routers.HostContextMiddleware(registry), func(c *web.Ctx) {
		file, _ := builtin.SiteResponseFile(c, "")
		if file == "" {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		if sm, ok := c.Get(builtin.SiteSalesModeKey); ok {
			if s, ok := sm.(string); ok {
				c.SetHeader("X-Test-Sales-Mode", s)
			}
		}
		data, rerr := os.ReadFile(file)
		if rerr != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.SetHeader("Content-Type", publish.AssetContentType(filepath.Base(file)))
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", data)
	})

	fetch := func(host string) (int, string, string) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String(), rec.Header().Get("X-Test-Sales-Mode")
	}

	// 断言 v1 Host 隔离与外观注入
	codeA, bodyA, modeA := fetch(domainA)
	if codeA != http.StatusOK {
		t.Fatalf("GET %s expected 200, got %d body=%q", domainA, codeA, bodyA)
	}
	if modeA != "showcase" {
		t.Fatalf("site A salesMode expected showcase, got %q", modeA)
	}
	if !strings.Contains(bodyA, "SITE-A-HOME") || strings.Contains(bodyA, "SITE-B-HOME") {
		t.Fatalf("site A HTML content mismatch: hasA=%v hasB=%v len=%d", strings.Contains(bodyA, "SITE-A-HOME"), strings.Contains(bodyA, "SITE-B-HOME"), len(bodyA))
	}
	if !strings.Contains(strings.ToLower(bodyA), colorA) || strings.Contains(strings.ToLower(bodyA), colorB) {
		t.Fatalf("site A HTML primary color mismatch: hasA(%s)=%v hasB(%s)=%v", colorA, strings.Contains(strings.ToLower(bodyA), colorA), colorB, strings.Contains(strings.ToLower(bodyA), colorB))
	}

	codeB, bodyB, modeB := fetch(domainB)
	if codeB != http.StatusOK {
		t.Fatalf("GET %s expected 200, got %d body=%q", domainB, codeB, bodyB)
	}
	if modeB != "commerce" {
		t.Fatalf("site B salesMode expected commerce, got %q", modeB)
	}
	if !strings.Contains(bodyB, "SITE-B-HOME") || strings.Contains(bodyB, "SITE-A-HOME") {
		t.Fatalf("site B HTML content mismatch: hasB=%v hasA=%v len=%d", strings.Contains(bodyB, "SITE-B-HOME"), strings.Contains(bodyB, "SITE-A-HOME"), len(bodyB))
	}
	if !strings.Contains(strings.ToLower(bodyB), colorB) || strings.Contains(strings.ToLower(bodyB), colorA) {
		t.Fatalf("site B HTML primary color mismatch: hasB(%s)=%v hasA(%s)=%v", colorB, strings.Contains(strings.ToLower(bodyB), colorB), colorA, strings.Contains(strings.ToLower(bodyB), colorA))
	}

	// 未知 Host 必须 404
	codeU, _, _ := fetch("unknown.example")
	if codeU != http.StatusNotFound {
		t.Fatalf("unknown host expected 404, got %d", codeU)
	}

	// 5. 删除源皮肤原件后，修改并重新发布 A，验证 A/B 均正常构建且 B 内容不受影响
	if err := projSvc.DeleteTheme(ctx, skin.ID); err != nil {
		t.Fatalf("delete skin failed: %v", err)
	}
	pageA, err = pageSvc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID:              pageA.ID,
		ExpectedVersion: pageA.DraftVersion,
		DraftPath:       "/",
		DraftDocument:   buildHomeDocJSON("SITE-A-HOME-V2"),
	})
	if err != nil {
		t.Fatalf("save draft page A v2 failed: %v", err)
	}
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageA.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("build page A v2 after skin deletion failed: %v", err)
	}
	pubA2, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageA.ID, Lang: "zh-CN"})
	if err != nil {
		t.Fatalf("publish page A v2 after skin deletion failed: %v", err)
	}
	if pubA2.ActiveHash == pubA1.ActiveHash {
		t.Fatalf("expected page A v2 hash to differ from v1 (%s)", pubA1.ActiveHash)
	}
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageB.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("rebuild page B after skin deletion failed: %v", err)
	}
	if _, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageB.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("republish page B after skin deletion failed: %v", err)
	}

	codeA2, bodyA2, _ := fetch(domainA)
	if codeA2 != http.StatusOK || !strings.Contains(bodyA2, "SITE-A-HOME-V2") || !strings.Contains(strings.ToLower(bodyA2), colorA) {
		t.Fatalf("site A v2 mismatch: code=%d hasV2=%v hasColorA=%v", codeA2, strings.Contains(bodyA2, "SITE-A-HOME-V2"), strings.Contains(strings.ToLower(bodyA2), colorA))
	}
	codeB2, bodyB2, _ := fetch(domainB)
	if codeB2 != http.StatusOK || !strings.Contains(bodyB2, "SITE-B-HOME") || strings.Contains(bodyB2, "SITE-A-HOME") || !strings.Contains(strings.ToLower(bodyB2), colorB) {
		t.Fatalf("site B after A v2 mismatch: code=%d hasB=%v hasA=%v hasColorB=%v", codeB2, strings.Contains(bodyB2, "SITE-B-HOME"), strings.Contains(bodyB2, "SITE-A-HOME"), strings.Contains(strings.ToLower(bodyB2), colorB))
	}

	// 6. 回滚 A 到 v1，验证 A 恢复 v1 且 B 内容不受影响
	if _, err := pageSvc.Rollback(ctx, &pagedto.RollbackReq{
		ID:         pageA.ID,
		TargetHash: pubA1.ActiveHash,
		Lang:       "zh-CN",
	}); err != nil {
		t.Fatalf("rollback page A to v1 failed: %v", err)
	}
	codeA3, bodyA3, _ := fetch(domainA)
	if codeA3 != http.StatusOK || !strings.Contains(bodyA3, "SITE-A-HOME") || strings.Contains(bodyA3, "SITE-A-HOME-V2") || !strings.Contains(strings.ToLower(bodyA3), colorA) {
		t.Fatalf("site A after rollback mismatch: code=%d hasV1=%v hasV2=%v hasColorA=%v", codeA3, strings.Contains(bodyA3, "SITE-A-HOME"), strings.Contains(bodyA3, "SITE-A-HOME-V2"), strings.Contains(strings.ToLower(bodyA3), colorA))
	}
	codeB3, bodyB3, _ := fetch(domainB)
	if codeB3 != http.StatusOK || !strings.Contains(bodyB3, "SITE-B-HOME") || strings.Contains(bodyB3, "SITE-A-HOME") || !strings.Contains(strings.ToLower(bodyB3), colorB) {
		t.Fatalf("site B after A rollback mismatch: code=%d hasB=%v hasA=%v hasColorB=%v", codeB3, strings.Contains(bodyB3, "SITE-B-HOME"), strings.Contains(bodyB3, "SITE-A-HOME"), strings.Contains(strings.ToLower(bodyB3), colorB))
	}
}
