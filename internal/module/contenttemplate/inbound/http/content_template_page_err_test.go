package contenttemplatehttp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

const ctProjectListErrText = `pq: relation "projects" does not exist (SQLSTATE 42P01)`

type ctFailingProjects struct {
	projectcontract.ProjectService
}

func (ctFailingProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return nil, errors.New(ctProjectListErrText)
}

type ctCalls struct {
	impact  int
	list    int
	product int
	content int
}

type ctCountingTemplates struct {
	contenttemplatecontract.ContentTemplateService
	calls *ctCalls
}

func (s ctCountingTemplates) Impact(context.Context, *contenttemplatedto.ImpactReq) (*contenttemplatedto.ImpactResp, error) {
	s.calls.impact++
	return &contenttemplatedto.ImpactResp{Available: true}, nil
}

func (s ctCountingTemplates) List(context.Context, *contenttemplatedto.ListReq) ([]*contenttemplatedto.TemplateResp, error) {
	s.calls.list++
	return []*contenttemplatedto.TemplateResp{}, nil
}

func ctCountingSampleProduct(calls *ctCalls) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) {
		calls.product++
		return "", nil
	}
}

func ctCountingSampleArticle(calls *ctCalls) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) {
		calls.content++
		return "", nil
	}
}

func TestContentTemplatesPageProjectListFailureReturnsJSON(t *testing.T) {
	rawErr := errors.New(ctProjectListErrText)
	calls := &ctCalls{}

	rec := renderContentTemplatesPageWithDeps(t, ctCountingTemplates{calls: calls}, ctFailingProjects{},
		ctCountingSampleProduct(calls), ctCountingSampleArticle(calls),
		"/admin/content-templates?entityType=header")
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("工程列表读不到（主数据失败）应为 500，实际 %d：%s", rec.Code, body)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("页面失败出口应为 HTML（Content-Type 含 text/html），得到 %q", ct)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Errorf("页面失败应渲染共享错误区：%s", body)
	}

	if !strings.Contains(body, response.InternalFallback) {
		t.Errorf("失败响应应带归口文案，实际：%s", body)
	}
	for _, forbidden := range []string{
		"uiInternalErr",
		rawErr.Error(),
		ctProjectListErrText,
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("失败响应不应出现 %q：%s", forbidden, body)
		}
	}

	if calls.impact != 0 || calls.list != 0 || calls.product != 0 || calls.content != 0 {
		t.Errorf("工程失败后不该再查引用面/清单/样例实体，实际 impact=%d list=%d product=%d content=%d",
			calls.impact, calls.list, calls.product, calls.content)
	}

	if !ctTestLogHasRawError(t, rawErr) {
		t.Errorf("日志里没有 error=%q 的结构化记录 —— 归口变成了丢弃", rawErr.Error())
	}
}

const ctTemplateListErrText = `pq: relation "content_templates" does not exist (SQLSTATE 42P01)`

type ctOKProjects struct {
	projectcontract.ProjectService
}

func (ctOKProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: "project-1", Name: "默认站点"}}, nil
}

type ctFailingTemplates struct {
	contenttemplatecontract.ContentTemplateService

	err error
}

func (ctFailingTemplates) Impact(context.Context, *contenttemplatedto.ImpactReq) (*contenttemplatedto.ImpactResp, error) {
	return &contenttemplatedto.ImpactResp{Available: true}, nil
}

func (s ctFailingTemplates) List(context.Context, *contenttemplatedto.ListReq) ([]*contenttemplatedto.TemplateResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return nil, errors.New(ctTemplateListErrText)
}

func TestContentTemplatesPageMainListFailureReturnsJSON(t *testing.T) {
	handle := NewHandle(ctFailingTemplates{}, ContentTemplatePagePorts{Projects: ctOKProjects{}})
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene(contentTemplateErrScene).GET("/admin/content-templates",
		handle.ContentTemplatesPage)
	if err := engine.Group("/admin/content-templates").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/content-templates", nil))
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("主数据读不到应为 500，实际 %d：%s", rec.Code, body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("页面失败出口应为 HTML，得到 %q", ct)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Errorf("页面失败应渲染共享错误区：%s", body)
	}

	if !strings.Contains(body, response.InternalFallback) {
		t.Errorf("失败响应应带归口文案：%s", body)
	}
	for _, forbidden := range []string{
		"uiInternalErr", "还没有内容模板",
		"SQLSTATE", "42P01", "content_templates\"",
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("失败响应不应出现 %q", forbidden)
		}
	}
}

type ctTemplatesStub struct {
	contenttemplatecontract.ContentTemplateService
	list []*contenttemplatedto.TemplateResp
}

func (ctTemplatesStub) Impact(context.Context, *contenttemplatedto.ImpactReq) (*contenttemplatedto.ImpactResp, error) {
	return &contenttemplatedto.ImpactResp{Available: true}, nil
}

func (s ctTemplatesStub) List(context.Context, *contenttemplatedto.ListReq) ([]*contenttemplatedto.TemplateResp, error) {
	return s.list, nil
}

var ctPageTestLogDirs sync.Map

func renderContentTemplatesPage(t *testing.T, svc contenttemplatecontract.ContentTemplateService) *httptest.ResponseRecorder {
	t.Helper()
	return renderContentTemplatesPageLang(t, svc, "")
}

func renderContentTemplatesPageWithDeps(t *testing.T, templatesSvc contenttemplatecontract.ContentTemplateService,
	projects projectcontract.ProjectService,
	sampleProduct func(context.Context, string) (string, error),
	sampleArticle func(context.Context, string) (string, error),
	target string) *httptest.ResponseRecorder {
	t.Helper()

	logDir := filepath.Join(t.TempDir(), "logs")
	ctPageTestLogDirs.Store(t.Name(), logDir)
	if err := logger.Init(logger.Config{BaseDir: logDir}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = logger.Close() })

	handle := NewHandle(templatesSvc, ContentTemplatePagePorts{Projects: projects, SampleProductID: sampleProduct, SampleArticleID: sampleArticle})
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene(contentTemplateErrScene).GET("/admin/content-templates",
		handle.ContentTemplatesPage)
	if err := engine.Group("/admin/content-templates").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func renderContentTemplatesPageLang(t *testing.T, svc contenttemplatecontract.ContentTemplateService, lang string) *httptest.ResponseRecorder {
	t.Helper()
	target := "/admin/content-templates"
	if lang != "" {
		target += "?lang=" + lang
	}
	return renderContentTemplatesPageWithDeps(t, svc, ctOKProjects{}, nil, nil, target)
}

func TestContentTemplatesPageSuccessRendersList(t *testing.T) {
	rec := renderContentTemplatesPage(t, ctTemplatesStub{list: []*contenttemplatedto.TemplateResp{
		{ID: "tpl-1", Name: "站点页眉模板", EntityType: "header", DraftVersion: 3},
	}})
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("成功应为 200，实际 %d：%s", rec.Code, body)
	}
	if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "no-store") {
		t.Errorf("成功页不该带 no-store，得到 %q", cc)
	}
	for _, want := range []string{"</html>", "站点页眉模板"} {
		if !strings.Contains(body, want) {
			t.Errorf("列表页应含 %q", want)
		}
	}
	for _, forbidden := range []string{"列表没读出来", "还没有内容模板"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("有数据时不该出现失败/空态文案 %q", forbidden)
		}
	}
}

func TestContentTemplatesPageEmptyRendersEmptyState(t *testing.T) {
	rec := renderContentTemplatesPage(t, ctTemplatesStub{})
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("空列表应为 200，实际 %d：%s", rec.Code, body)
	}
	if !strings.Contains(body, "还没有内容模板") {
		t.Errorf("空列表应显示「还没有内容模板」：%s", body)
	}
	if strings.Contains(body, "列表没读出来") {
		t.Errorf("空列表不是装载失败，不该显示失败文案")
	}

	if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "no-store") {
		t.Errorf("成功空态不该带 no-store（那是失败页的缓存语义），得到 %q", cc)
	}
}

const ctInternalErrorKey = response.InternalFallback

func TestContentTemplatesPageMainListFailureRendersEnglishWhenTermPresent(t *testing.T) {

	i18n.InjectForTest(map[string]map[string]string{
		response.InternalKey: {"en-US": "EN-INTERNAL-ERROR"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	rec := renderContentTemplatesPageLang(t, ctFailingTemplates{}, "en-US")
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("主列表读不到应为 500，实际 %d：%s", rec.Code, body)
	}
	if !strings.Contains(body, "EN-INTERNAL-ERROR") {
		t.Errorf("英文请求应出现词条译文：%s", body)
	}
	for _, forbidden := range []string{
		contentTemplateErrInternalFallback, response.InternalKey,
		ctTemplateListErrText, html.EscapeString(ctTemplateListErrText),
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("英文请求不应出现 %q", forbidden)
		}
	}
}

func TestContentTemplatesPageMainListFailureFallsBackWhenTermMissing(t *testing.T) {
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	rec := renderContentTemplatesPageLang(t, ctFailingTemplates{}, "en-US")
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("主列表读不到应为 500，实际 %d：%s", rec.Code, body)
	}

	if !strings.Contains(body, ctInternalErrorKey) {
		t.Errorf("缺词条时应落中文兜底 %q：%s", ctInternalErrorKey, body)
	}
	for _, forbidden := range []string{ctTemplateListErrText, html.EscapeString(ctTemplateListErrText)} {
		if strings.Contains(body, forbidden) {
			t.Errorf("缺词条时不应出现 %q", forbidden)
		}
	}
}

func TestContentTemplatesPageLoadFailureKeepsRawErrorInLog(t *testing.T) {
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	rawErr := errors.New(`pq: relation "content_templates" does not exist (SQLSTATE 42P01)`)
	rec := renderContentTemplatesPage(t, ctFailingTemplates{err: rawErr})

	body := rec.Body.String()
	for _, leaked := range []string{rawErr.Error(), html.EscapeString(rawErr.Error())} {
		if strings.Contains(body, leaked) {
			t.Fatalf("归口失败：原文进了页面：%s", body)
		}
	}

	if !ctTestLogHasRawError(t, rawErr) {
		t.Errorf("日志里没有 error=%q 的结构化记录 —— 归口变成了丢弃", rawErr.Error())
	}

	if ctTestLogHasRawError(t, errors.New(`pq: relation "never_happened_ct" does not exist`)) {
		t.Errorf("自检失败：本次没发生过的原文也被判定为命中")
	}
}

func ctTestLogDir(t *testing.T) string {
	t.Helper()
	value, ok := ctPageTestLogDirs.Load(t.Name())
	if !ok {
		t.Fatalf("用例 %s 尚未装配测试路由，日志目录未知", t.Name())
	}
	return value.(string)
}

func ctTestLogHasRawError(t *testing.T, rawErr error) bool {
	t.Helper()
	want := rawErr.Error()
	root := ctTestLogDir(t)
	found := false
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		if !strings.Contains(filepath.ToSlash(path), "/"+contentTemplateErrScene+"/") {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var record map[string]any
			if json.Unmarshal([]byte(line), &record) != nil {
				continue
			}
			if got, ok := record["error"].(string); ok && got == want {
				found = true
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("遍历日志目录 %s 失败：%v", root, err)
	}
	return found
}

// 「设为生效」只提交当前模板 id，不能混入批量删除时勾选的 ids。
func TestContentTemplatesActivateButtonIsNotInsideDeleteForm(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(*web.Ctx, string, string) bool { return true },
		Resource: func(_ *web.Ctx, path, _ string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "设为生效"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	rec := renderContentTemplatesPage(t, ctTemplatesStub{list: []*contenttemplatedto.TemplateResp{
		{ID: "tpl-1", Name: "站点页眉模板", EntityType: "header", DraftVersion: 3},
		{ID: "tpl-2", Name: "当前生效模板", EntityType: "header", DraftVersion: 1, IsDefault: true},
	}})
	body := rec.Body.String()

	const activate = `method="post" action="/api/contenttemplate/activate"`
	if strings.Count(body, activate) != 1 {
		t.Fatalf("只有未生效模板应有激活表单：%s", body)
	}
	_, block, _ := strings.Cut(body, activate)
	form, _, closed := strings.Cut(block, "</form>")
	if !closed || !strings.Contains(form, `name="id" value="tpl-1"`) || !strings.Contains(form, `type="submit"`) || strings.Contains(form, `name="ids"`) || strings.Contains(form, "data-write-include") {
		t.Errorf("激活按钮必须提交当前模板 id，且不能引入批量勾选项：%s", form)
	}
	// 批量删除表单必须收窄到只包批量条；勾选框靠 form 属性关联。
	deleteForm := strings.Index(body, `<form id="ct-bulk-form"`)
	if deleteForm < 0 {
		t.Fatalf("批量删除表单缺少稳定 id")
	}
	deleteFormEnd := strings.Index(body[deleteForm:], "</form>")
	if deleteFormEnd < 0 {
		t.Fatalf("批量删除表单未闭合")
	}
	inside := body[deleteForm : deleteForm+deleteFormEnd]
	if strings.Contains(inside, "/api/contenttemplate/activate") {
		t.Error("激活入口不得位于批量删除表单内（会带上勾选行的 ids）")
	}
	if !strings.Contains(body, `form="ct-bulk-form"`) {
		t.Error("行勾选框应用 form 属性关联批量删除表单")
	}
}

type editLoadSource struct {
	contenttemplatecontract.ContentTemplateService
	err error
}

func (s editLoadSource) Get(context.Context, *contenttemplatedto.GetReq) (*contenttemplatedto.TemplateResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &contenttemplatedto.TemplateResp{ID: "t1", EntityType: "product", ProjectID: "p1"}, nil
}

func TestContentTemplateEditPreservesHTTPFailure(t *testing.T) {
	internal := errors.New("private SQLSTATE 42P01")
	for _, tc := range []struct {
		name              string
		getErr, sampleErr error
		status            int
	}{
		{"模板不存在", contenttemplateenums.Err(contenttemplateenums.ErrNotFound), nil, http.StatusNotFound},
		{"模板查询失败", internal, nil, http.StatusInternalServerError},
		{"样例查询失败", nil, internal, http.StatusInternalServerError},
		{"工程缺少样例", nil, nil, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := NewHandle(editLoadSource{err: tc.getErr}, ContentTemplatePagePorts{SampleProductID: func(context.Context, string) (string, error) {
				called = true
				return "", tc.sampleErr
			}})
			router := web.New(nil)
			pageview.InstallOnRouter(router)
			router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
			router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
			router.Page().GET("/admin/content-templates/edit", h.ContentTemplateEditPage)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/content-templates/edit?id=t1&project=p1", nil))
			body := rec.Body.String()
			if rec.Code != tc.status || called != (tc.getErr == nil) || strings.Contains(body, "SQLSTATE") || rec.Header().Get("Location") != "" || !strings.Contains(body, "</html>") {
				t.Fatalf("模板编辑状态 %d，查询样例 %v，响应 %s", rec.Code, called, body)
			}
		})
	}
}

func TestContentTemplatesSampleLookupPerEntity(t *testing.T) {
	templates := ctTemplatesStub{list: []*contenttemplatedto.TemplateResp{
		{ID: "p1", Name: "商品一", EntityType: "product"},
		{ID: "p2", Name: "商品二", EntityType: "product"},
		{ID: "a1", Name: "文章一", EntityType: "article"},
		{ID: "a2", Name: "文章二", EntityType: "article"},
		{ID: "h1", Name: "结构一", EntityType: "header"},
	}}
	product, article := 0, 0
	rec := renderContentTemplatesPageWithDeps(t, templates, ctOKProjects{}, func(_ context.Context, p string) (string, error) {
		if p != "project-1" {
			t.Fatalf("取样工程错误 %q", p)
		}
		product++
		return "p&7", nil
	}, func(context.Context, string) (string, error) {
		article++
		return "", errors.New("secret sample failure")
	}, "/admin/content-templates?project=project-1")
	if rec.Code != http.StatusOK || product != 1 || article != 1 || strings.Contains(rec.Body.String(), "secret sample failure") || !strings.Contains(rec.Body.String(), "文章二") {
		t.Fatalf("样例查询只应执行一次且失败不影响其他行，状态 %d，商品 %d，文章 %d", rec.Code, product, article)
	}
}
