package projecthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

const siteSettingsScriptsTemplateDir = "../../../../templates"

const siteSettingsScriptsSample = "<script async src=\"https://cdn.example.com/tag.js\"></script>"

// 站点设置页经应用渲染器渲染：公共 UI partial（sidebar 等）在 pkg/view/ui 一侧，
// 裸 OSFileSystemLoader 只挂应用目录，会漏掉它们 —— 测出来的失败与页面本身无关。
func renderSiteSettings(t *testing.T, data map[string]any) string {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(siteSettingsScriptsTemplateDir, true))
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Group("").Page().GET("/admin/settings", func(c *web.Ctx) (web.Result, error) {
		return c.View("admin/project/settings.html", data), nil
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("站点设置页渲染失败（状态 %d）：%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func siteSettingsScriptsData() map[string]any {
	return map[string]any{
		"lang": "zh-CN", "title": "站点设置", "menu": "settings", "csrf_token": "tok",

		"t": func(_, fallback string) string { return fallback },

		"Projects":                  []map[string]any{{"ID": "p1", "Name": "站点"}},
		"Selected":                  "p1",
		"Name":                      "站点",
		"SiteName":                  "站点显示名",
		"SiteDesc":                  "",
		"ContactEmail":              "",
		"GA4MeasurementID":          "",
		"SearchConsoleVerification": "",
		"IndexNowKey":               "",
		"NotFoundHTML":              "",
		"URLPatterns":               []map[string]any{},

		"ShippingBaseFeeYuan":       "",
		"ShippingFreeThresholdYuan": "",
		"Locales":                   []map[string]any{},
		"LocaleSaved":               false,
		"LangURLOffWarning":         false,
		"LangURLMode":               "off",
		"canAccess": func(path string, methods ...string) bool {
			base, _, _ := strings.Cut(path, "?")
			return base == "/admin/settings/scripts/save" && len(methods) == 1 && methods[0] == "POST"
		},
	}
}

func TestSiteSettingsTemplateRendersSiteScriptsFields(t *testing.T) {
	data := siteSettingsScriptsData()
	data["HeadScripts"] = ""
	data["BodyScripts"] = ""
	out := renderSiteSettings(t, data)

	if !strings.Contains(out, "</html>") {
		t.Fatalf("站点设置页未完整渲染（缺 </html>）:\n%s", out)
	}
	for _, want := range []string{
		`name="headScripts"`,
		`id="set-head-scripts"`,
		`maxlength="16384"`,
		`name="bodyScripts"`,
		`id="set-body-scripts"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("渲染结果缺少 %q —— 表单里没有这个输入项，保存时该字段永远是空", want)
		}
	}
}

func TestSiteSettingsTemplateRendersSiteScriptsEcho(t *testing.T) {
	evil := "</textarea><p>ESCAPED-MARK</p>"
	data := siteSettingsScriptsData()
	data["HeadScripts"] = siteSettingsScriptsSample
	data["BodyScripts"] = evil
	out := renderSiteSettings(t, data)

	if !strings.Contains(out, "cdn.example.com/tag.js") {
		t.Errorf("已配置的 Head 代码未回显到表单")
	}
	if strings.Contains(out, "ESCAPED-MARK</p>") {
		t.Errorf("textarea 内容被原样输出（Jet 转义失效）：`</textarea>` 会提前闭合输入框")
	}
	if !strings.Contains(out, "&lt;p&gt;ESCAPED-MARK&lt;/p&gt;") {
		t.Errorf("textarea 内容未以转义形式回显（用户会看不到自己填的内容）")
	}
}

func TestSiteSettingsWriteFailuresStayInSubmittingForm(t *testing.T) {
	data := siteSettingsScriptsData()
	data["canAccess"] = func(string, ...string) bool { return true }
	out := renderSiteSettings(t, data)
	for _, path := range []string{"/admin/settings/scripts/save", "/admin/settings/locales/save"} {
		_, tail, found := strings.Cut(out, path)
		form, _, closed := strings.Cut(tail, "</form>")
		if !found || !closed || !strings.Contains(form, "data-write-result") || !strings.Contains(form, "data-write-status") {
			t.Errorf("%s 缺少表单自己的失败承载区域", path)
		}
	}
}

func TestSiteSettingsTemplateRendersWithoutSiteScriptsKeys(t *testing.T) {
	out := renderSiteSettings(t, siteSettingsScriptsData())
	if !strings.Contains(out, "</html>") {
		t.Fatalf("缺可选键时站点设置页渲染失败（可选键必须用 isset 包裹）:\n%s", out)
	}
	if !strings.Contains(out, `name="headScripts"`) {
		t.Errorf("缺键时表单应渲染成空输入框，实际整块缺失")
	}
}

func TestSiteSettingsTemplateHidesScriptsFormWithoutPermission(t *testing.T) {
	data := siteSettingsScriptsData()
	data["canAccess"] = func(string, ...string) bool { return false }
	out := renderSiteSettings(t, data)
	if strings.Contains(out, `name="headScripts"`) || strings.Contains(out, `name="bodyScripts"`) {
		t.Fatalf("无 project:script_update 权限时不应渲染脚本写表单")
	}
	if !strings.Contains(out, "</html>") {
		t.Fatalf("隐藏脚本表单后页面应完整渲染")
	}
}

func TestSettingsIndependentWriteScopes(t *testing.T) {
	data := siteSettingsScriptsData()
	out := renderSiteSettings(t, data)
	if !strings.Contains(out, "/admin/settings/scripts/save") || strings.Contains(out, "/admin/settings/locales/save") || strings.Contains(out, "/admin/settings/save") || !strings.Contains(out, "<fieldset disabled") {
		t.Fatal("脚本写权限不应开放工程或语言编辑")
	}
}
