package feature

import (
	"github.com/google/uuid"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	pagedto "go_wp/internal/module/page/dto"
	pagehttp "go_wp/internal/module/page/http"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDesignResetScopeConflictAndRecovery(t *testing.T) {
	db, svc, pid := newPageService(t)
	ctx := t.Context()
	projects := projectservice.NewService(db)
	tpl := injectStructureTemplatePort(t, db, svc)
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: tpl, StructureTemplates: tpl})
	svc.Link(pageservice.PageLinkDeps{DesignDrafts: tpl})
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: pid, Name: "视觉继承", Settings: json.RawMessage(`{"colors":{"primary":"#134579"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	siteID := defaultSiteIDForProject(t, db, pid)
	other, err := projectservice.NewSiteService(db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: pid, Code: "journal", Name: "山野", PrimaryDomain: "journal.example.com", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"themeOverride":{"colors":{"primary":"#abcdef"}}},"root":[{"id":"title","type":"core.heading","props":{"text":"保留这段内容","tag":"h1","advanced":{"backgroundColor":{"desktop":"#be3412"}}}}]}`)
	create := func(site, path string) *pagedto.PageResp {
		p, e := svc.Create(ctx, &pagedto.CreateReq{ProjectID: pid, SiteID: site, Kind: "home", ContentTargetType: "none", DraftPath: path, DraftDocument: raw})
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	a, b, outside := create(siteID, "/one"), create(siteID, "/two"), create(other.ID, "/three")
	read := func(id string) *pagedto.PageResp {
		p, e := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: pid, ID: id})
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	req := pagedto.DesignResetReq{ThemeID: theme.ID, SiteID: siteID, Scope: "site", Mode: "smart", Groups: []string{"colors"}}
	do := func(action string) *pagedto.DesignResult {
		req.Action = action
		v, e := svc.DesignReset(ctx, &req)
		if e != nil {
			t.Fatalf("%s: %v", action, e)
		}
		return v.(*pagedto.DesignResult)
	}
	reject := func(action string) {
		req.Action = action
		if _, e := svc.DesignReset(ctx, &req); e == nil {
			t.Fatalf("应拒绝 %s", action)
		}
	}
	if r := do("preview"); r.Changed != 0 || r.Unknown < 2 {
		t.Fatalf("未知值未保护 %+v", r)
	}
	req.Scope = "page"
	req.Target = outside.ID
	reject("preview")
	req.Scope = "site"
	req.Target = ""
	req.Mode = "full"
	prev := do("preview")
	if len(prev.Documents) != 2 || !strings.Contains(prev.Preview, "保留这段内容") || read(a.ID).DraftVersion != 1 {
		t.Fatal("预览应返回两页并且不写库")
	}
	req.Digest = prev.Digest
	req.Groups = []string{"buttons"}
	reject("apply")
	req.Groups = []string{"colors"}
	req.Snapshot = do("apply").Snapshot
	reject("apply")
	for _, p := range []*pagedto.PageResp{read(a.ID), read(b.ID)} {
		if p.DraftVersion != 2 || strings.Contains(string(p.DraftDocument), "#abcdef") || !strings.Contains(string(p.DraftDocument), "保留这段内容") {
			t.Fatalf("错误的接管结果 %s", p.DraftDocument)
		}
	}
	if read(outside.ID).DraftVersion != 1 {
		t.Fatal("跨站点写入")
	}
	do("restore")
	reject("restore")
	if p := read(a.ID); p.DraftVersion != 3 || !strings.Contains(string(p.DraftDocument), "#abcdef") {
		t.Fatal("还原失败")
	}
	req.Digest = do("preview").Digest
	req.Snapshot = do("apply").Snapshot
	if _, err = svc.SaveDraft(ctx, &pagedto.SaveDraftReq{ID: b.ID, ExpectedVersion: 4, DraftPath: b.DraftPath, DraftDocument: raw}); err != nil {
		t.Fatal(err)
	}
	reject("restore")
	if read(a.ID).DraftVersion != 4 || read(b.ID).DraftVersion != 5 {
		t.Fatal("冲突还原发生局部写入")
	}
	header, e := tpl.Create(ctx, &contenttemplatedto.CreateReq{ProjectID: pid, EntityType: "header", Name: "共享", DraftDocument: raw})
	if e != nil {
		t.Fatal(e)
	}
	req.SiteID = ""
	req.Scope = "footer"
	req.Target = header.ID
	reject("preview")
	req.Scope = "header"
	req.Digest = do("preview").Digest
	req.Snapshot = do("apply").Snapshot
	do("restore")
	saved, e := tpl.GetScoped(ctx, pid, header.ID)
	if e != nil || saved.DraftVersion != 3 || !strings.Contains(string(saved.DraftDocument), "#abcdef") {
		t.Fatalf("模板还原失败 %v", e)
	}
	req.Snapshot = uuid.NewString()
	reject("restore")
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		return
	}
	view.SetAdminPort(view.AdminPort{CanAccess: func(*web.Ctx, string, string) bool { return true }, CSRFToken: func(*web.Ctx) string { return "reset-test" }, Resource: func(_ *web.Ctx, path, method string) *view.Resource { return &view.Resource{URL: path, Title: path} }})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(r)
	r.Use(view.FailureMiddleware(view.RenderFailure))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/themes/settings", projecthttp.NewThemeAdminHandle(projects, svc).ThemeSettings)
	if e := r.Group("/admin/themes").BindViews(); e != nil {
		t.Fatal(e)
	}
	r.JSON().POST("/admin/themes/design-reset", web.NoStore, pagehttp.NewHandle(svc).DesignReset)
	mux := http.NewServeMux()
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(assets)))
	mux.Handle("/", r)
	server := httptest.NewServer(mux)
	defer server.Close()
	output, e := exec.CommandContext(ctx, "node", "design_reset_browser.test.cjs", server.URL+"/admin/themes/settings?id="+theme.ID, siteID).CombinedOutput()
	if e != nil {
		t.Fatalf("%s %v", output, e)
	}
	t.Log(string(output))
}
