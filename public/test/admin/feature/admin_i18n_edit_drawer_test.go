package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/database"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"

	"github.com/gin-gonic/gin"
)

const i18nDrawerUser = int64(99123)

func TestAdminI18nEditDrawerExactPairAndFragment(t *testing.T) {
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: support.NewComponentTestConfig(t), GinMode: gin.TestMode, InitComponents: true,
		RouteRegistrar: func(e *gin.Engine) {
			e.HTMLRender = templates.NewJetHTMLRender("../../../../internal/templates", true)
			e.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })
			pages := e.Group("/admin")
			pages.Use(func(c *gin.Context) {
				c.Set("user_id", i18nDrawerUser)
				c.Set("perm_set", map[string]bool{"i18n:manage": true})

				c.Set("button_set", map[string]bool{"i18n.manage": true})
				c.Next()
			})
			setupI18nTestRoutes(pages, nil, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cerr := cleanup(); cerr != nil {
			t.Error(cerr)
		}
	}()
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ lang, value string }{{"zh-CN", "旧中文"}, {"en-US", "Old English"}} {
		if err := db.Exec("INSERT INTO sys_i18n (item_key, lang, item_value, category, remark, status, http_code, update_time) VALUES (?, ?, ?, ?, ?, 1, 200, NOW())", "drawer.exact.test", row.lang, row.value, "old-cat", "old-note").Error; err != nil {
			t.Fatal(err)
		}
	}
	request := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		recorder, reqErr := support.SendRequest(engine, support.RequestOptions{Method: http.MethodGet, Path: path})
		if reqErr != nil {
			t.Fatalf("请求失败: %v", reqErr)
		}
		return recorder
	}

	if denied := request("/admin/i18n"); denied.Code != http.StatusForbidden {
		t.Fatalf("列表页缺 i18n:view 应 403：%d %s", denied.Code, denied.Body.String())
	}
	getURL := "/admin/i18n/edit?key=drawer.exact.test&lang=en-US"
	if denied := request(getURL); denied.Code != http.StatusForbidden {
		t.Fatalf("抽屉缺写权限点应 403：%d %s", denied.Code, denied.Body.String())
	}
	if _, err := pkgcasbin.GetEnforcer().AddPolicy("99123", "/api/i18n/save", http.MethodPost, "i18n:manage"); err != nil {
		t.Fatal(err)
	}

	found := request(getURL)
	if found.Code != http.StatusOK || found.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("编辑页：%d %v %s", found.Code, found.Header(), found.Body.String())
	}
	body := found.Body.String()
	for _, want := range []string{`id="i18n-form"`, `name="key" value="drawer.exact.test" readonly`, `name="lang" value="en-US" readonly`, `>Old English</textarea>`, `name="category" value="old-cat"`, `name="remark" value="old-note"`, `name="action" value="update"`, `hx-post="/api/i18n/save"`, `</html>`} {
		if !strings.Contains(body, want) {
			t.Fatalf("精确配对表单缺少 %q：%s", want, body)
		}
	}
	if strings.Contains(body, "旧中文") {
		t.Fatalf("不得串到其它语言：%s", body)
	}

	newPage := request("/admin/i18n/new")
	if newPage.Code != http.StatusOK {
		t.Fatalf("新建页：%d %s", newPage.Code, newPage.Body.String())
	}
	if newBody := newPage.Body.String(); !strings.Contains(newBody, `name="action" value="create"`) || !strings.Contains(newBody, `id="i18n-form"`) {
		t.Fatalf("新建页缺少创建表单：%s", newBody)
	}

	for _, tc := range []struct {
		name, path string
		status     int
	}{
		{"缺 lang", "/admin/i18n/edit?key=drawer.exact.test", http.StatusBadRequest},
		{"缺 key", "/admin/i18n/edit?lang=en-US", http.StatusBadRequest},
		{"语言没有词条", "/admin/i18n/edit?key=drawer.exact.test&lang=fr-FR", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := request(tc.path)
			if got.Code != tc.status || got.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %v %s", got.Code, got.Header(), got.Body.String())
			}
		})
	}

	if _, err := pkgcasbin.GetEnforcer().AddPolicy("99123", "/api/i18n/list", http.MethodGet, "i18n:view"); err != nil {
		t.Fatal(err)
	}
	list := request("/admin/i18n?keyword=drawer.exact.test")
	page := list.Body.String()
	if list.Code != http.StatusOK {
		t.Fatalf("列表页：%d %s", list.Code, page)
	}
	for _, want := range []string{
		// 按 key 聚合视图：一行一个 key，语言列并排；编辑页默认进入首个语言。
		`href="/admin/i18n/edit?key=drawer.exact.test&amp;lang=zh-CN"`,
		`href="/admin/i18n/new"`, `hx-post="/api/i18n/save"`, `data-write="bulk"`, `name="action" value="bulkDelete"`, `data-write-reload`,

		"data-write-status", `id="i18n-write-result"`,
		// 行内保存单条译文 + 缺译 / 仅看已改两个筛选维度。
		`name="action" value="update"`, `name="missing"`, `name="customized"`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("列表页缺少 %q：%s", want, page)
		}
	}
	// data-requires-js 是现行标准：标记「需要 JS 才能用的提交按钮」，不是旧执行器属性。
	for _, unwanted := range []string{`action="/admin/i18n/`, `hx-post="/admin/i18n/`, "tpl-i18n-edit", "data-bind", "data-drawer-url", "data-write-url"} {
		if strings.Contains(page, unwanted) {
			t.Fatalf("列表页不应出现 %q：%s", unwanted, page)
		}
	}

}
