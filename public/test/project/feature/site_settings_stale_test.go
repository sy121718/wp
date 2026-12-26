package feature

import (
	"context"
	projectenums "go_wp/internal/module/project/enums"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestSaveSiteScriptsMarksStaleOnlyWhenChanged(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Skip("本地 PostgreSQL 不可用，跳过")
	}
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "站点设置 stale 用例"})
	if err != nil {
		t.Fatalf("创建工程失败: %v", err)
	}
	pageID := "70000000-0000-0000-0000-0000000000a1"
	if err := db.Exec(
		"INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, create_time, update_time) "+
			"VALUES (?, ?, (SELECT id FROM sites WHERE project_id = ?), 'home', 'none', '/', '{}'::jsonb, 1, now(), now())", pageID, project.ID, project.ID).Error; err != nil {
		t.Fatalf("准备页面失败: %v", err)
	}
	pages := pageservice.NewService(db, nil, nil, projects, nil, nil, nil, nil)
	h := projecthttp.NewSiteSettingsAdminHandle(projects, pages, nil)

	staleOf := func() bool {
		var stale bool
		if qerr := db.Raw("SELECT stale FROM pages WHERE id = ?", pageID).Scan(&stale).Error; qerr != nil {
			t.Fatalf("读 stale 失败: %v", qerr)
		}
		return stale
	}
	save := func(headScripts string) {
		t.Helper()
		form := url.Values{
			"projectId":   {project.ID},
			"name":        {project.Name},
			"headScripts": {headScripts},
		}
		engine := web.New(nil)
		pageview.InstallOnRouter(engine)
		engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
		// 与生产装配一致：请求级取词作用域与统一成功出口由应用装一次。
		engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
		engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		engine.Group("").SuccessFragment().POST("/admin/settings/scripts/save", h.SaveSiteScripts).OnSuccess(projectenums.MsgSiteSettingsSaved, "站点设置已保存")
		req := httptest.NewRequest(http.MethodPost, "/admin/settings/scripts/save", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `role="status"`) {
			t.Fatalf("保存应 200 渲染成功提示页，实际 %d（body=%s）", rec.Code, rec.Body.String())
		}
	}

	save(`<script>console.log("ga")</script>`)
	if !staleOf() {
		t.Fatal("改 headScripts 后页面应被标 stale（否则线上一个字节都不变）")
	}
	t.Log("① 改 headScripts → 页面已标 stale")

	if err := db.Exec("UPDATE pages SET stale = false WHERE id = ?", pageID).Error; err != nil {
		t.Fatalf("复位 stale 失败: %v", err)
	}
	save(`<script>console.log("ga")</script>`)
	if staleOf() {
		t.Fatal("内容未变时不该标 stale（会把保存变成一次全站重建）")
	}
	t.Log("② 内容未变再保存 → 未标记（只点了保存的行为不变）")
}
