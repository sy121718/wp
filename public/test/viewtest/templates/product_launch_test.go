package templates

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/i18n"
	"go_wp/public/lang"
)

func TestProductLaunch(t *testing.T) {
	set := groupDSet(t)
	data := productEditPageData()
	data["CurrentUser"] = map[string]any{"ID": "u1", "Username": "editor"}
	data["NavItemsJSON"] = `[{"zh":"商品管理","en":"Products","path":"/admin/products"}]`
	data["Sites"] = []map[string]any{{"ID": "s1", "Code": "S1", "Name": "示例站"}}
	data["TargetSites"] = map[string]bool{"s1": true}
	data["L10n"] = map[string]any{"Localized": false}
	steps := []map[string]string{}
	for _, key := range []string{"basic", "images", "price", "stock", "seo", "language", "targets", "preview", "status", "publication"} {
		state := "ready"
		switch key {
		case "seo":
			state = "missing"
		case "language":
			state = "optional"
		case "preview":
			state = "review"
		case "publication":
			state = "unknown"
		}
		steps = append(steps, map[string]string{"Key": key, "State": state})
	}
	data["Launch"] = map[string]any{"Next": "seo", "Steps": steps, "EnabledVariants": 1, "PricedVariants": 1, "InStockVariants": 1, "UnconfiguredVariants": 0, "LanguageCount": 1, "TargetCount": 1, "ActiveTargetCount": 1, "ImageCount": 1}
	scope := groupDRenderScope()
	page := func(name string, vars map[string]any, fixture string) string {
		t.Helper()
		out, err := render(t, set, "admin/product/"+name, vars, scope)
		if err != nil {
			t.Fatalf("%s 渲染失败 %v", name, err)
		}
		if dir := os.Getenv("GOWP_PRODUCT_LAUNCH_FIXTURE"); dir != "" && fixture != "" {
			if err := os.WriteFile(filepath.Join(dir, fixture+".html"), []byte(out), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	page("products", data, "products")
	page("components/product_created", map[string]any{"ID": "p1", "ProjectID": "pr1", "Name": "商品一", "canAccess": data["canAccess"]}, "product-created")
	panel := func(out string) string {
		t.Helper()
		_, body, found := strings.Cut(out, "<template data-launch-panel")
		if !found {
			t.Fatal("未输出商品向导面板")
		}
		body, _, _ = strings.Cut(body, "</template>")
		if strings.Contains(body, "<form") || strings.Contains(body, `type="submit"`) {
			t.Fatal("向导不得自行提交")
		}
		return body
	}
	for _, tc := range []struct{ status, hint, file string }{
		{"published", "新建后立即上架", "new"}, {"draft", "新建后保存为草稿", ""}, {"unknown", "可能立即上架", ""},
	} {
		data["DefaultProductStatus"] = tc.status
		out := page("products_new", data, tc.file)
		if !strings.Contains(panel(out), tc.hint) || !strings.Contains(out, `data-next="basic"`) {
			t.Errorf("新建商品缺少 %s 提示", tc.status)
		}
	}
	edit := page("product_edit", data, "edit")
	body := panel(edit)
	if !strings.Contains(edit, `data-next="seo"`) || strings.Count(body, "data-launch-step=") != len(steps) {
		t.Error("向导未使用服务交付的步骤或下一项")
	}
	if !strings.Contains(body, `data-launch-check`) || !strings.Contains(body, `data-read-target="#launch-publication"`) || !strings.Contains(body, `/admin/products/launch-publication?`) {
		t.Fatal("授权商品向导缺少按需核验入口")
	}
	results := map[string]any{"OnSale": false, "Scope": "", "Rows": []map[string]string{
		{"SiteName": "北区", "SiteCode": "N", "Lang": "zh-CN", "State": "active", "Path": "/cn/tea"},
		{"SiteName": "北区", "SiteCode": "N", "Lang": "en-US", "State": "guarded", "Path": "/en/tea"},
		{"SiteName": "西区", "SiteCode": "W", "Lang": "", "State": "inactive", "Path": ""},
	}, "t": scope.Translate}
	resultHTML := page("components/product_launch_publication", results, "publication")
	for _, want := range []string{"商品尚未上架", "详情页已生效", "/cn/tea", "访问受限", "站点未启用"} {
		if !strings.Contains(resultHTML, want) {
			t.Errorf("核验片段缺少 %q，得到 %s", want, resultHTML)
		}
	}
	links := []string{"/admin/products/preview-frame?", "/admin/products/template?", "/admin/translations/edit?", "/admin/products/publish-records?", "/admin/products/seo?"}
	for _, link := range links {
		if !strings.Contains(body, link) {
			t.Errorf("缺少授权入口 %q", link)
		}
	}
	if !strings.Contains(body, "productId=p1") || !strings.Contains(body, "已选择 1 个站点") || strings.Count(body, `target="_blank"`) != len(links) {
		t.Errorf("向导缺少已保存事实或独立打开的授权链接 %s", body)
	}
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	scope = groupDRenderScopeFor("en-US")
	scope.Translate = func(key, fallback string) string {
		if entry, ok := seed.Lookup("en-US", key); ok {
			return entry.Value
		}
		if strings.HasPrefix(key, "pLaunch") {
			t.Errorf("缺少英文词条 %s", key)
		}
		return fallback
	}
	scope.TranslateNamed = func(key, fallback string, args map[string]any) string {
		params := map[string]string{}
		for k, v := range args {
			params[k] = fmt.Sprint(v)
		}
		return i18n.FillTranslate(scope.Translate, key, fallback, params)
	}
	data["t"] = scope.Translate
	if out := panel(page("product_edit", data, "")); !strings.Contains(out, "Preview saved product") || !strings.Contains(out, "1 of 1 selected sites") {
		t.Errorf("英文向导未使用真实词库或保留统计参数 %s", out)
	}
	scope = groupDRenderScope()
	data["t"] = scope.Translate
	data["canAccess"] = func(path string, method ...string) bool {
		return path == "/api/ai/chat" || path == "/api/product/update"
	}
	restricted := page("product_edit", data, "")
	if strings.Contains(restricted, "data-launch-check") || strings.Contains(restricted, "launch-publication") {
		t.Error("无发布记录权限不应显示站点核验入口")
	}
	for _, link := range links {
		if strings.Contains(restricted, link) {
			t.Errorf("出现越权入口 %q", link)
		}
	}
	data["canAccess"] = func(path string, method ...string) bool {
		return path == "/api/ai/chat" || path == "/api/product/create"
	}
	if out := page("products_new", data, ""); strings.Contains(out, "data-product-created-link") || strings.Contains(out, "创建成功后可在编辑页继续检查") {
		t.Fatal("没有编辑权限时，不得声明后续跳转或承诺编辑页接续")
	}
	data["canAccess"] = func(path string, method ...string) bool { return path != "/api/ai/chat" }
	for _, name := range []string{"products_new", "product_edit"} {
		if out := page(name, data, ""); strings.Contains(out, "data-product-launch") || strings.Contains(out, "product-launch.css") {
			t.Errorf("%s 未授权仍加载向导", name)
		}
	}
}
