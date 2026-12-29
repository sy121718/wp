package routers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
	analyticsservice "go_wp/internal/module/analytics/service"
	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	blueprintservice "go_wp/internal/module/blueprint/service"
	cartdto "go_wp/internal/module/cart/dto"
	carthttp "go_wp/internal/module/cart/http"
	cartservice "go_wp/internal/module/cart/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	l10nservice "go_wp/internal/module/l10n/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	ordercontract "go_wp/internal/module/order/contract"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	projectservice "go_wp/internal/module/project/service"
	publicationservice "go_wp/internal/module/publication/service"
	seomodel "go_wp/internal/module/seo/model"
	"go_wp/internal/routers"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/schema"
	"go_wp/public/test/support"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupTwoActiveSites(t *testing.T, db *gorm.DB, projSvc *projectservice.Service, siteSvc *projectservice.SiteService, registry *projectservice.HostRegistry) (proj *projectdto.ProjectResp, siteA, siteB *projectdto.SiteResp, domainA, domainB string) {
	t.Helper()
	ctx := context.Background()

	var err error
	proj, err = projSvc.Create(ctx, &projectdto.CreateReq{
		Name:        "双站商业E2E工程-" + uuid.NewString()[:6],
		DefaultLang: "zh-CN",
	})
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}

	domainA = "official-" + uuid.NewString()[:6] + ".example"
	domainB = "shop-" + uuid.NewString()[:6] + ".example"

	siteA, err = siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "official-a",
		Name:          "官网A",
		PrimaryDomain: domainA,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
		Settings:      json.RawMessage(`{"salesMode":"showcase"}`),
	})
	if err != nil {
		t.Fatalf("create site A failed: %v", err)
	}
	siteB, err = siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "shop-b",
		Name:          "商城B",
		PrimaryDomain: domainB,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
		Settings:      json.RawMessage(`{"salesMode":"commerce"}`),
	})
	if err != nil {
		t.Fatalf("create site B failed: %v", err)
	}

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
	return proj, siteA, siteB, domainA, domainB
}

func TestMultiStorefrontBlueprintCrossSiteCopy(t *testing.T) {
	artifactRoot := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", artifactRoot)

	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)
	artifactSvc := artifactservice.NewService(db)
	pubSvc := publicationservice.NewService(db)
	bpSvc := blueprintservice.NewService(db)
	bpModel := blueprintmodel.NewModel(db)

	pageSvc := pageservice.NewService(db, artifactSvc, pubSvc, projSvc, nil, nil, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pageSvc.Link(pageservice.PageLinkDeps{
		Sites: siteSvc,
	})

	projA, siteA, siteB, _, _ := setupTwoActiveSites(t, db, projSvc, siteSvc, registry)

	projB2, err := projSvc.Create(ctx, &projectdto.CreateReq{
		Name:        "隔离工程B2-" + uuid.NewString()[:6],
		DefaultLang: "zh-CN",
	})
	if err != nil {
		t.Fatalf("create project B2 failed: %v", err)
	}

	// 1. A 站创建页面并保存草稿
	targetA := uuid.NewString()
	pageA, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID:         projA.ID,
		SiteID:            siteA.ID,
		Kind:              pageenums.PageKindPage,
		ContentTargetType: "page",
		ContentTargetID:   &targetA,
		DraftPath:         "/promo-src",
		DraftDocument:     buildHomeDocJSON("SRC-PAGE-INIT"),
	})
	if err != nil {
		t.Fatalf("create source page A failed: %v", err)
	}

	srcDoc := json.RawMessage(`{
		"settings": {"layout": {"mode": "full"}, "seo": {"title": "跨站蓝图源页"}},
		"root": [
			{
				"id": "src-heading-node",
				"type": "core.heading",
				"props": {"text": "BLUEPRINT-SOURCE-COPY", "tag": "h1"}
			}
		]
	}`)
	pageA, err = pageSvc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID:              pageA.ID,
		ExpectedVersion: pageA.DraftVersion,
		DraftPath:       "/promo-src",
		DraftDocument:   srcDoc,
	})
	if err != nil {
		t.Fatalf("save draft page A failed: %v", err)
	}

	// 2. 另存为工程私有蓝图
	bp, err := bpSvc.CreatePrivateFromPage(ctx, projA.ID, "私有跨站蓝图-"+uuid.NewString()[:6], "page", pageA.DraftDocument)
	if err != nil {
		t.Fatalf("CreatePrivateFromPage failed: %v", err)
	}
	if bp.ID == "" {
		t.Fatalf("expected non-empty blueprint ID")
	}
	ver, err := bpModel.LatestVersion(ctx, bp.ID)
	if err != nil {
		t.Fatalf("LatestVersion for private blueprint failed: %v", err)
	}

	// 验证 projA 可见，projB2 不可见
	visA, err := bpSvc.ListVisibleForProject(ctx, projA.ID, "page")
	if err != nil {
		t.Fatalf("ListVisibleForProject(projA) failed: %v", err)
	}
	foundInA := false
	for _, item := range visA {
		if item.ID == bp.ID {
			foundInA = true
			break
		}
	}
	if !foundInA {
		t.Fatalf("expected project A to see its private blueprint %s", bp.ID)
	}

	// 3. B 站通过 InitPageDocumentForProject 初始化独立草稿并创建页面
	clonedDoc, err := bpSvc.InitPageDocumentForProject(ctx, projA.ID, ver.ID)
	if err != nil {
		t.Fatalf("InitPageDocumentForProject(projA) failed: %v", err)
	}
	if !strings.Contains(string(clonedDoc), "BLUEPRINT-SOURCE-COPY") {
		t.Fatalf("cloned doc missing source text: %s", string(clonedDoc))
	}
	if strings.Contains(string(clonedDoc), "src-heading-node") {
		t.Fatalf("cloned doc must regenerate independent node IDs, got: %s", string(clonedDoc))
	}

	targetB := uuid.NewString()
	pageB, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID:         projA.ID,
		SiteID:            siteB.ID,
		Kind:              pageenums.PageKindPage,
		ContentTargetType: "page",
		ContentTargetID:   &targetB,
		DraftPath:         "/promo-b",
		DraftDocument:     clonedDoc,
	})
	if err != nil {
		t.Fatalf("create page B from blueprint failed: %v", err)
	}

	// 4. 删除 A 源页面
	if err := pageSvc.Delete(ctx, &pagedto.DeleteReq{ID: pageA.ID}); err != nil {
		t.Fatalf("delete source page A failed: %v", err)
	}

	// 5. B 页面仍可编辑、构建并发布
	updatedDocB := buildHomeDocJSON("SITE-B-INDEPENDENT-PUBLISHED")
	pageB, err = pageSvc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID:              pageB.ID,
		ExpectedVersion: pageB.DraftVersion,
		DraftPath:       "/promo-b",
		DraftDocument:   updatedDocB,
	})
	if err != nil {
		t.Fatalf("save draft page B after deleting A failed: %v", err)
	}
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageB.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("build page B after deleting A failed: %v", err)
	}
	pubB, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageB.ID, Lang: "zh-CN"})
	if err != nil {
		t.Fatalf("publish page B after deleting A failed: %v", err)
	}
	if pubB.ActiveHash == "" {
		t.Fatalf("expected non-empty ActiveHash for published page B")
	}

	spaceB, err := publish.SpaceRoot(publish.ActiveRoot(), siteB.ID)
	if err != nil {
		t.Fatalf("SpaceRoot(siteB) failed: %v", err)
	}
	htmlB, err := os.ReadFile(filepath.Join(spaceB, "promo-b", "index.html"))
	if err != nil {
		t.Fatalf("read published HTML for site B /promo-b failed: %v", err)
	}
	if !strings.Contains(string(htmlB), "SITE-B-INDEPENDENT-PUBLISHED") {
		t.Fatalf("site B published HTML missing updated marker, len=%d", len(htmlB))
	}

	// 6. 另一个工程 B2 读取该私有蓝图必须失败/不可见
	if _, err := bpSvc.InitPageDocumentForProject(ctx, projB2.ID, ver.ID); err == nil {
		t.Fatalf("project B2 must NOT be able to init document from project A private blueprint")
	}
	visB2, err := bpSvc.ListVisibleForProject(ctx, projB2.ID, "page")
	if err != nil {
		t.Fatalf("ListVisibleForProject(projB2) failed: %v", err)
	}
	for _, item := range visB2 {
		if item.ID == bp.ID {
			t.Fatalf("project B2 must NOT see project A private blueprint %s in ListVisibleForProject", bp.ID)
		}
	}
}

func TestMultiStorefrontCatalogAndCommerce(t *testing.T) {
	artifactRoot := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", artifactRoot)

	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)

	proj, siteA, siteB, domainA, domainB := setupTwoActiveSites(t, db, projSvc, siteSvc, registry)

	if err := schema.Apply(db); err != nil {
		t.Fatalf("schema.Apply failed: %v", err)
	}

	entityReg := core.NewEntitySourceRegistry()
	collectionReg := core.NewCollectionRegistry()
	mdSvc := masterdataservice.NewService(db, projSvc)
	l10nSvc := l10nservice.New(l10nservice.Deps{DB: db, Registry: l10n.NewRegistry()})
	prodSvc := productservice.NewService(db, projSvc, mdSvc, l10nSvc)
	producthttp.RegisterProductSources(entityReg, collectionReg, prodSvc)
	tplSvc := contenttemplateservice.NewService(db, projSvc, entityReg)
	blockSvc := blockservice.NewService(db, projSvc, nil)
	pubSvc := publicationservice.NewService(db)
	presSvc := presentationservice.NewService(db, tplSvc, entityReg, projSvc, blockSvc, pubSvc, presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{
		Collections: collectionReg,
		Sites:       siteSvc,
	})
	prodSvc.Link(productservice.ProductLinkDeps{
		Templates:     tplSvc,
		Presentations: presSvc,
	})
	targetSvc := presentationservice.NewPublishTargetService(db)

	orderSvc := orderservice.NewService(orderservice.ServiceDeps{
		DB:       db,
		Product:  prodSvc,
		Projects: projSvc,
	})
	cartSvc := cartservice.NewService(
		orderSvc,
		prodSvc,
		nil,
		"test-cart-cookie-secret-32-bytes!",
		projSvc,
		db,
		nil, nil)

	// 创建共享商品 P 与规格 V 并上架
	price := 199.0
	slug := "shared-prod-" + uuid.NewString()[:6]
	prod, err := prodSvc.Create(ctx, &productdto.CreateReq{
		ProjectID:    proj.ID,
		Name:         "共享商品P",
		Slug:         slug,
		DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("create product P failed: %v", err)
	}
	variant, err := prodSvc.CreateVariant(ctx, &productdto.CreateVariantReq{
		ProjectID: proj.ID,
		ProductID: prod.ID,
		SKUCode:   slug + "-STD",
		Price:     &price,
	})
	if err != nil {
		t.Fatalf("create variant for P failed: %v", err)
	}
	published := productenums.StatusPublished
	if _, err := prodSvc.Update(ctx, &productdto.UpdateReq{
		ID:        prod.ID,
		ProjectID: proj.ID,
		Status:    &published,
	}); err != nil {
		t.Fatalf("publish product P status failed: %v", err)
	}

	containsProduct := func(resp *productdto.PublicCatalogResp, productID string) bool {
		if resp == nil {
			return false
		}
		for _, item := range resp.Items {
			if item.ID == productID {
				return true
			}
		}
		return false
	}

	t.Run("CatalogIsolation", func(t *testing.T) {
		// 仅投放到商城 B 并发布 B 站详情实例
		if _, err := targetSvc.SetTarget(ctx, proj.ID, siteB.ID, "product", prod.ID, true, nil); err != nil {
			t.Fatalf("SetTarget(siteB) failed: %v", err)
		}
		if _, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
			ProjectID:    proj.ID,
			SiteID:       siteB.ID,
			EntityType:   "product",
			EntityID:     prod.ID,
			URLPath:      "/products/" + slug,
			InstanceRole: "detail",
		}); err != nil {
			t.Fatalf("CreateInstance(siteB) failed: %v", err)
		}

		catA, err := prodSvc.PublicCatalog(ctx, &productdto.PublicCatalogReq{
			ProjectID: proj.ID,
			SiteID:    siteA.ID,
			Lang:      "zh-CN",
			Page:      1,
			PageSize:  20,
		})
		if err != nil {
			t.Fatalf("PublicCatalog(siteA) failed: %v", err)
		}
		if containsProduct(catA, prod.ID) {
			t.Fatalf("site A catalog must NOT contain product %s targeted only to site B", prod.ID)
		}

		catB, err := prodSvc.PublicCatalog(ctx, &productdto.PublicCatalogReq{
			ProjectID: proj.ID,
			SiteID:    siteB.ID,
			Lang:      "zh-CN",
			Page:      1,
			PageSize:  20,
		})
		if err != nil {
			t.Fatalf("PublicCatalog(siteB) failed: %v", err)
		}
		if !containsProduct(catB, prod.ID) {
			t.Fatalf("site B catalog MUST contain product %s, got total=%d items=%+v", prod.ID, catB.Total, catB.Items)
		}

		// 给 A 站发布并取消 A 投放，确认不影响 B 站目录
		if _, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
			ProjectID:    proj.ID,
			SiteID:       siteA.ID,
			EntityType:   "product",
			EntityID:     prod.ID,
			URLPath:      "/products/" + slug,
			InstanceRole: "detail",
		}); err != nil {
			t.Fatalf("CreateInstance(siteA) failed: %v", err)
		}
		if _, err := targetSvc.SetTarget(ctx, proj.ID, siteA.ID, "product", prod.ID, true, nil); err != nil {
			t.Fatalf("SetTarget(siteA, true) failed: %v", err)
		}
		if err := targetSvc.DisableTarget(ctx, proj.ID, siteA.ID, "product", prod.ID); err != nil {
			t.Fatalf("DisableTarget(siteA) failed: %v", err)
		}

		catAAfter, err := prodSvc.PublicCatalog(ctx, &productdto.PublicCatalogReq{
			ProjectID: proj.ID,
			SiteID:    siteA.ID,
			Lang:      "zh-CN",
			Page:      1,
			PageSize:  20,
		})
		if err != nil {
			t.Fatalf("PublicCatalog(siteA) after disable failed: %v", err)
		}
		if containsProduct(catAAfter, prod.ID) {
			t.Fatalf("site A catalog must NOT contain product %s after DisableTarget(siteA)", prod.ID)
		}

		catBAfter, err := prodSvc.PublicCatalog(ctx, &productdto.PublicCatalogReq{
			ProjectID: proj.ID,
			SiteID:    siteB.ID,
			Lang:      "zh-CN",
			Page:      1,
			PageSize:  20,
		})
		if err != nil {
			t.Fatalf("PublicCatalog(siteB) after disabling A failed: %v", err)
		}
		if !containsProduct(catBAfter, prod.ID) {
			t.Fatalf("disabling site A target must NOT affect site B catalog for product %s", prod.ID)
		}
	})

	t.Run("ShowcaseRejectAndCommerceCheckoutSnapshot", func(t *testing.T) {
		// 构造真实 HostScope 中间件路由，测试官网 A（showcase）加购返回 403
		r := web.New(nil)
		view.InstallOnRouter(r)
		cartH := carthttp.NewCartPublicHandle(cartSvc)
		r.Scene("cart").JSON().POST("/api/site/cart/add", routers.HostContextMiddleware(registry), cartH.Add)

		form := url.Values{
			"projectId": {proj.ID},
			"variantId": {variant.ID},
			"quantity":  {"1"},
		}
		reqA := httptest.NewRequest(http.MethodPost, "/api/site/cart/add", strings.NewReader(form.Encode()))
		reqA.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqA.Host = domainA
		recA := httptest.NewRecorder()
		r.ServeHTTP(recA, reqA)
		if recA.Code != http.StatusForbidden {
			t.Fatalf("showcase site A add-to-cart expected 403, got %d body=%q", recA.Code, recA.Body.String())
		}

		// 商城 B（commerce）真实加购 + 结账下单
		ctxB := cartservice.WithSiteScope(ctx, siteB.ID, domainB)
		snap, err := cartSvc.Add(ctxB, &cartdto.CartAddReq{
			ProjectID: proj.ID,
			VariantID: variant.ID,
			Quantity:  2,
		})
		if err != nil {
			t.Fatalf("cartSvc.Add on commerce site B failed: %v", err)
		}
		if snap.Cookie == "" {
			t.Fatalf("expected non-empty cart cookie after Add")
		}

		checkoutResp, err := cartSvc.Checkout(ctxB, &cartdto.CartCheckoutReq{
			ProjectID: proj.ID,
			Cookie:    snap.Cookie,
			Email:     "buyer-" + uuid.NewString()[:6] + "@example.com",
			Name:      "测试买家",
			Phone:     "13800138000",
			Shipping: ordercontract.OrderAddress{
				Name:    "测试买家",
				Phone:   "13800138000",
				Country: "CN",
				City:    "上海",
				Address: "测试路 100 号",
			},
			RequestID: "e2e-order-" + uuid.NewString(),
		})
		if err != nil {
			t.Fatalf("cartSvc.Checkout on commerce site B failed: %v", err)
		}

		orderModel := ordermodel.NewOrderModel(db)
		ord, err := orderModel.GetByID(ctx, checkoutResp.OrderID, proj.ID)
		if err != nil || ord == nil {
			t.Fatalf("load created order %d failed: %v", checkoutResp.OrderID, err)
		}
		if ord.SourceSiteID == nil || *ord.SourceSiteID != siteB.ID {
			t.Fatalf("expected order.source_site_id=%q, got %v", siteB.ID, ord.SourceSiteID)
		}
		if ord.SourceDomain != domainB {
			t.Fatalf("expected order.source_domain=%q, got %q", domainB, ord.SourceDomain)
		}

		// 已启用站点须先绑定别名，验证通过才能提升为主域，之后才允许解绑原主域。
		newDomainB := "shop-new-" + uuid.NewString()[:6] + ".example"
		bind := projectdto.SiteDomainBindReq{ProjectID: proj.ID, SiteID: siteB.ID, Domain: newDomainB}
		if err := siteSvc.BindDomain(ctx, &bind); err != nil {
			t.Fatalf("绑定商城 B 别名失败: %v", err)
		}
		bind.IsPrimary = true
		if err := siteSvc.BindDomain(ctx, &bind); err == nil {
			t.Fatal("不应允许未验证的别名成为主域")
		} else if status, _ := facing.StatusOf(err); status != http.StatusConflict {
			t.Fatalf("未验证的别名应返回 409，实际 %v", err)
		}
		domains, err := siteSvc.ListSiteDomains(ctx, proj.ID, siteB.ID)
		if err != nil {
			t.Fatal(err)
		}
		var token string
		for _, d := range domains {
			if d.Domain == newDomainB && !d.IsPrimary {
				token = d.VerifyToken
			}
		}
		if token == "" {
			t.Fatal("商城 B 新别名缺少验证令牌")
		}
		if err := siteSvc.VerifyDomainDNS(ctx, proj.ID, siteB.ID, newDomainB, func(_ context.Context, name string) ([]string, error) {
			if name != "_gowp-challenge."+newDomainB {
				t.Fatalf("验证域名错误: %s", name)
			}
			return []string{token}, nil
		}); err != nil {
			t.Fatalf("验证商城 B 别名失败: %v", err)
		}
		if err := siteSvc.BindDomain(ctx, &bind); err != nil {
			t.Fatalf("切换商城 B 主域失败: %v", err)
		}
		if err := siteSvc.UnbindDomain(ctx, proj.ID, siteB.ID, domainB); err != nil {
			t.Fatalf("UnbindDomain(old domainB) failed: %v", err)
		}
		bindings, err := projectservice.LoadHostBindings(ctx, db, true)
		if err != nil {
			t.Fatalf("reload HostBindings failed: %v", err)
		}
		registry.Replace(0, bindings)
		if b, ok := registry.ResolveHost(newDomainB); !ok || b.SiteID != siteB.ID || b.PrimaryHost != newDomainB || b.SalesMode != "commerce" {
			t.Fatalf("expected newDomainB %s -> siteB %s, got %+v ok=%v", newDomainB, siteB.ID, b, ok)
		}
		if b, ok := registry.ResolveHost(domainA); !ok || b.SiteID != siteA.ID || b.PrimaryHost != domainA || b.SalesMode != "showcase" {
			t.Fatalf("商城 B 换域名不应影响官网 A: %+v ok=%v", b, ok)
		}
		if _, ok := registry.ResolveHost(domainB); ok {
			t.Fatalf("old domainB %s must no longer resolve", domainB)
		}

		// 历史订单 source_domain 快照必须保持原域名不变
		ordAfter, err := orderModel.GetByID(ctx, checkoutResp.OrderID, proj.ID)
		if err != nil || ordAfter == nil {
			t.Fatalf("reload historical order %d failed: %v", checkoutResp.OrderID, err)
		}
		if ordAfter.SourceSiteID == nil || *ordAfter.SourceSiteID != siteB.ID {
			t.Fatalf("historical order.source_site_id changed: want %q got %v", siteB.ID, ordAfter.SourceSiteID)
		}
		if ordAfter.SourceDomain != domainB {
			t.Fatalf("historical order.source_domain mutated after domain rebind: want %q got %q", domainB, ordAfter.SourceDomain)
		}
	})
}

func TestMultiStorefrontAnalyticsAndSEO(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)

	proj, siteA, siteB, domainA, domainB := setupTwoActiveSites(t, db, projSvc, siteSvc, registry)

	t.Run("AnalyticsSiteRollupIsolationAndIdempotency", func(t *testing.T) {
		anSvc := analyticsservice.NewService(db, projSvc, "test-analytics-pepper-at-least-32-bytes")
		anModel := analyticsmodel.NewModel(db)

		now := time.Now().UTC()
		dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		dayEnd := dayStart.Add(24 * time.Hour)

		sharedVisitor := "visitor-shared-" + uuid.NewString()[:8]
		siteBOnlyVisitor := "visitor-b-only-" + uuid.NewString()[:8]

		// 站点 A：同一访客访问 "/" 2 次 -> PV=2, UV=1
		for i := 0; i < 2; i++ {
			if err := anSvc.Collect(ctx, &analyticsdto.CollectReq{
				ProjectID: proj.ID,
				SiteID:    siteA.ID,
				Path:      "/",
				Lang:      "zh-CN",
				Visitor:   sharedVisitor,
				Session:   fmt.Sprintf("sess-a-%d", i),
				IP:        "203.0.113.10",
				UserAgent: "Mozilla/5.0",
			}); err != nil {
				t.Fatalf("Collect site A #%d failed: %v", i, err)
			}
		}
		// 站点 B：共享访客 1 次 + 独有访客 1 次 -> PV=2, UV=2
		for idx, vis := range []string{sharedVisitor, siteBOnlyVisitor} {
			if err := anSvc.Collect(ctx, &analyticsdto.CollectReq{
				ProjectID: proj.ID,
				SiteID:    siteB.ID,
				Path:      "/",
				Lang:      "zh-CN",
				Visitor:   vis,
				Session:   fmt.Sprintf("sess-b-%d", idx),
				IP:        "203.0.113.20",
				UserAgent: "Mozilla/5.0",
			}); err != nil {
				t.Fatalf("Collect site B #%d failed: %v", idx, err)
			}
		}
		if err := anSvc.Flush(ctx); err != nil {
			t.Fatalf("analytics Flush failed: %v", err)
		}

		// 重复汇总两次验证幂等
		for i := 0; i < 2; i++ {
			if err := anModel.RollupSiteDay(ctx, proj.ID, []string{siteA.ID, siteB.ID}, dayStart, dayStart, dayEnd); err != nil {
				t.Fatalf("RollupSiteDay iteration %d failed: %v", i, err)
			}
			if err := anModel.RollupDay(ctx, proj.ID, dayStart, dayStart, dayEnd); err != nil {
				t.Fatalf("RollupDay iteration %d failed: %v", i, err)
			}
		}

		var siteAllRows []analyticsmodel.SiteDailyStatEntity
		if err := rls.InProjectScope(ctx, db, proj.ID, func(tx *gorm.DB) error {
			return tx.Where("project_id = ? AND day = ?::date AND scope = ?", proj.ID, dayStart.Format("2006-01-02"), analyticsmodel.ScopeAll).
				Find(&siteAllRows).Error
		}); err != nil {
			t.Fatalf("query site_page_views_daily(all) failed: %v", err)
		}
		bySite := map[string]analyticsmodel.SiteDailyStatEntity{}
		for _, r := range siteAllRows {
			bySite[r.SiteID] = r
		}
		if len(bySite) != 2 {
			t.Fatalf("expected 2 site rollup rows, got %d (%+v)", len(bySite), siteAllRows)
		}
		if gotA := bySite[siteA.ID]; gotA.Views != 2 || gotA.Visitors != 1 {
			t.Fatalf("site A expected PV=2 UV=1, got %+v", gotA)
		}
		if gotB := bySite[siteB.ID]; gotB.Views != 2 || gotB.Visitors != 2 {
			t.Fatalf("site B expected PV=2 UV=2, got %+v", gotB)
		}

		var projAllRows []analyticsmodel.DailyStatEntity
		if err := rls.InProjectScope(ctx, db, proj.ID, func(tx *gorm.DB) error {
			return tx.Where("project_id = ? AND day = ?::date AND scope = ?", proj.ID, dayStart.Format("2006-01-02"), analyticsmodel.ScopeAll).
				Find(&projAllRows).Error
		}); err != nil {
			t.Fatalf("query page_views_daily(all) failed: %v", err)
		}
		if len(projAllRows) != 1 {
			t.Fatalf("expected 1 project daily row, got %d (%+v)", len(projAllRows), projAllRows)
		}
		projRow := projAllRows[0]
		if projRow.Views != 4 {
			t.Fatalf("project PV expected 4, got %d", projRow.Views)
		}
		if projRow.Visitors != 2 {
			t.Fatalf("project UV expected 2 (deduplicated across sites), got %d", projRow.Visitors)
		}
		sumSiteUV := bySite[siteA.ID].Visitors + bySite[siteB.ID].Visitors
		if projRow.Visitors == sumSiteUV {
			t.Fatalf("project UV (%d) must NOT equal simple sum of site UVs (%d)", projRow.Visitors, sumSiteUV)
		}
	})

	t.Run("SEOSitemapSiteIsolation", func(t *testing.T) {
		seoModel := seomodel.New(db)
		now := time.Now().UTC()
		sidA := siteA.ID
		sidB := siteB.ID

		urlsA := []seomodel.SitemapURL{
			{URL: "https://" + domainA + "/", Source: "publish"},
			{URL: "https://" + domainA + "/about", Source: "publish"},
		}
		urlsB := []seomodel.SitemapURL{
			{URL: "https://" + domainB + "/", Source: "publish"},
			{URL: "https://" + domainB + "/products", Source: "publish"},
		}

		if err := seoModel.ReplaceSitemap(ctx, proj.ID, &seomodel.SitemapSync{
			SiteID:     &sidA,
			Source:     "publish",
			ObservedAt: now,
			Status:     "complete",
		}, urlsA); err != nil {
			t.Fatalf("ReplaceSitemap(siteA) failed: %v", err)
		}
		if err := seoModel.ReplaceSitemap(ctx, proj.ID, &seomodel.SitemapSync{
			SiteID:     &sidB,
			Source:     "publish",
			ObservedAt: now.Add(time.Second),
			Status:     "complete",
		}, urlsB); err != nil {
			t.Fatalf("ReplaceSitemap(siteB) failed: %v", err)
		}

		allURLs, err := seoModel.SitemapURLs(ctx, proj.ID, 100)
		if err != nil {
			t.Fatalf("SitemapURLs failed: %v", err)
		}
		if len(allURLs) != 4 {
			t.Fatalf("expected 4 sitemap URLs across site A and site B, got %d (%+v)", len(allURLs), allURLs)
		}
		got := map[string]string{}
		for _, u := range allURLs {
			if u.SiteID == nil {
				t.Fatalf("sitemap URL %s missing site_id", u.URL)
			}
			got[u.URL] = *u.SiteID
		}
		for _, expected := range urlsA {
			if got[expected.URL] != siteA.ID {
				t.Fatalf("site A sitemap URL %s missing or wrong site_id=%q", expected.URL, got[expected.URL])
			}
		}
		for _, expected := range urlsB {
			if got[expected.URL] != siteB.ID {
				t.Fatalf("site B sitemap URL %s missing or wrong site_id=%q", expected.URL, got[expected.URL])
			}
		}
	})
}
