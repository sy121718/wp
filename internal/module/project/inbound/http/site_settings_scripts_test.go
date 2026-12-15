package projecthttp

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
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
	engine.Group("").Page().GET("/admin/settings", func(c *web.Ctx) {
		pageview.RenderPage(c, SiteSettingsPageTemplate, data)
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
		"LocaleError":               "",
		"LocaleSaved":               false,
		"LangURLOffWarning":         false,
		"LangURLMode":               "off",
		"CanEditScripts":            true,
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

func TestSiteSettingsTemplateRendersScriptsErrorSlot(t *testing.T) {
	data := siteSettingsScriptsData()
	data["HeadScripts"] = siteSettingsScriptsSample
	data["BodyScripts"] = ""
	data["HeadScriptsError"] = "cfgBadHeadCode"
	out := renderSiteSettings(t, data)

	if !strings.Contains(out, "badge-warning") {
		t.Errorf("校验失败没有渲染出提示条")
	}

	if strings.Contains(out, "cfgBadHeadCode") {
		t.Errorf("页面上出现了裸 i18n key（兜底链失效）")
	}
	if !strings.Contains(out, "结构性标签") {
		t.Errorf("提示文案未渲染（应显示调用点的中文兜底）")
	}
	if !strings.Contains(out, "cdn.example.com/tag.js") {
		t.Errorf("失败回渲染丢了用户输入 —— 他刚贴进去的脚本没了")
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

func TestMergeSiteScripts(t *testing.T) {
	raw := json.RawMessage(`{"siteName":"旧站名","indexNowKey":"keep-me","unknownKey":"别家模块写的"}`)
	got, err := mergeSiteScripts(raw, siteSettingsScriptsSample, "")
	if err != nil {
		t.Fatalf("mergeSiteScripts: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(got, &obj); err != nil {
		t.Fatalf("合并结果不是 JSON 对象: %v", err)
	}
	var head string
	if err := json.Unmarshal(obj["headScripts"], &head); err != nil {
		t.Fatalf("headScripts 未写入: %v", err)
	}
	if head != siteSettingsScriptsSample {
		t.Errorf("headScripts 存的值被改写: %q", head)
	}
	if _, ok := obj["bodyScripts"]; ok {
		t.Errorf("空的 Body 代码应当删除该键（清空 = 停止注入），实际留下了空值")
	}
	if _, ok := obj["unknownKey"]; !ok {
		t.Errorf("本页不认识的键被整份覆盖删掉了 —— 那种丢失在页面上看不出来")
	}
	if _, ok := obj["indexNowKey"]; !ok {
		t.Errorf("本页管的其它键被误删")
	}
}

func TestMergeSiteSettingsLeavesSiteScriptsUntouched(t *testing.T) {
	raw := json.RawMessage(`{"headScripts":"<script>h</script>","bodyScripts":"<script>b</script>","siteName":"旧站名"}`)
	got, err := mergeSiteSettings(raw, projectcontract.SiteSettings{SiteName: "新站名"})
	if err != nil {
		t.Fatalf("mergeSiteSettings: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(got, &obj); err != nil {
		t.Fatalf("合并结果不是 JSON 对象: %v", err)
	}
	var head, body string
	if err := json.Unmarshal(obj["headScripts"], &head); err != nil || head != "<script>h</script>" {
		t.Errorf("主设置保存不应改动 headScripts: %s (%v)", obj["headScripts"], err)
	}
	if err := json.Unmarshal(obj["bodyScripts"], &body); err != nil || body != "<script>b</script>" {
		t.Errorf("主设置保存不应改动 bodyScripts: %s (%v)", obj["bodyScripts"], err)
	}
}

func TestSiteSettingsTemplateHidesScriptsFormWithoutPermission(t *testing.T) {
	data := siteSettingsScriptsData()
	data["CanEditScripts"] = false
	out := renderSiteSettings(t, data)
	if strings.Contains(out, `name="headScripts"`) || strings.Contains(out, `name="bodyScripts"`) {
		t.Fatalf("无 project:script_update 权限时不应渲染脚本写表单")
	}
	if !strings.Contains(out, "</html>") {
		t.Fatalf("隐藏脚本表单后页面应完整渲染")
	}
}
