package feature

import (
	"context"
	"go_wp/pkg/pagination"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	pagedto "go_wp/internal/module/page/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func defaultSiteIDForProject(t *testing.T, db *gorm.DB, projectID string) string {
	t.Helper()
	site, err := projectservice.NewSiteService(db, nil).GetDefaultSite(context.Background(), projectID)
	if err != nil || site == nil || strings.TrimSpace(site.ID) == "" {
		t.Fatalf("查询工程默认站点失败: project=%s site=%+v err=%v", projectID, site, err)
	}
	return site.ID
}

func TestPageFormFollowsActiveArtifactNotDraftOrStaging(t *testing.T) {
	db, pages, project := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, project)
	withDefaultPlainFeature(t)
	ctx := context.Background()
	if err := db.Exec("INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now())", project, project).Error; err != nil {
		t.Fatal(err)
	}
	forms := presentationservice.NewService(db, nil, nil, nil, nil, nil)
	artifacts := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"first","type":"core.form","props":{"fields":[{"name":"name","type":"text","label":"姓名","required":true}]}},{"id":"second","type":"core.form","props":{"fields":[{"name":"phone","type":"tel","label":"电话","required":true}]}}]}`
	page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: project, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/contact", DraftDocument: []byte(doc)})
	if err != nil {
		t.Fatal(err)
	}
	build := func(lang string) *publish.Artifact {
		t.Helper()
		b, e := pages.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: lang})
		if e != nil {
			t.Fatal(e)
		}
		a, e := artifacts.GetArtifact(publish.ArtifactLocator(b.StagedHash))
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	activate := func(lang string) {
		t.Helper()
		if _, err := pages.Publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: lang}); err != nil {
			t.Fatal(err)
		}
	}
	key := func(a *publish.Artifact, inst string) string {
		t.Helper()
		for k, f := range a.Manifest.Forms {
			if f.Instance == inst && strings.Contains(string(a.Entries["index.html"]), `name="_form" value="`+k+`"`) {
				return k
			}
		}
		t.Fatalf("产物没有渲染预期表单: %+v", a.Manifest.Forms)
		return ""
	}
	submitWithSite := func(path, project, srcSiteID, key string, values map[string]string, want int) {
		t.Helper()
		err := forms.SubmitSiteForm(ctx, &presentationdto.SiteFormSubmitReq{
			ProjectID: project, SourceSiteID: srcSiteID, PagePath: path, Contract: key,
			Fields: values, IPHash: "page-test",
		}, nil)
		if want == 0 {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		status, _ := facing.StatusOf(err)
		if status != want || (want == 409 && !strings.Contains(err.Error(), presentationenums.ErrSiteFormStale)) {
			t.Fatalf("期望 %d 结果 %d: %v", want, status, err)
		}
	}
	submit := func(path, project, key string, values map[string]string, want int) {
		t.Helper()
		submitWithSite(path, project, siteID, key, values, want)
	}
	en := build("en-US")
	old := key(en, "first")
	second := key(en, "second")
	path := en.CanonicalPath
	if path != "/en/contact" || en.Manifest.Lang != "en-US" || en.Manifest.SourceID != page.ID {
		t.Fatalf("手工页来源错误: %+v", en.Manifest)
	}
	values := map[string]string{"name": "Ann", "phone": "another form"}
	submit(path, project, old, values, 409) // 只有构建，尚未激活。
	activate("en-US")
	// 缺少可信 SourceSiteID 的提交必须 fail-closed（409）且不落库。
	submitWithSite(path, project, "", old, values, 409)
	submit(path, project, old, values, 0)
	submit(path, project, second, map[string]string{"phone": "02"}, 0)
	zh := build("zh-CN")
	activate("zh-CN")
	submit(zh.CanonicalPath, project, old, values, 409)
	neighbor, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "另一工程"})
	if err != nil {
		t.Fatal(err)
	}
	neighborSiteID := defaultSiteIDForProject(t, db, neighbor.ID)
	submitWithSite(path, neighbor.ID, neighborSiteID, old, values, 409)
	submit(path, project, "", values, 409)
	if _, err := pages.SaveDraft(ctx, &pagedto.SaveDraftReq{ID: page.ID, ExpectedVersion: page.DraftVersion, DraftPath: page.DraftPath, DraftDocument: []byte(strings.ReplaceAll(doc, `"name":"name"`, `"name":"email"`))}); err != nil {
		t.Fatal(err)
	}
	submit(path, project, old, values, 0)
	next := build("en-US")
	newer := key(next, "first")
	if old == newer {
		t.Fatal("新表单契约未更新")
	}
	submit(path, project, newer, map[string]string{"email": "a@example.com"}, 409)
	submit(path, project, old, values, 0)
	activate("en-US")
	submit(path, project, old, values, 409)
	submit(path, project, newer, map[string]string{"email": "a@example.com"}, 0)
	if _, err := pages.Rollback(ctx, &pagedto.RollbackReq{ID: page.ID, Lang: "en-US", TargetHash: en.Hash}); err != nil {
		t.Fatal(err)
	}
	submit(path, project, newer, values, http.StatusConflict)
	submit(path, project, old, values, 0)
	src := presentationmodel.FormSubmissionSource{ProjectID: project, SourceType: publish.SourceTypePage, SourceID: page.ID, Locale: "en-US"}
	for instance, want := range map[string]int64{"first": 5, "second": 1} {
		rows, receiptCount, err := presentationmodel.NewModel(db).ListFormSubmissions(ctx, presentationmodel.FormSubmissionFilter{Source: src, Instance: instance}, pagination.ByPage(1, 20))
		if err != nil || receiptCount != want || int64(len(rows)) != want {
			t.Fatalf("%s 收件数错误: count=%d err=%v", instance, receiptCount, err)
		}
		for _, r := range rows {
			if r.Locale != "en-US" || r.ProjectID != project || r.PagePath != path || r.FormNodeID != instance || strings.Contains(string(r.Payload), "another form") {
				t.Fatalf("不可信提交归属或混表: %+v payload=%s", r, r.Payload)
			}
			if r.SourceSiteID == nil || *r.SourceSiteID != siteID {
				t.Fatalf("来源站点归属错误: %+v", r)
			}
		}
	}
}

func TestFormInboxFollowsPageIdentityWhenPublishedPathIsReused(t *testing.T) {
	db, pages, project := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, project)
	ctx := t.Context()
	forms := presentationservice.NewService(db, nil, nil, projectservice.NewService(db), nil, publicationservice.NewService(db))
	forms.Link(presentationservice.PresentationLinkDeps{Page: pages.(presentationcontract.PublishedFormPages)})
	const path = "/annual-signup"
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"signup","type":"core.form","props":{"fields":[{"name":"name","type":"text","label":"姓名"}]}}]}`)
	publishPage := func() (string, *publish.Artifact) {
		t.Helper()
		page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: project, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: path, DraftDocument: doc})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pages.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: "zh-CN"}); err != nil {
			t.Fatal(err)
		}
		active, err := pages.Publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: "zh-CN"})
		if err != nil {
			t.Fatal(err)
		}
		store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
		art, err := store.GetArtifact(publish.ArtifactLocator(active.ActiveHash))
		if err != nil {
			t.Fatal(err)
		}
		return page.ID, art
	}
	first, art := publishPage()
	for contract := range art.Manifest.Forms {
		if err := forms.SubmitSiteForm(ctx, &presentationdto.SiteFormSubmitReq{
			ProjectID: project, SourceSiteID: siteID, PagePath: art.CanonicalPath, Contract: contract,
			Fields: map[string]string{"name": "旧活动报名"},
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if box, err := forms.FormInbox(ctx, &presentationdto.SiteFormInboxQuery{PageID: first, Locale: "zh-CN"}); err != nil || box.Pagination.Total != 1 {
		t.Fatalf("旧活动应有自己的报名：%v", err)
	}
	if err := pages.Delete(ctx, &pagedto.DeleteReq{ID: first}); err != nil {
		t.Fatal(err)
	}
	second, current := publishPage()
	if current.CanonicalPath != art.CanonicalPath {
		t.Fatal("用例未真正复用原发布路径")
	}
	box, err := forms.FormInbox(ctx, &presentationdto.SiteFormInboxQuery{PageID: second, Locale: "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	if len(box.Rows) != 0 || box.Pagination.Total != 0 {
		t.Fatal("新页面沿用同一报名网址和表单节点，不应收到旧活动报名")
	}

	homeDoc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"homeform","type":"core.form","props":{"fields":[{"name":"email","type":"email","label":"邮箱"}]}}]}`)
	homePage, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: project, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/", DraftDocument: homeDoc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pages.Build(ctx, &pagedto.BuildReq{ID: homePage.ID, Lang: "zh-CN"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pages.Publish(ctx, &pagedto.PublishReq{ID: homePage.ID, Lang: "zh-CN"}); err != nil {
		t.Fatal(err)
	}
	homeBox, err := forms.FormInbox(ctx, &presentationdto.SiteFormInboxQuery{PageID: homePage.ID})
	if err != nil {
		t.Fatalf("首页 / 经归一化路径 /index 打开表单收件箱失败: %v", err)
	}
	if len(homeBox.Forms) != 1 || homeBox.Locale != "zh-CN" {
		t.Fatalf("首页表单收件箱元信息不符合预期: %+v", homeBox)
	}
}

func TestPageFormHTTPUsesPublishedGuardAndReloadMessage(t *testing.T) {
	db, pages, project := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, project)
	ctx := t.Context()
	doc := `{"settings":{"layout":{"mode":"full"},"access":{"type":"members"}},"root":[{"id":"contact","type":"core.form","props":{"fields":[{"name":"message","type":"text","label":"留言"}]}}]}`
	page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: project, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/members-contact", DraftDocument: []byte(doc)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pages.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
		t.Fatal(err)
	}
	active, err := pages.Publish(ctx, &pagedto.PublishReq{ID: page.ID})
	if err != nil {
		t.Fatal(err)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	art, err := store.GetArtifact(publish.ArtifactLocator(active.ActiveHash))
	if err != nil {
		t.Fatal(err)
	}
	var key string
	for k := range art.Manifest.Forms {
		key = k
	}
	if key == "" || art.Manifest.Access == nil {
		t.Fatal("未发布受保护的表单")
	}
	const receiptKey = "formReceived"
	var terms []struct{ ItemKey, Lang, ItemValue string }
	if err := db.Table("sys_i18n").Where("item_key IN ? AND status = 1", []string{presentationenums.ErrSiteFormStale, receiptKey}).Find(&terms).Error; err != nil {
		t.Fatal(err)
	}
	translations := map[string]map[string]string{presentationenums.ErrSiteFormStale: {}, receiptKey: {}}
	for _, term := range terms {
		translations[term.ItemKey][term.Lang] = term.ItemValue
	}
	i18n.InjectForTest(translations, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", false))
	view.InstallOnRouter(router)
	router.Use(view.FailureMiddleware(view.RenderFailure), func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.Use(templates.FailedRenderMiddleware(func(_ *web.Ctx, err error) { t.Errorf("真实模板渲染失败: %v", err) }))
	// 测试中间件模拟 HostContextMiddleware 注入可信站点归属；X-Test-Omit-Site=1 用于负向校验。
	router.Use(func(c *web.Ctx) {
		if c.Request().Header.Get("X-Test-Omit-Site") != "1" {
			c.Set(builtin.SiteProjectIDKey, project)
			c.Set(builtin.SiteIDKey, siteID)
			c.Set(builtin.SiteDomainKey, "form-test.example.test")
		}
		c.Next()
	})
	forms := presentationservice.NewService(db, nil, nil, nil, nil, nil)
	router.Group("").Scene("presentation").Fragment().POST("/api/site/form/submit", presentationhttp.NewSiteFormHandle(forms, "test-pepper").Submit)
	if err := router.Group("/api/site/form").BindViews(); err != nil {
		t.Fatal(err)
	}
	requestWithSite := func(k, lang string, omitSite bool) (int, string) {
		t.Helper()
		v := url.Values{"project": {project}, "page_path": {art.CanonicalPath}, "_form": {k}, "message": {"Hello"}}
		req := httptest.NewRequest(http.MethodPost, "/api/site/form/submit", strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept-Language", lang)
		if omitSite {
			req.Header.Set("X-Test-Omit-Site", "1")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("收件响应必须禁止缓存")
		}
		return w.Code, w.Body.String()
	}
	request := func(k, lang string) (int, string) {
		t.Helper()
		return requestWithSite(k, lang, false)
	}
	for lang, want := range map[string]string{"zh-CN": "重新加载页面", "en-US": "Reload the page"} {
		status, body := request("", lang)
		if status != 409 || !strings.Contains(body, want) || !strings.Contains(body, "data-ui-error") || strings.Contains(body, "<html") {
			t.Fatalf("旧版本未返回可操作的局部提示: %d %s", status, body)
		}
	}
	builtin.SetAccessGuardLoginProbe(nil)
	t.Cleanup(func() { builtin.SetAccessGuardLoginProbe(nil) })
	if status, _ := request(key, "en-US"); status != 403 {
		t.Fatalf("会员页不能匿名收件: %d", status)
	}
	builtin.SetAccessGuardLoginProbe(func(*web.Ctx) bool { return true })
	// 缺少可信 SiteID 的 HTTP 提交即使已登录也必须返回 409 且不落库。
	if status, body := requestWithSite(key, "en-US", true); status != 409 || !strings.Contains(body, "data-ui-error") || strings.Contains(body, "<html") {
		t.Fatalf("缺少可信 SourceSiteID 的提交应被 409 拒绝: %d %s", status, body)
	}
	for lang, want := range map[string]string{
		"zh-CN": "已收到你的提交，我们会尽快处理。",
		"en-US": "We have received your submission and will process it as soon as possible.",
	} {
		if got := translations[receiptKey][lang]; got != want {
			t.Fatalf("%s 成功回执种子 = %q，期望 %q", lang, got, want)
		}
		for range 5 {
			status, body := request(key, lang)
			if status != http.StatusOK || !strings.Contains(body, `role="status"`) || !strings.Contains(body, "<p>"+want+"</p>") {
				t.Fatalf("%s 会员收件回执不符: %d %s", lang, status, body)
			}
		}
	}
	if status, _ := request(key, "en-US"); status != 429 {
		t.Fatalf("有效表单不得绕开限流: %d", status)
	}
	src := presentationmodel.FormSubmissionSource{ProjectID: project, SourceType: publish.SourceTypePage, SourceID: page.ID, Locale: art.Manifest.Lang}
	rows, receiptCount, err := presentationmodel.NewModel(db).ListFormSubmissions(ctx, presentationmodel.FormSubmissionFilter{Source: src, Instance: "contact"}, pagination.ByPage(1, 20))
	if err != nil || receiptCount != 10 {
		t.Fatalf("拒绝请求不应写入: %d %v", receiptCount, err)
	}
	for _, r := range rows {
		if r.SourceSiteID == nil || *r.SourceSiteID != siteID || r.SourceDomain != "form-test.example.test" {
			t.Fatalf("HTTP 收件来源站点/域名归属错误: %+v", r)
		}
	}
}
