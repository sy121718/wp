package feature

import (
	"context"
	projectenums "go_wp/internal/module/project/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/internal/templates"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

type cms008Fixture struct {
	router    *web.Router
	projects  *projectservice.Service
	pages     *pageservice.Service
	db        *gorm.DB
	projectID string
	siteID    string
}

func newCMS008Env(t *testing.T) *cms008Fixture {
	t.Helper()
	pubRoot := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", pubRoot)
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(t.Context(), &projectdto.CreateReq{
		Name:     "CMS-008 语言设置站点",
		Settings: []byte(`{"langURLMode":"default_plain"}`),
	})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	var siteID string
	if err := db.Raw("SELECT id FROM sites WHERE project_id = ? LIMIT 1", project.ID).Scan(&siteID).Error; err != nil || siteID == "" {
		t.Fatalf("读取工程默认站点失败: siteID=%q err=%v", siteID, err)
	}
	pubSvc := pubservice.NewService(db)
	sites := projectservice.NewSiteService(db, nil)
	pages := pageservice.NewService(db, nil, pubSvc, projects, nil, nil, nil, nil)
	pages.Link(pageservice.PageLinkDeps{Sites: sites})
	projects.Link(projectservice.ProjectLinkDeps{LocaleRetire: pages})

	if _, err := projects.SaveLocales(t.Context(), &projectdto.LocalesSaveReq{
		ProjectID: project.ID,
		Locales: []projectdto.LocaleItem{
			{Lang: "zh-CN", IsDefault: true},
			{Lang: "en-US", SortOrder: 1},
		},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	handle := projecthttp.NewSiteSettingsAdminHandle(projects, pages, nil)
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	router.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/settings", handle.SiteSettings)
	router.Fragment().POST("/admin/settings/locales/rows", handle.LocaleRowsFragment)
	router.SuccessFragment().POST("/admin/settings/locales/save", handle.SaveSiteLocales).OnSuccess(projectenums.SiteLocalesSaved, "语言清单已保存。")
	if err := router.Group("/admin/settings").BindViews(); err != nil {
		t.Fatal(err)
	}

	return &cms008Fixture{
		router:    router,
		projects:  projects,
		pages:     pages,
		db:        db,
		projectID: project.ID,
		siteID:    siteID,
	}
}

func (f *cms008Fixture) insertPublishedLocalePage(t *testing.T, pageID, lang, activePath string) {
	t.Helper()
	now := time.Now().UTC()
	if err := f.db.Exec(
		`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, create_time, update_time)
		 VALUES (?, ?, ?, 'home', 'none', ?, '{}'::jsonb, 1, false, ?, ?)`,
		pageID, f.projectID, f.siteID, "pages/"+pageID+"/draft.json", now, now,
	).Error; err != nil {
		t.Fatalf("插入页面失败: %v", err)
	}
	f.insertLiveLocale(t, pageID, lang, activePath, "92000000-0000-0000-0000-0000000000"+pageID[len(pageID)-2:])
}

func (f *cms008Fixture) insertLiveLocale(t *testing.T, pageID, lang, activePath, artifactID string) {
	t.Helper()
	now := time.Now().UTC()
	if err := f.db.Exec(
		`INSERT INTO page_routes (project_id, site_id, path, page_id, route_kind, artifact_id, update_time, enabled)
		 VALUES (?, ?, ?, ?, 'active', ?, ?, true)`,
		f.projectID, f.siteID, activePath, pageID, artifactID, now,
	).Error; err != nil {
		t.Fatalf("插入激活路由失败: %v", err)
	}
	if err := f.db.Exec(
		`INSERT INTO page_publications (slot, page_id, lang, active_path, artifact_id, artifact_hash, published_at, update_time, input_version)
		 VALUES ('live', ?, ?, ?, ?, ?, ?, ?, 1)`,
		pageID, lang, activePath, artifactID, "hash-"+lang, now, now,
	).Error; err != nil {
		t.Fatalf("插入语言发布记录失败: %v", err)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	loc, perr := store.PutArtifact(&publish.Artifact{
		Hash:          "hash-" + lang,
		CanonicalPath: activePath,
		Entries: map[string][]byte{
			"index.html":    []byte("<html><body>en</body></html>"),
			"manifest.json": []byte(`{}`),
		},
	})
	if perr != nil {
		t.Fatalf("写入测试产物失败: %v", perr)
	}
	pubStore, serr := publish.PublicationStoreForSpace(publish.ActiveRoot(), f.siteID)
	if serr != nil {
		t.Fatalf("解析站点发布空间失败: %v", serr)
	}
	if aerr := pubStore.Activate(activePath, loc); aerr != nil {
		t.Fatalf("激活测试路径失败: %v", aerr)
	}
}

func (f *cms008Fixture) activeLinkPresent(t *testing.T, activePath string) bool {
	t.Helper()
	pubStore, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), f.siteID)
	if err != nil {
		t.Fatalf("解析站点发布空间失败: %v", err)
	}
	st, err := pubStore.Inspect(activePath)
	if err != nil {
		t.Fatalf("检查访问面路径失败: %v", err)
	}
	return st != nil && st.Locator != nil
}

func (f *cms008Fixture) langURLMode(t *testing.T) string {
	t.Helper()
	mode, err := f.projects.SiteLangURLMode(context.Background(), f.projectID)
	if err != nil {
		t.Fatalf("读取 langURLMode 失败: %v", err)
	}
	return mode
}

type receiptRow struct {
	ID           int64
	Action       string
	ReceiptState string
	CompletedAt  *time.Time
}

func (f *cms008Fixture) deactivateReceipts(t *testing.T, pageID string) []receiptRow {
	t.Helper()
	var rows []receiptRow
	if err := f.db.Raw(
		`SELECT id, action, receipt_state, completed_at
		 FROM publication_receipts
		 WHERE source_type = 'page' AND source_id = ? AND action = 'deactivate'
		 ORDER BY id ASC`, pageID,
	).Scan(&rows).Error; err != nil {
		t.Fatalf("查询下线回执失败: %v", err)
	}
	return rows
}

func (f *cms008Fixture) activeRouteCount(t *testing.T, path string) int64 {
	t.Helper()
	var n int64
	if err := f.db.Raw(
		`SELECT COUNT(*) FROM page_routes WHERE site_id = ? AND path = ? AND route_kind = 'active'`,
		f.siteID, path,
	).Scan(&n).Error; err != nil {
		t.Fatalf("查询激活路由失败: %v", err)
	}
	return n
}

func (f *cms008Fixture) publicationCount(t *testing.T, pageID, lang string) int64 {
	t.Helper()
	var n int64
	if err := f.db.Raw(
		`SELECT COUNT(*) FROM page_publications WHERE slot = 'live' AND page_id = ? AND lang = ?`,
		pageID, lang,
	).Scan(&n).Error; err != nil {
		t.Fatalf("查询语言发布记录失败: %v", err)
	}
	return n
}

func TestCMS008ValidModeWithInvalidLocalesLeavesAllUnchanged(t *testing.T) {
	f := newCMS008Env(t)
	pageID := "91000000-0000-0000-0000-000000000001"
	f.insertPublishedLocalePage(t, pageID, "en-US", "/en/about")

	rec := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
		"projectId":     {f.projectID},
		"langURLMode":   {"all_prefix"},
		"langs":         {"zh CN"},
		"defaultIndex":  {"0"},
		"enabledIndex":  {"0"},
		"confirmRetire": {"true"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("合法 URL 方案配无效语言清单应返回 400，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("错误响应缺少 data-ui-error：%s", rec.Body.String())
	}
	if got := f.langURLMode(t); got != "default_plain" {
		t.Fatalf("无效提交不得改写 langURLMode：got=%q want=default_plain", got)
	}
	rows := localeLangs(t, f.projects, f.projectID)
	if len(rows) != 2 || rows[0].Lang != "zh-CN" || rows[1].Lang != "en-US" {
		t.Fatalf("无效提交不得改写语言清单：%+v", rows)
	}
	if pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("无效提交不得标记页面待重建")
	}
	if f.activeRouteCount(t, "/en/about") != 1 || f.publicationCount(t, pageID, "en-US") != 1 {
		t.Fatal("无效提交不得下线任何激活路径或发布记录")
	}
	if recs := f.deactivateReceipts(t, pageID); len(recs) != 0 {
		t.Fatalf("无效提交不得产生下线回执：%+v", recs)
	}
}

func TestCMS008FailureBetweenWritesRollsBackWithoutSideEffects(t *testing.T) {
	f := newCMS008Env(t)
	pageID := "91000000-0000-0000-0000-000000000002"
	f.insertPublishedLocalePage(t, pageID, "en-US", "/en/products")

	if err := f.db.Exec(`
		CREATE OR REPLACE FUNCTION fail_project_locales_write() RETURNS trigger AS $$
		BEGIN
			RAISE EXCEPTION 'injected project_locales failure';
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER trg_fail_project_locales_write
		BEFORE DELETE ON public.project_locales
		FOR EACH ROW EXECUTE FUNCTION fail_project_locales_write();
	`).Error; err != nil {
		t.Fatalf("注入失败触发器失败: %v", err)
	}
	t.Cleanup(func() {
		_ = f.db.Exec(`DROP TRIGGER IF EXISTS trg_fail_project_locales_write ON public.project_locales; DROP FUNCTION IF EXISTS fail_project_locales_write();`).Error
	})

	rec := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
		"projectId":     {f.projectID},
		"langURLMode":   {"all_prefix"},
		"langs":         {"zh-CN"},
		"defaultIndex":  {"0"},
		"enabledIndex":  {"0"},
		"confirmRetire": {"true"},
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("两处持久化之间注入失败应返回 500，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if got := f.langURLMode(t); got != "default_plain" {
		t.Fatalf("事务回滚后 langURLMode 必须保持原值 default_plain，实际 %q", got)
	}
	rows := localeLangs(t, f.projects, f.projectID)
	if len(rows) != 2 || rows[0].Lang != "zh-CN" || rows[1].Lang != "en-US" {
		t.Fatalf("事务回滚后语言清单必须保持原值，实际 %+v", rows)
	}
	if pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("事务回滚后不得标记页面待重建")
	}
	if f.activeRouteCount(t, "/en/products") != 1 || f.publicationCount(t, pageID, "en-US") != 1 {
		t.Fatal("事务回滚后不得撤回已激活路径或发布记录")
	}
	if recs := f.deactivateReceipts(t, pageID); len(recs) != 0 {
		t.Fatalf("事务回滚后不得产生下线回执：%+v", recs)
	}
}

func TestCMS008RetireActiveLocaleRequiresConfirmAndTracksReceipts(t *testing.T) {
	f := newCMS008Env(t)
	pageID := "91000000-0000-0000-0000-000000000003"
	f.insertPublishedLocalePage(t, pageID, "en-US", "/en/contact")

	// 1. 后台设置页必须展示激活路径影响和未默认勾选的确认项。
	pageRec := httptest.NewRecorder()
	f.router.ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, "/admin/settings?project="+f.projectID, nil))
	if pageRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/settings -> %d", pageRec.Code)
	}
	pageBody := pageRec.Body.String()
	for _, want := range []string{
		`已激活路径：1 条`,
		`当前站点有 1 条已激活路径`,
		`name="confirmRetire" value="true"`,
	} {
		if !strings.Contains(pageBody, want) {
			t.Fatalf("设置页缺少影响展示或确认控件 %q", want)
		}
	}
	if strings.Contains(pageBody, `name="confirmRetire" value="true" checked`) {
		t.Fatal("confirmRetire 不得默认勾选")
	}

	// 2. 未确认：拒绝（409），设置、清单、路由、发布记录、回执与 stale 均不变。
	unconfirmed := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
		"projectId":    {f.projectID},
		"langURLMode":  {"all_prefix"},
		"langs":        {"zh-CN"},
		"defaultIndex": {"0"},
		"enabledIndex": {"0"},
	})
	if unconfirmed.Code != http.StatusConflict {
		t.Fatalf("未确认下线应返回 409，实际 %d：%s", unconfirmed.Code, unconfirmed.Body.String())
	}
	if !strings.Contains(unconfirmed.Body.String(), "en-US") || !strings.Contains(unconfirmed.Body.String(), "1") {
		t.Fatalf("未确认提示应包含受影响语言与路径数：%s", unconfirmed.Body.String())
	}
	if got := f.langURLMode(t); got != "default_plain" {
		t.Fatalf("未确认不得改写 langURLMode：%q", got)
	}
	if rows := localeLangs(t, f.projects, f.projectID); len(rows) != 2 {
		t.Fatalf("未确认不得改写语言清单：%+v", rows)
	}
	if f.activeRouteCount(t, "/en/contact") != 1 || f.publicationCount(t, pageID, "en-US") != 1 || !f.activeLinkPresent(t, "/en/contact") {
		t.Fatal("未确认不得撤回路由、发布记录或物理访问路径")
	}
	if recs := f.deactivateReceipts(t, pageID); len(recs) != 0 {
		t.Fatalf("未确认不得产生下线回执：%+v", recs)
	}
	if pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("未确认不得触发页面待重建")
	}

	// 3. 确认成功：设置与语言清单一起提交，路由下线，发布回执完成收尾，页面标记 stale。
	confirmed := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
		"projectId":     {f.projectID},
		"langURLMode":   {"all_prefix"},
		"langs":         {"zh-CN"},
		"defaultIndex":  {"0"},
		"enabledIndex":  {"0"},
		"confirmRetire": {"true"},
	})
	if confirmed.Code != http.StatusOK || !strings.Contains(confirmed.Body.String(), `role="status"`) {
		t.Fatalf("确认下线应成功，实际 %d：%s", confirmed.Code, confirmed.Body.String())
	}
	if got := f.langURLMode(t); got != "all_prefix" {
		t.Fatalf("确认后 langURLMode 应更新为 all_prefix，实际 %q", got)
	}
	rows := localeLangs(t, f.projects, f.projectID)
	if len(rows) != 1 || rows[0].Lang != "zh-CN" {
		t.Fatalf("确认后语言清单应仅保留 zh-CN，实际 %+v", rows)
	}
	if f.activeRouteCount(t, "/en/contact") != 0 || f.publicationCount(t, pageID, "en-US") != 0 || f.activeLinkPresent(t, "/en/contact") {
		t.Fatal("确认后应下线 en-US 的激活路径、清理发布记录并撤回物理访问路径")
	}
	recs := f.deactivateReceipts(t, pageID)
	if len(recs) != 1 || recs[0].ReceiptState != "committed" || recs[0].CompletedAt == nil {
		t.Fatalf("确认后应生成并完成 1 条 deactivate 发布回执，实际 %+v", recs)
	}
	if !pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("确认后语言与 URL 方案变更应标记页面待重建")
	}

	// 4. 重复确认：幂等，不产生重复回执，也不再次触发页面待重建。
	if err := f.db.Exec("UPDATE pages SET stale = false WHERE id = ?", pageID).Error; err != nil {
		t.Fatalf("复位 stale 失败: %v", err)
	}
	repeat := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
		"projectId":     {f.projectID},
		"langURLMode":   {"all_prefix"},
		"langs":         {"zh-CN"},
		"defaultIndex":  {"0"},
		"enabledIndex":  {"0"},
		"confirmRetire": {"true"},
	})
	if repeat.Code != http.StatusOK || !strings.Contains(repeat.Body.String(), `role="status"`) {
		t.Fatalf("重复确认应幂等成功，实际 %d：%s", repeat.Code, repeat.Body.String())
	}
	if got := f.langURLMode(t); got != "all_prefix" {
		t.Fatalf("重复确认后 langURLMode 异常：%q", got)
	}
	if rows := localeLangs(t, f.projects, f.projectID); len(rows) != 1 || rows[0].Lang != "zh-CN" {
		t.Fatalf("重复确认后语言清单异常：%+v", rows)
	}
	if f.activeRouteCount(t, "/en/contact") != 0 || f.publicationCount(t, pageID, "en-US") != 0 {
		t.Fatal("重复确认后激活路径与发布记录应维持已下线")
	}
	if again := f.deactivateReceipts(t, pageID); len(again) != 1 || again[0].ID != recs[0].ID {
		t.Fatalf("重复确认不应产生重复下线回执：%+v vs %+v", again, recs)
	}
	if pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("重复确认无变更不应再次标记页面待重建")
	}
}

func (f *cms008Fixture) retireIntentReceipts(t *testing.T) []receiptRow {
	t.Helper()
	var rows []receiptRow
	if err := f.db.Raw(
		`SELECT id, action, receipt_state, completed_at
		 FROM publication_receipts
		 WHERE source_type = 'project' AND source_id = ? AND action = 'retire_locales'
		 ORDER BY id ASC`, f.projectID,
	).Scan(&rows).Error; err != nil {
		t.Fatalf("查询工程级下线待办回执失败: %v", err)
	}
	return rows
}

func (f *cms008Fixture) injectDeactivateReceiptFailure(t *testing.T) {
	t.Helper()
	if err := f.db.Exec(`
		CREATE OR REPLACE FUNCTION fail_deactivate_receipt_insert() RETURNS trigger AS $$
		BEGIN
			IF NEW.action = 'deactivate' THEN
				RAISE EXCEPTION 'injected deactivate receipt failure';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER trg_fail_deactivate_receipt_insert
		BEFORE INSERT ON public.publication_receipts
		FOR EACH ROW EXECUTE FUNCTION fail_deactivate_receipt_insert();
	`).Error; err != nil {
		t.Fatalf("注入下线回执失败触发器失败: %v", err)
	}
	t.Cleanup(func() {
		f.dropDeactivateReceiptFailure(t)
	})
}

func (f *cms008Fixture) dropDeactivateReceiptFailure(t *testing.T) {
	t.Helper()
	if err := f.db.Exec(`DROP TRIGGER IF EXISTS trg_fail_deactivate_receipt_insert ON public.publication_receipts; DROP FUNCTION IF EXISTS fail_deactivate_receipt_insert();`).Error; err != nil {
		t.Errorf("清理下线回执故障触发器失败: %v", err)
	}
}

func TestCMS008DeletedLocalePreReceiptFailureRecoversFromDurableIntent(t *testing.T) {
	f := newCMS008Env(t)
	pageID := "91000000-0000-0000-0000-000000000004"
	f.insertPublishedLocalePage(t, pageID, "en-US", "/en/faq")
	f.injectDeactivateReceiptFailure(t)

	// 直接从清单删掉 en-US 行并确认下线；配置提交后、写页面级 deactivate 回执前失败。
	rec := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
		"projectId":     {f.projectID},
		"langURLMode":   {"all_prefix"},
		"langs":         {"zh-CN"},
		"defaultIndex":  {"0"},
		"enabledIndex":  {"0"},
		"confirmRetire": {"true"},
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("下线事务写回执前失败应返回 500，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if rows := localeLangs(t, f.projects, f.projectID); len(rows) != 1 || rows[0].Lang != "zh-CN" {
		t.Fatalf("配置事务已提交后清单应已删掉 en-US，实际 %+v", rows)
	}
	if f.activeRouteCount(t, "/en/faq") != 1 || f.publicationCount(t, pageID, "en-US") != 1 || !f.activeLinkPresent(t, "/en/faq") {
		t.Fatal("下线失败时旧路径仍有效（预期由持久待办恢复）")
	}
	intents := f.retireIntentReceipts(t)
	if len(intents) != 1 || intents[0].ReceiptState != "pending" {
		t.Fatalf("配置提交后必须保留 1 条 pending 的 retire_locales 恢复依据，实际 %+v", intents)
	}
	if recs := f.deactivateReceipts(t, pageID); len(recs) != 0 {
		t.Fatalf("写回执前已失败，不应存在 deactivate 回执：%+v", recs)
	}

	// 撤掉故障后，不重新提交配置，直接从持久待办恢复。
	f.dropDeactivateReceiptFailure(t)
	if _, err := f.pages.ConvergePendingReceipts(t.Context()); err != nil {
		t.Fatalf("从持久待办收敛恢复失败: %v", err)
	}
	if f.activeRouteCount(t, "/en/faq") != 0 || f.publicationCount(t, pageID, "en-US") != 0 || f.activeLinkPresent(t, "/en/faq") {
		t.Fatal("恢复后旧路径、发布记录与物理链接应全部下线")
	}
	if recs := f.deactivateReceipts(t, pageID); len(recs) != 1 || recs[0].ReceiptState != "committed" || recs[0].CompletedAt == nil {
		t.Fatalf("恢复后页面 deactivate 回执应进入 committed 终态，实际 %+v", recs)
	}
	if afterIntents := f.retireIntentReceipts(t); len(afterIntents) != 1 || afterIntents[0].ReceiptState != "committed" || afterIntents[0].CompletedAt == nil {
		t.Fatalf("恢复后工程级 retire_locales 待办应进入 committed 终态，实际 %+v", afterIntents)
	}
	if !pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("恢复后应将需要重建的页面标记 stale=true")
	}

	// 重复恢复不得多做一次有效下线或产生重复回执。
	if err := f.db.Exec("UPDATE pages SET stale = false WHERE id = ?", pageID).Error; err != nil {
		t.Fatalf("复位 stale 失败: %v", err)
	}
	if n, err := f.pages.ConvergePendingReceipts(t.Context()); err != nil || n != 0 {
		t.Fatalf("重复恢复应幂等无新增收敛：n=%d err=%v", n, err)
	}
	if recs := f.deactivateReceipts(t, pageID); len(recs) != 1 {
		t.Fatalf("重复恢复不应产生重复 deactivate 回执：%+v", recs)
	}
	if pageStaleOf(t, f.db, pageID).Stale {
		t.Fatal("重复恢复不应再次标记页面待重建")
	}
}

func TestCMS008OldRetireIntentDoesNotWithdrawReEnabledOrRepublishedPath(t *testing.T) {
	t.Run("语言已重新启用", func(t *testing.T) {
		f := newCMS008Env(t)
		pageID := "91000000-0000-0000-0000-000000000005"
		f.insertPublishedLocalePage(t, pageID, "en-US", "/en/re-enabled")
		f.injectDeactivateReceiptFailure(t)

		rec := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
			"projectId":     {f.projectID},
			"langs":         {"zh-CN"},
			"defaultIndex":  {"0"},
			"enabledIndex":  {"0"},
			"confirmRetire": {"true"},
		})
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("预期注入失败返回 500，实际 %d", rec.Code)
		}
		// 重新启用 en-US。
		if _, err := f.projects.SaveLocales(t.Context(), &projectdto.LocalesSaveReq{
			ProjectID: f.projectID,
			Locales:   []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}, {Lang: "en-US", SortOrder: 1}},
		}); err != nil {
			t.Fatalf("重新启用 en-US 失败: %v", err)
		}
		f.dropDeactivateReceiptFailure(t)
		if _, err := f.pages.ConvergePendingReceipts(t.Context()); err != nil {
			t.Fatalf("收敛旧待办失败: %v", err)
		}
		if f.activeRouteCount(t, "/en/re-enabled") != 1 || f.publicationCount(t, pageID, "en-US") != 1 || !f.activeLinkPresent(t, "/en/re-enabled") {
			t.Fatal("旧待办不得误撤重新启用语言的有效路径")
		}
		if recs := f.deactivateReceipts(t, pageID); len(recs) != 0 {
			t.Fatalf("重新启用后不应产生 deactivate 回执：%+v", recs)
		}
		if afterIntents := f.retireIntentReceipts(t); len(afterIntents) != 1 || afterIntents[0].ReceiptState != "committed" {
			t.Fatalf("旧待办应安全结案，实际 %+v", afterIntents)
		}
	})

	t.Run("路径已发布新版本", func(t *testing.T) {
		f := newCMS008Env(t)
		pageID := "91000000-0000-0000-0000-000000000006"
		f.insertPublishedLocalePage(t, pageID, "en-US", "/en/republished")
		f.injectDeactivateReceiptFailure(t)

		rec := postForm(t, f.router, "/admin/settings/locales/save", url.Values{
			"projectId":     {f.projectID},
			"langs":         {"zh-CN"},
			"defaultIndex":  {"0"},
			"enabledIndex":  {"0"},
			"confirmRetire": {"true"},
		})
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("预期注入失败返回 500，实际 %d", rec.Code)
		}
		// 模拟该路径被新版本产物覆盖。
		newArtifactID := "93000000-0000-0000-0000-000000000006"
		newPublishedAt := time.Now().UTC().Add(5 * time.Second)
		if err := f.db.Exec(
			`UPDATE page_publications SET artifact_id = ?, artifact_hash = 'hash-en-v2', published_at = ? WHERE slot = 'live' AND page_id = ? AND lang = 'en-US'`,
			newArtifactID, newPublishedAt, pageID,
		).Error; err != nil {
			t.Fatalf("更新测试发布记录为新版本失败: %v", err)
		}
		f.dropDeactivateReceiptFailure(t)
		if _, err := f.pages.ConvergePendingReceipts(t.Context()); err != nil {
			t.Fatalf("收敛旧待办失败: %v", err)
		}
		if f.activeRouteCount(t, "/en/republished") != 1 || f.publicationCount(t, pageID, "en-US") != 1 || !f.activeLinkPresent(t, "/en/republished") {
			t.Fatal("旧待办不得误撤新版本发布后的有效路径")
		}
		if recs := f.deactivateReceipts(t, pageID); len(recs) != 0 {
			t.Fatalf("新版本发布后不应产生旧待办 deactivate 回执：%+v", recs)
		}
	})
}

// 一个页面的多语言下线回执仅能撤回核验通过的旧版本。
func TestCMS008RetireOnlyVerifiedPublicationSlots(t *testing.T) {
	f := newCMS008Env(t)
	pageID := "91000000-0000-0000-0000-000000000007"
	f.insertPublishedLocalePage(t, pageID, "fr-FR", "/fr/old")
	f.insertLiveLocale(t, pageID, "de-DE", "/de/new", "92000000-0000-0000-0000-000000000008")
	langs := []string{"fr-FR", "de-DE", "ja-JP"}
	for _, lang := range langs {
		if err := f.db.Table("page_publications").Create(map[string]any{
			"page_id": pageID, "lang": lang, "slot": "staged", "artifact_id": "95000000-0000-0000-0000-000000000007", "draft_version": 2, "update_time": time.Now().UTC(),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	impacts, err := f.pages.LocaleRetireImpacts(t.Context(), f.projectID, langs)
	if err != nil || impacts["fr-FR"] != 1 || impacts["de-DE"] != 1 || impacts["ja-JP"] != 0 {
		t.Fatalf("只有线上路径计入下线范围，实际 %v err=%v", impacts, err)
	}
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		_, err := f.pages.RegisterLocaleRetireTx(t.Context(), tx, f.projectID, langs)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// 登记后德语重发，日语一直只有暂存，法语可安全撤回。
	if err := f.db.Table("page_publications").Where("slot = 'live' AND page_id = ? AND lang = ?", pageID, "de-DE").Updates(map[string]any{
		"artifact_id": "93000000-0000-0000-0000-000000000008", "published_at": time.Now().UTC().Add(time.Second),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.pages.ConvergePendingReceipts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.activeRouteCount(t, "/fr/old") != 0 || f.activeLinkPresent(t, "/fr/old") || f.activeRouteCount(t, "/de/new") != 1 || !f.activeLinkPresent(t, "/de/new") {
		t.Fatal("旧回执只能下线法语路径")
	}
	var rows []struct{ Lang, Slot string }
	if err := f.db.Table("page_publications").Where("page_id = ?", pageID).Order("lang, slot").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Lang != "de-DE" || rows[0].Slot != "live" || rows[1].Lang != "de-DE" || rows[1].Slot != "staged" || rows[2].Lang != "ja-JP" || rows[2].Slot != "staged" {
		t.Fatalf("应保留德语线上和暂存、日语暂存，实际 %+v", rows)
	}
}
