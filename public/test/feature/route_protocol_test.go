package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatservice "go_wp/internal/module/livechat/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// TestAssembledRouteProtocols 通过真实组合根验收方法与响应，不另维护全站路由快照。
func TestAssembledRouteProtocols(t *testing.T) {
	// 此配置只指向从测试模板克隆的临时库；路由验收不启动后台任务。
	_, moves := ssrGrantMoves(t)
	cfg := support.NewComponentTestConfig(t)
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: cfg, InitComponents: true,
		RouteRegistrar: func(e *web.Router) {
			var buildErr error
			assembly, buildErr = routers.BuildAssembly(t.Context(), e, nil)
			if buildErr != nil {
				assembly.Stop()
				t.Fatal(buildErr)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	assertSSRGrantRoutes(t, engine, moves)
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	session, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}

	// 创建一个带可辨识正文的真实草稿：预览成功必须交编译文档，不能交后台 Jet 页面或错误壳。
	const projectID = "a21ec337-a1c1-4cc1-903c-3d092298a174"
	support.SeedProjectRow(t, db, projectID, "预览协议测试")
	siteID := support.ActivateBrowserSite(t, db, projectID, "protocol.example.test")
	created, err := support.SendRequest(engine, support.RequestOptions{
		Method: http.MethodPost, Path: "/api/page/create",
		Headers: map[string]string{"Cookie": session.Cookie, "X-CSRF-Token": session.CSRFToken},
		RawBody: []byte(`{"projectId":"` + projectID + `","siteId":"` + siteID + `","kind":"home","contentTargetType":"none","draftPath":"/route-protocol","draftDocument":{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading","type":"core.heading","props":{"text":"独立草稿正文"}}]}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var page struct{ ID string }
	if err := support.DecodeResponseData(created, &page); err != nil || created.Code != http.StatusOK || page.ID == "" {
		t.Fatalf("准备预览草稿失败：%d %s", created.Code, created.Body.String())
	}

	chatProjects := projectservice.NewService(db)
	chat := livechatservice.NewService(livechatservice.ServiceDeps{DB: db, Projects: chatProjects, ModuleSettings: chatProjects})
	if _, err := chat.SaveSettings(t.Context(), &livechatdto.SettingsSaveReq{ProjectID: projectID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	conv, err := chat.OpenOrResumeSession(t.Context(), "vis-protocol", &livechatdto.VisitorSessionReq{ProjectID: projectID})
	if err != nil {
		t.Fatal(err)
	}
	chatAction := "projectId=" + projectID + "&conversationId=" + conv.SessionID
	chatFragment := `data-livechat-conv-id="` + conv.SessionID + `"`
	for _, tc := range []struct {
		method, path, protocol string
		loggedIn               bool
		body                   string
		status                 int
		want                   string
	}{
		{"GET", "/api/captcha", "json", false, "", 200, `"captcha_id"`},
		{"GET", "/admin/menus", "page", false, "", 401, ""},
		{"GET", "/admin/menus", "page", true, "", 200, `id="menu-filter-keyword"`},
		{"GET", "/admin/menus/new", "fragment", true, "", 200, `id="menu-form"`},
		{"GET", "/admin/menus/edit", "fragment", true, "", 400, ""},
		{"GET", "/api/menu/tree", "json", true, "", 200, ""},
		{"GET", "/admin/livechat/conversations", "page", false, "", 401, ""},
		{"GET", "/api/livechat/settings", "json", false, "", 401, ""},
		{"GET", "/admin/livechat/conversations?projectId=" + projectID, "page", true, "", 200, `id="livechat-workbench"`},
		{"GET", "/admin/livechat/settings?projectId=" + projectID, "page", true, "", 200, `id="livechat-settings-form"`},
		{"GET", "/api/livechat/settings?projectId=" + projectID, "json", true, "", 200, ""},
		{"GET", "/admin/livechat/conversations?projectId=" + projectID, "page", true, "", 200, conv.SessionID},
		{"GET", "/api/livechat/conversations/detail?projectId=" + projectID + "&id=" + conv.SessionID, "fragment", true, "", 200, chatFragment},
		{"GET", "/api/livechat/conversations/detail", "fragment", true, "", 400, ""},
		{"POST", "/api/livechat/reply", "fragment", false, "", 401, ""},
		{"POST", "/api/livechat/reply", "fragment", true, chatAction, 400, ""},
		{"POST", "/api/livechat/takeover", "fragment", true, chatAction, 200, chatFragment},
		{"POST", "/api/livechat/reply", "fragment", true, chatAction + "&content=protocol-reply", 200, "protocol-reply"},
		{"POST", "/api/livechat/release", "fragment", true, chatAction, 200, chatFragment},
		{"POST", "/api/livechat/dissolve-room", "fragment", true, chatAction, 200, chatFragment},
		{"POST", "/api/livechat/close", "fragment", true, chatAction, 200, chatFragment},
		{"GET", "/admin/inventory/reasons", "page", false, "", 401, ""},
		{"GET", "/admin/inventory/reasons?project=" + projectID, "page", true, "", 200, `id="rs-project"`},
		{"GET", "/admin/inventory/reasons/new?project=" + projectID, "fragment", true, "", 200, `id="rs-new-code"`},
		{"GET", "/admin/inventory/reasons/edit", "fragment", true, "", 400, ""},
		{"GET", "/api/inventory/reason/list?projectId=" + projectID, "json", true, "", 200, ""},
		{"GET", "/admin/pages", "page", false, "", 401, ""},
		{"POST", "/admin/menus/update", "action", false, "", 401, ""},
		{"GET", "/admin", "page", false, "", 401, ""},
		{"GET", "/workbench", "page", false, "", 401, ""},
		{"POST", "/workbench/inspector", "fragment", false, "", 401, ""},
		{"POST", "/workbench/outline", "fragment", false, "", 401, ""},
		{"POST", "/workbench/diagnostics", "fragment", false, "", 401, ""},
		{"POST", "/workbench/history", "fragment", false, "", 401, ""},
		{"POST", "/workbench/settings", "fragment", false, "", 401, ""},
		{"POST", "/workbench/seo-score-panel", "fragment", false, "", 401, ""},
		{"POST", "/workbench/global", "fragment", false, "", 401, ""},
		{"POST", "/workbench/history/restore", "json", false, "", 401, ""},
		{"POST", "/workbench/instance/save", "json", false, "", 401, ""},
		{"POST", "/workbench/navigation/create", "json", false, "", 401, ""},
		{"POST", "/workbench/seo-score", "json", false, "", 401, ""},
		{"GET", "/workbench/preview", "page", false, "", 401, ""},
		{"POST", "/workbench/preview", "page", false, "", 401, ""},
		{"GET", "/workbench/block/preview", "page", false, "", 401, ""},
		{"POST", "/workbench/block/preview", "page", false, "", 401, ""},
		{"GET", "/workbench/template/preview", "page", false, "", 401, ""},
		{"POST", "/workbench/template/preview", "page", false, "", 401, ""},
		{"GET", "/workbench/preview?id=" + page.ID, "document", true, "", 200, "独立草稿正文"},
		{"GET", "/workbench", "page", true, "", 400, "缺少页面 id"},
		{"POST", "/workbench/history", "fragment", true, "pageId=" + page.ID, 200, `data-wb-restore="1"`},
		{"POST", "/admin/menus/update", "action", true, "title=draft", 400, "请求参数错误"},
		{"POST", "/workbench/seo-score", "json", true, "", 400, "草稿文档为空"},
		{"POST", "/workbench/seo-score", "json", true, "draftDocument=%7B%7D", 200, `"Grade"`},
	} {
		t.Run(tc.method+" "+tc.path+" "+http.StatusText(tc.status), func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept", "application/json")
			if tc.protocol == "json" || tc.protocol == "action" {
				req.Header.Set("Accept", "text/html")
			}
			req.Header.Set("HX-Request", "true")
			if tc.loggedIn {
				req.Header.Set("Cookie", session.Cookie)
				req.Header.Set("X-CSRF-Token", session.CSRFToken)
			}
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			body, ct := rec.Body.String(), rec.Header().Get("Content-Type")
			if rec.Code != tc.status || !strings.Contains(body, tc.want) {
				t.Fatalf("期望 %d %q，得到 %d %s", tc.status, tc.want, rec.Code, body)
			}
			if tc.protocol == "json" || tc.protocol == "action" {
				envelope, err := support.ParseStandardResponse(rec)
				if !strings.HasPrefix(ct, "application/json") || err != nil || envelope.Code != rec.Code || envelope.Message == "" {
					t.Fatalf("数据响应不是对应状态的 JSON 信封：%s %s", ct, body)
				}
				if tc.protocol == "action" {
					if rec.Header().Get("X-UI-Action") != "1" {
						t.Fatal("操作回执缺少 X-UI-Action 标记")
					}
					if tc.status == http.StatusBadRequest {
						var details struct{ Fields map[string]string }
						if err := jsonx.Unmarshal(envelope.Data, &details); err != nil || details.Fields["id"] == "" || details.Fields["type"] == "" {
							t.Fatalf("菜单更新缺少字段错误：%s", body)
						}
					}
				}
				return
			}
			if tc.status == 200 && (strings.HasPrefix(tc.path, "/admin/livechat/conversations?") || strings.HasPrefix(tc.path, "/api/livechat/conversations/detail?")) {
				_, detail, ok := strings.Cut(body, chatFragment)
				if !ok || !strings.Contains(detail, `action="/api/livechat/reply"`) {
					t.Fatal("客服详情缺少回复表单")
				}
				for _, start := range strings.Split(detail, "<form ")[1:] {
					form, _, closed := strings.Cut(start, "</form>")
					if !strings.Contains(form, `action="/api/livechat/`) {
						continue
					}
					if !closed || strings.Count(form, `name="csrf_token"`) != 1 || !strings.Contains(form, `name="csrf_token" value="`+session.CSRFToken+`"`) {
						t.Fatal("客服详情每张表单必须且只能有一个当前会话的 CSRF 隐藏域")
					}
				}
			}
			full := tc.protocol != "fragment"
			html := strings.ToLower(body)
			if !strings.HasPrefix(ct, "text/html") || strings.Contains(html, "<!doctype html>") != full ||
				strings.Contains(html, "</html>") != full || strings.Contains(body, `data-ui-error`) != (tc.status >= 400) ||
				(tc.status >= 400 && strings.Contains(html, "<form")) {
				t.Fatalf("响应不符合 %s 协议：%s %s", tc.protocol, ct, body)
			}
		})
	}
}
