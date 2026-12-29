package feature

import (
	blockservice "go_wp/internal/module/block/service"
	templatedto "go_wp/internal/module/contenttemplate/dto"
	templateservice "go_wp/internal/module/contenttemplate/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	producthttp "go_wp/internal/module/product/http"
	projectservice "go_wp/internal/module/project/service"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
	"testing"
)

// publishCartProducts 使用真实站点激活、投放账本、模板版本和发布产物验证销售范围。
func (f *cartFixture) publishCartProducts(t *testing.T, domain string, products ...string) string {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	ctx := t.Context()
	siteID := support.ActivateBrowserSite(t, f.db, f.projectID, domain)
	f.enableCommerce(t, siteID)
	entities, collections := core.NewEntitySourceRegistry(), core.NewCollectionRegistry()
	producthttp.RegisterProductSources(entities, collections, f.products)
	templates := templateservice.NewService(f.db, f.projects, entities)
	routes := publicationservice.NewService(f.db)
	pres := presentationservice.NewService(f.db, templates, entities, f.projects, blockservice.NewService(f.db, f.projects, nil), routes, presentationservice.WithPerformanceAudit(support.MobileAudit))
	pres.Link(presentationservice.PresentationLinkDeps{Collections: collections, Products: f.products, Sites: projectservice.NewSiteService(f.db, nil)})
	tpl, err := templates.Create(ctx, &templatedto.CreateReq{ProjectID: f.projectID, Name: "购物车作用域夹具", EntityType: "product", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading","type":"core.heading","props":{"text":"商品"},"bindings":{"text":{"field":"product.name"}}}]}`)})
	if err != nil {
		t.Fatalf("模板创建: %v", err)
	}
	if _, err = templates.Activate(ctx, &templatedto.ActivateReq{ID: tpl.ID}); err != nil {
		t.Fatalf("模板激活: %v", err)
	}
	targets := presentationservice.NewPublishTargetService(f.db)
	for _, id := range products {
		if _, err = targets.SetTarget(ctx, f.projectID, siteID, "product", id, true, nil); err != nil {
			t.Fatalf("投放: %v", err)
		}
		if _, err = pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: siteID, TemplateID: tpl.ID, EntityType: "product", EntityID: id, URLPath: "/products/" + id}); err != nil {
			t.Fatalf("发布实例: %v", err)
		}
	}
	return siteID
}
