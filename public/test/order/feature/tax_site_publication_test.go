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

// publishTaxProducts 为站点税隔离验收建立真实投放、模板和发布记录。
func publishTaxProducts(t *testing.T, f *orderFixture, siteID string, products ...string) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	ctx := t.Context()
	entities, collections := core.NewEntitySourceRegistry(), core.NewCollectionRegistry()
	producthttp.RegisterProductSources(entities, collections, f.products)
	templates := templateservice.NewService(f.db, f.projects, entities)
	pres := presentationservice.NewService(f.db, templates, entities, f.projects, blockservice.NewService(f.db, f.projects, nil), publicationservice.NewService(f.db), presentationservice.WithPerformanceAudit(support.MobileAudit))
	pres.Link(presentationservice.PresentationLinkDeps{Collections: collections, Products: f.products, Sites: projectservice.NewSiteService(f.db, nil)})
	tpl, err := templates.Create(ctx, &templatedto.CreateReq{ProjectID: f.projectID, Name: "税区发布夹具", EntityType: "product", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading","type":"core.heading","props":{"text":"商品"},"bindings":{"text":{"field":"product.name"}}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := templates.Activate(ctx, &templatedto.ActivateReq{ID: tpl.ID}); err != nil {
		t.Fatal(err)
	}
	targets := presentationservice.NewPublishTargetService(f.db)
	for _, id := range products {
		if _, err := targets.SetTarget(ctx, f.projectID, siteID, "product", id, true, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: siteID, TemplateID: tpl.ID, EntityType: "product", EntityID: id, URLPath: "/tax-products/" + id}); err != nil {
			t.Fatal(err)
		}
	}
}
