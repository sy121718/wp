package feature

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	blockdto "go_wp/internal/module/block/dto"
	blockservice "go_wp/internal/module/block/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 从主题表单请求到真实文档，再回读持久化状态，防止预览意外走保存、应用或发布。
func TestThemePreviewPageDraftIsReadOnly(t *testing.T) {
	db, pages, pid := newPageService(t)
	ctx := t.Context()
	projects := projectservice.NewService(db)
	sites := projectservice.NewSiteService(db, nil)
	tpl := injectStructureTemplatePort(t, db, pages)
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: tpl, StructureTemplates: tpl})
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: pid, Name: "山野手记", Settings: json.RawMessage(`{"colors":{"primary":"#134579"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	header, err := tpl.Create(ctx, &contenttemplatedto.CreateReq{ProjectID: pid, Name: "杂志页眉", EntityType: "header", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"brand","type":"core.heading","props":{"tag":"h3","text":"山野手记   /   FIELD NOTES"}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	block, err := blockservice.NewService(db, projects, nil).Create(ctx, &blockdto.CreateReq{ProjectID: pid, Name: "订阅入口", Kind: "block", Document: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"cta","type":"core.button","props":{"text":"订阅手记","action":"external","value":"https://example.com","hoverBg":"#136246"}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	site, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: pid, Code: "journal", Name: "山野杂志", PrimaryDomain: "journal.example.com", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}, Appearance: json.RawMessage(`{"colors":{"primary":"#abcdef"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	doc := json.RawMessage(fmt.Sprintf(`{"settings":{"layout":{"mode":"boxed","maxWidth":"960px","safePadding":{"desktop":"32px","mobile":"16px"}},"seo":{"title":"山野杂志首页"},"themeOverride":{"colors":{"accent":"#ae5732"}}},"root":[
		{"type":"core.heading","id":"title","props":{"text":"去山里，过一个慢周末","tag":"h1"}},
		{"type":"core.text","id":"intro","props":{"text":"从山脚的老车站出发，沿溪流寻找林间的木屋。"}},
		{"type":"core.globalref","id":"ref","props":{"blockId":%q}}
	]}`, block.ID))
	page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: pid, SiteID: site.ID, Kind: "home", ContentTargetType: "none", DraftPath: "/journal", DraftDocument: doc})
	if err != nil {
		t.Fatal(err)
	}
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "其他工程"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: other.ID, SiteID: defaultSiteIDForProject(t, db, other.ID), Kind: "home", ContentTargetType: "none", DraftPath: "/private-draft", DraftDocument: json.RawMessage(pageDocument)})
	if err != nil {
		t.Fatal(err)
	}
	canPreview := true
	view.SetAdminPort(view.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool { return canPreview || path != "/api/page/draft/save" },
		CSRFToken: func(*web.Ctx) string { return "theme-preview-test" },
		Resource:  func(_ *web.Ctx, path, method string) *view.Resource { return &view.Resource{URL: path, Title: path} },
	})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	h := projecthttp.NewThemeAdminHandle(projects, pages)
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(r)
	r.Use(view.FailureMiddleware(view.RenderFailure))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/themes/settings", h.ThemeSettings)
	if err := r.Group("/admin/themes").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.Page().POST("/admin/themes/preview", web.NoStore, h.PreviewThemePage)
	for _, permission := range []bool{false, true} {
		canPreview = permission
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/themes/settings?id="+theme.ID, nil))
		body := w.Body.String()
		if w.Code != 200 || strings.Contains(body, page.ID) != permission || strings.Contains(body, foreign.ID) || strings.Contains(body, "/private-draft") || strings.Contains(body, "去山里") {
			t.Fatalf("候选页面不符合访问范围，权限=%v 状态=%d 内容=%.240s", permission, w.Code, body)
		}
		if permission && (!strings.Contains(body, "山野杂志首页") || !strings.Contains(body, "/journal")) {
			t.Fatal("候选缺少页面名称或地址")
		}
	}
	preview := func(id, headerID, color string) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		m := multipart.NewWriter(&body)
		for key, value := range map[string]string{"id": theme.ID, "previewPageId": id, "headerTemplateId": headerID, "colors.primary": color, "colors.accent": "#123456", "button.background": "#21704b"} {
			if err := m.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/themes/preview", &body)
		req.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	w := preview(page.ID, header.ID, "#239157")
	html := w.Body.String()
	if w.Code != 200 || w.Header().Get("X-Theme-Preview") != "1" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("完整预览失败 %d %v %.280s", w.Code, w.Header(), html)
	}
	for _, want := range []string{"<body inert", "去山里", "FIELD NOTES", "订阅手记", "--sky-c-primary:#239157", "--sky-c-accent:#ae5732", "--sky-btn-bg:#21704b", "#136246", "script-src'none'"} {
		if !strings.Contains(strings.ReplaceAll(html, " ", ""), strings.ReplaceAll(want, " ", "")) {
			t.Errorf("预览缺少 %s", want)
		}
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, "#abcdef") || strings.Contains(html, "#134579") {
		t.Fatal("预览包含运行脚本或原站点、主题颜色")
	}
	if w := preview(page.ID, "", "#345612"); w.Code != 200 || strings.Contains(w.Body.String(), "FIELD NOTES") || !strings.Contains(w.Body.String(), "#345612") {
		t.Fatal("临时解绑或改色未生效")
	}
	for _, tc := range []struct{ id, header, color string }{
		{foreign.ID, header.ID, "#339922"}, {uuid.NewString(), header.ID, "#339922"}, {"", header.ID, "#339922"}, {page.ID, uuid.NewString(), "#339922"}, {page.ID, header.ID, "red;display:none"},
	} {
		w := preview(tc.id, tc.header, tc.color)
		if w.Code < 400 || w.Code >= 500 || w.Header().Get("X-Theme-Preview") != "" || strings.Contains(w.Body.String(), "去山里") {
			t.Errorf("无效预览应拒绝 %+v 实际 %d", tc, w.Code)
		}
	}
	saved, err := projects.GetTheme(ctx, theme.ID)
	if err != nil || !strings.Contains(string(saved.Settings), "#134579") || strings.Contains(string(saved.Settings), header.ID) {
		t.Fatalf("预览更改了主题 %v", err)
	}
	current, err := sites.GetSite(ctx, pid, site.ID)
	if err != nil || current.ConfigVersion != site.ConfigVersion || !strings.Contains(string(current.Appearance), "#abcdef") {
		t.Fatalf("预览更改了站点 %v", err)
	}
	now, err := pages.Detail(ctx, &pagedto.DetailReq{ProjectID: pid, ID: page.ID})
	if err != nil || now.DraftVersion != page.DraftVersion || now.StagedArtifactID != nil || now.ActiveArtifactID != nil || strings.Contains(string(now.DraftDocument), "#239157") {
		t.Fatalf("预览更改了页面 %v", err)
	}
}
