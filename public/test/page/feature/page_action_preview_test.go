package feature

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	workbenchhttp "go_wp/internal/module/workbench/http"
	workbenchservice "go_wp/internal/module/workbench/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestWorkbenchPreviewCheckoutActionUsesOnlySameSiteDraft(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := t.Context()
	siteID := defaultSiteIDForProject(t, db, projectID)
	create := func(project, site, path, doc string) *pagedto.PageResp {
		t.Helper()
		page, err := svc.Create(ctx, &pagedto.CreateReq{
			ProjectID: project, SiteID: site, Kind: "archive", ContentTargetType: "none",
			DraftPath: path, DraftDocument: json.RawMessage(doc),
		})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	const form = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pay","type":"core.checkoutForm","props":{}}]}`
	cart := func(id string) string {
		return fmt.Sprintf(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"bag","type":"core.cartIcon","props":{"mode":"inline"},"actions":{"checkout":{"kind":"page","pageId":%q}}}]}`, id)
	}
	checkout := create(projectID, siteID, "/preview-checkout", form)
	headerDoc := strings.NewReplacer(`"bag"`, `"drawer"`, `"inline"`, `"drawer"`).Replace(cart(checkout.ID))
	header, err := injectStructureTemplatePort(t, db, svc).Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: projectID, Name: "购物车页眉", EntityType: "header", DraftDocument: json.RawMessage(headerDoc),
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(cart(checkout.ID), `"settings":{`, fmt.Sprintf(`"settings":{"structureOverride":{"headerTemplateId":%q},`, header.ID), 1)
	source := create(projectID, siteID, "/preview-cart", doc)

	h := workbenchhttp.New(workbenchservice.New(svc, nil, nil, nil, nil, nil), svc, nil, nil, nil, nil)
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Scene("workbench").Page().GET("/workbench/preview", h.Preview)
	for _, editor := range []string{"0", "1"} {
		req := httptest.NewRequest(http.MethodGet, "/workbench/preview?id="+source.ID+"&editor="+editor, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		html := rec.Body.String()
		links := strings.Count(html, `href="/preview-checkout"`)
		if rec.Code != http.StatusOK || links != 2 || !strings.Contains(html, "data-cart-checkout") || strings.Contains(html, "sky-c-bag sky-incomplete") {
			t.Fatalf("工作台应同时保留页眉和内嵌购物车的草稿结账入口，editor=%s，HTTP %d，链接数 %d", editor, rec.Code, links)
		}
	}
	if path, err := svc.PublishedPagePath(ctx, projectID, checkout.ID, "zh-CN"); err != nil || path != "" {
		t.Fatalf("预览不能激活草稿路径，得到 %q, %v", path, err)
	}
	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: source.ID}); err == nil {
		t.Fatal("正式构建必须拒绝尚未发布的其他页面")
	}
	otherSite, err := projectservice.NewSiteService(db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID: projectID, Code: "second", Name: "另一站点", PrimaryDomain: "second-preview.example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherProject, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "其他工程"})
	if err != nil {
		t.Fatal(err)
	}
	crossSite := create(projectID, otherSite.ID, "/another-site", form)
	crossProject := create(otherProject.ID, defaultSiteIDForProject(t, db, otherProject.ID), "/another-project", form)
	for _, other := range []*pagedto.PageResp{crossSite, crossProject} {
		preview := pagecontract.WithPreviewPageID(ctx, source.ID)
		html, err := svc.CompilePreview(preview, []byte(cart(other.ID)), projectID, source.DraftPath, "zh-CN", true)
		if err == nil || strings.Contains(string(html), other.DraftPath) {
			t.Fatalf("预览不得读取其他站点或工程的结账路径，目标 %q，错误 %v", other.DraftPath, err)
		}
	}
}
