package templates

import (
	"bytes"
	jetpkg "go_wp/pkg/view/jet"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/i18n"
)

func memSet(t *testing.T, files map[string]string) *jet.Set {
	t.Helper()
	l := jet.NewInMemLoader()
	for name, src := range files {
		l.Set(name, src)
	}
	return jet.NewSet(l, jet.WithTemplateNameExtensions([]string{"", ".html"}))
}

func resolveAdminTemplateName(t *testing.T, name string) string {
	t.Helper()
	const p = "admin/"
	if !strings.HasPrefix(name, p) {
		return name
	}
	rel := strings.TrimPrefix(name, p)
	base := filepath.Base(rel)
	if !strings.HasSuffix(base, ".html") {
		base += ".html"
	}

	if strings.Contains(rel, "/") {
		if _, err := os.Stat(filepath.Join("admin", filepath.FromSlash(rel))); err == nil {
			return name
		}
	}
	for _, f := range adminTemplateFiles(t) {
		if filepath.Base(f) == base {
			return p + filepath.ToSlash(f[len("admin/"):])
		}
	}
	return name
}

func render(t *testing.T, set *jet.Set, name string, data any, scopes ...RenderScope) (string, error) {
	t.Helper()
	name = resolveAdminTemplateName(t, name)
	tmpl, err := set.GetTemplate(name)
	if err != nil {
		return "", err
	}
	// 生产装配始终带请求级取词作用域；测试默认按同一路径注入 t/tf/tn，
	// 避免模板用执行期 t 后还要每个用例手抄一份 VarMap。
	scope := groupDRenderScope()
	if len(scopes) > 0 {
		scope = scopes[0]
	} else {
		scope = groupDRenderScopeFor(dataLanguage(data))
		// 旧用例把翻译闭包放在 data 的 t/tf/tn 上；模板改用执行期变量后，
		// 测试仍可显式注入自定义词表，但走生产同一条 VarMap 通道。
		if fn, ok := dataField(data, "t").(func(string, string) string); ok {
			scope.Translate = fn
		}
		if fn, ok := dataField(data, "tf").(func(string, string, []string) string); ok {
			scope.TranslateArgs = fn
		}
		if fn, ok := dataField(data, "tn").(func(string, string, map[string]any) string); ok {
			scope.TranslateNamed = fn
		}
	}
	vars := scope.VarMap()
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, vars, data)
	return buf.String(), err
}

// dataField 从页面 data map 里取一个键；data 可能是 map[string]any 或 gin.H。
func dataField(data any, key string) any {
	rv := reflect.ValueOf(data)
	if rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
		return nil
	}
	v := rv.MapIndex(reflect.ValueOf(key))
	if !v.IsValid() {
		return nil
	}
	return v.Interface()
}

// dataLanguage 从页面 data 里取请求语言；测试不传 scope 时按它选默认取词闭包。
func dataLanguage(data any) string {
	for _, key := range []string{"lang", "Lang"} {
		if lang, ok := dataField(data, key).(string); ok && lang != "" {
			return lang
		}
	}
	return "zh-CN"
}

func TestTranslateFuncFallbackChain(t *testing.T) {

	tf := TranslateFunc("en-US")
	if got := tf("shell.brand", "管理后台"); got != "管理后台" {
		t.Fatalf("缺 key 应回退原文，实际 %q", got)
	}

	if got := tf("shell.unknown.key", ""); got != "shell.unknown.key" {
		t.Fatalf("fallback 为空应返回 key 本身，实际 %q", got)
	}

	if got := tf("", "原文"); got != "原文" {
		t.Fatalf("空 key 应返回 fallback，实际 %q", got)
	}

	if got := TranslateFunc("")("shell.brand", "管理后台"); got != "管理后台" {
		t.Fatalf("空 lang 应回退原文，实际 %q", got)
	}
}

func TestLanguageOptions(t *testing.T) {
	opts := LanguageOptions("en-US")
	if len(opts) != 2 || opts[0].Code != "zh-CN" || opts[1].Code != "en-US" {
		t.Fatalf("选项应固定为 zh-CN/en-US，实际 %+v", opts)
	}
	if opts[0].Active || !opts[1].Active {
		t.Fatalf("当前语言应为 en-US，实际 %+v", opts)
	}

	opts = LanguageOptions("ja-JP")
	if !opts[0].Active || opts[1].Active {
		t.Fatalf("未匹配语言应选中第一项，实际 %+v", opts)
	}
}

func TestJetTranslateFuncPath(t *testing.T) {
	set := memSet(t, map[string]string{
		"root.html": "{{import \"blk.html\"}}ROOT[{{ .[\"t\"](\"k\", \"兜底\") }}]" +
			"{{include \"inc.html\"}}{{yield blk(nodes=.Nodes, depth=0)}}",
		"inc.html": "INC[{{ .[\"t\"](\"k\", \"兜底\") }}]",
		"blk.html": "{{block blk(nodes, depth)}}BLK[{{ .[\"t\"](\"k\", \"兜底\") }}][len={{len(nodes)}}]{{end}}",
	})
	data := map[string]any{
		"t":     func(key, fallback string) string { return "T(" + fallback + ")" },
		"Nodes": []map[string]any{{"Title": "n1"}},
	}
	out, err := render(t, set, "root.html", data)
	if err != nil {
		t.Fatalf("函数值路径应渲染成功，实际 %v", err)
	}
	want := "ROOT[T(兜底)]INC[T(兜底)]BLK[T(兜底)][len=1]"
	if out != want {
		t.Fatalf("函数值路径输出 = %q，want %q", out, want)
	}

	out, err = render(t, set, "root.html", map[string]any{"Nodes": []map[string]any{}})
	if err != nil {
		t.Fatalf("缺 t 时不应报错，实际 %v", err)
	}
	if strings.Contains(out, "T(") {
		t.Fatalf("缺 t 时不应有翻译输出，实际 %q", out)
	}
}

func TestJetPreTranslatedMapIsFragile(t *testing.T) {
	set := memSet(t, map[string]string{
		"b.html": "B[{{ .[\"i18n\"][\"k\"] }}][{{ .[\"i18n\"][\"missing\"] }}]",
	})
	out, err := render(t, set, "b.html", map[string]any{"i18n": map[string]string{"k": "已翻译"}})
	if err != nil {
		t.Fatalf("map 路径渲染不应报错，实际 %v", err)
	}

	if out != "B[已翻译][]" {
		t.Fatalf("预翻译 map 缺 key 应为空串，实际 %q", out)
	}

	_, err = render(t, set, "b.html", map[string]any{})
	if err == nil {
		t.Fatal("i18n map 整体缺失时应为运行时错误（这是放弃该路径的原因）")
	}
	if !strings.Contains(err.Error(), "invalid reflect.Value") {
		t.Fatalf("预期 invalid reflect.Value 运行时错误，实际 %v", err)
	}
}

func TestJetSetGlobalIsProcessShared(t *testing.T) {
	set := memSet(t, map[string]string{
		"c.html":   "C[{{ t(\"k\", \"兜底\") }}]",
		"ctx.html": "{{ ctx() }}",
	})

	set.AddGlobal("t", func(key, fallback string) string { return "zh-CN" })
	out, err := render(t, set, "c.html", map[string]any{}, RenderScope{})
	if err != nil {
		t.Fatalf("AddGlobal 渲染不应报错，实际 %v", err)
	}
	if out != "C[zh-CN]" {
		t.Fatalf("AddGlobal 输出 = %q，want C[zh-CN]", out)
	}

	set.AddGlobal("t", func(key, fallback string) string { return "en-US" })
	out, err = render(t, set, "c.html", map[string]any{}, RenderScope{})
	if err != nil {
		t.Fatalf("AddGlobal 渲染不应报错，实际 %v", err)
	}
	if out != "C[en-US]" {
		t.Fatalf("AddGlobal 共享状态应被改写，实际 %q", out)
	}
	if _, found := set.LookupGlobal("t"); !found {
		t.Fatal("AddGlobal 写入的是 Set 全局表（进程级共享）")
	}

	var seen any
	set.AddGlobal("ctx", jet.Func(func(a jet.Arguments) reflect.Value {
		seen = a.Runtime().Context().Interface()
		return reflect.ValueOf("")
	}))
	if _, err := render(t, set, "ctx.html", map[string]any{"lang": "zh-CN"}, RenderScope{}); err != nil {
		t.Fatalf("Runtime.Context 探针不应报错，实际 %v", err)
	}
	if m, ok := seen.(map[string]any); !ok || m["lang"] != "zh-CN" {
		t.Fatalf("Runtime.Context 指向渲染数据，实际 %#v", seen)
	}
}

func TestAdminShellTemplatesRender(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))

	base := map[string]any{
		"lang":          "en-US",
		"langs":         LanguageOptions("en-US"),
		"title":         "页面管理",
		"captcha_image": "data:image/png;base64,AAA",
	}

	fallbackData := map[string]any{}
	for k, v := range base {
		fallbackData[k] = v
	}
	fallbackData["t"] = TranslateFunc("en-US")

	loginOut, err := render(t, set, "admin/login", fallbackData)
	if err != nil {
		t.Fatalf("登录页渲染失败: %v", err)
	}

	for _, want := range []string{"用户名", "密码", "登 录", "href=\"/admin/login?lang=zh-CN\""} {
		if !strings.Contains(loginOut, want) {
			t.Fatalf("登录页兜底渲染缺少 %q", want)
		}
	}

	layoutOut, err := render(t, set, "admin/layout", fallbackData)
	if err != nil {
		t.Fatalf("布局渲染失败: %v", err)
	}
	for _, want := range []string{"切换主题", "关闭", "管理后台", "lang=\"en-US\""} {
		if !strings.Contains(layoutOut, want) {
			t.Fatalf("布局兜底渲染缺少 %q", want)
		}
	}

	enData := map[string]any{}
	for k, v := range base {
		enData[k] = v
	}
	en := map[string]string{
		"shell.brand":                 "Admin Console",
		"shell.action.toggle_theme":   "Toggle theme",
		"shell.action.close":          "Close",
		"shell.login.title":           "Sign in",
		"shell.login.username":        "Username",
		"shell.login.password":        "Password",
		"shell.login.captcha":         "Captcha",
		"shell.login.submit":          "Sign in",
		"shell.login.captcha_refresh": "Click to refresh",
	}
	enData["t"] = func(key, fallback string) string {
		if v, ok := en[key]; ok {
			return v
		}
		return fallback
	}

	loginEN, err := render(t, set, "admin/login", enData)
	if err != nil {
		t.Fatalf("登录页英文渲染失败: %v", err)
	}
	for _, want := range []string{"Username", "Password", "Captcha", "Admin Console", "Click to refresh"} {
		if !strings.Contains(loginEN, want) {
			t.Fatalf("登录页英文渲染缺少 %q", want)
		}
	}
	if strings.Contains(loginEN, "用户名") {
		t.Fatal("注入英文翻译后不应再出现中文原文")
	}

	layoutEN, err := render(t, set, "admin/layout", enData)
	if err != nil {
		t.Fatalf("布局英文渲染失败: %v", err)
	}
	for _, want := range []string{"Toggle theme", "Close", "Admin Console"} {
		if !strings.Contains(layoutEN, want) {
			t.Fatalf("布局英文渲染缺少 %q", want)
		}
	}
}

type testNavNode struct {
	Title    string
	Path     string
	Children []testNavNode
	Active   bool
	Open     bool
}

func TestShellSidebarPartialsRender(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	injectGlobals(set)

	items := []jetpkg.NavItem{{
		ID:    1,
		Title: "内容",
		Icon:  "file-text",
		Children: []jetpkg.NavItem{{
			Title: "页面管理", Path: "/admin/pages",
			Children: []jetpkg.NavItem{{Title: "回收站", Path: "/admin/pages?trash=1"}},
		}},
	}}
	base := map[string]any{
		"NavItems":       items,
		"NavCurrentPath": "/admin/pages",
		"HasSubnav":      true,
		"SidebarPinned":  true,
		"lang":           "en-US",
	}

	zhData := map[string]any{}
	for k, v := range base {
		zhData[k] = v
	}
	zhData["t"] = TranslateFunc("zh-CN")
	zh, err := render(t, set, "admin/partials/sidebar", zhData)
	if err != nil {
		t.Fatalf("侧栏渲染失败: %v", err)
	}
	for _, want := range []string{
		"固定后导航不再自动收起", "已固定", "导航后保持展开",
		"展开 / 收起子菜单",
		"data-label-pinned=\"已固定\"", "data-hint-unpinned=\"点击菜单后收起\"",
	} {
		if !strings.Contains(zh, want) {
			t.Fatalf("侧栏中文渲染缺少 %q", want)
		}
	}

	en := map[string]string{
		"shell.sidebar.pin_title":     "Keep the sidebar open after navigating",
		"shell.sidebar.pinned":        "Pinned",
		"shell.sidebar.pin":           "Pin sidebar",
		"shell.sidebar.pinned_hint":   "Stays open after navigating",
		"shell.sidebar.unpinned_hint": "Collapses after clicking a menu",
		"shell.nav.toggle_children":   "Expand / collapse submenu",
	}
	enData := map[string]any{}
	for k, v := range base {
		enData[k] = v
	}
	enData["t"] = func(key, fallback string) string {
		if v, ok := en[key]; ok {
			return v
		}
		return fallback
	}
	out, err := render(t, set, "admin/partials/sidebar", enData)
	if err != nil {
		t.Fatalf("侧栏英文渲染失败: %v", err)
	}
	for _, want := range []string{"Pinned", "Stays open after navigating", "Expand / collapse submenu"} {
		if !strings.Contains(out, want) {
			t.Fatalf("侧栏英文渲染缺少 %q", want)
		}
	}
	if strings.Contains(out, "已固定") || strings.Contains(out, "展开 / 收起子菜单") {
		t.Fatal("注入英文翻译后不应再出现中文原文")
	}
}

type translationLangOption struct {
	Code   string
	Label  string
	Active bool
}

type articleTranslationRow struct {
	Context       string
	Field         string
	FieldKey      string
	FieldFallback string
	Source        string
	SourceHash    string
	Target        string
	Engine        string
	Translated    bool
	Rich          bool
}

type articleTranslationGroup struct {
	Key        string
	EntityType string
	EntityID   string
	Title      string
	Subtitle   string
	Rows       []articleTranslationRow
}

func TestI18nEntriesPageRenders(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	injectGlobals(set)
	page, err := set.GetTemplate("admin/system/i18n.html")
	if err != nil {
		t.Fatal(err)
	}
	renderPage := func(data any) (string, error) {
		var out bytes.Buffer
		err := page.Execute(&out, (RenderScope{Lang: "zh-CN", Translate: TranslateFunc("zh-CN")}).VarMap(), data)
		return out.String(), err
	}
	base := map[string]any{
		"lang": "zh-CN", "langs": LanguageOptions("zh-CN"), "title": "文案词条",
		"t": TranslateFunc("zh-CN"), "csrf_token": "tok",
		"Buttons": map[string]bool{"i18n.manage": true},
		"Keyword": "", "LangFilter": "", "CatFilter": "",
		"Entries": []i18n.Entry{{
			Key: "site.component.gallery.prev", Lang: "en-US", Value: "Previous",
			Category: "ui", UpdateTime: "2026-09-14 10:00",
		}},
		"Categories": []string{"ui", "shell"},
	}
	out, err := renderPage(base)
	if err != nil {
		t.Fatalf("词条页渲染失败: %v", err)
	}

	for _, want := range []string{
		"文案词条", "page-head", "help-pop",
		"filter-bar", "table-scroll", "data-table",
		"site.component.gallery.prev", "Previous",
		`hx-post="/api/i18n/save"`, `data-write="bulk"`,
		"data-write-reload", "data-write-status", "data-write-result", `name="action" value="bulkDelete"`,
		`name="action" value="delete"`, `name="action" value="create"`,
		`data-drawer-open="#tpl-i18n-create"`, "tpl-i18n-create",
		`hx-get="/admin/i18n/edit?key=site.component.gallery.prev&amp;lang=en-US"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("词条页缺少 %q（模板可能中途中断）", want)
		}
	}

	for _, unwanted := range []string{`action="/admin/i18n/`, `hx-post="/admin/i18n/`, `name="csrf_token"`, "I18nEditURLs", "data-write-url", "data-bind", "tpl-i18n-edit", "data-drawer-url"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("词条页不应再出现 %q —— 写动作应使用标准表单与 HTML 片段", unwanted)
		}
	}

	empty := map[string]any{}
	for k, v := range base {
		empty[k] = v
	}
	empty["Entries"] = []i18n.Entry{}
	empty["Categories"] = []string{}
	out, err = renderPage(empty)
	if err != nil {
		t.Fatalf("空列表渲染失败: %v", err)
	}
	for _, want := range []string{"empty-state", "tpl-i18n-create"} {
		if !strings.Contains(out, want) {
			t.Fatalf("空列表缺少 %q", want)
		}
	}

	readonly := map[string]any{}
	for k, v := range base {
		readonly[k] = v
	}
	readonly["Buttons"] = map[string]bool{}
	out, err = renderPage(readonly)
	if err != nil {
		t.Fatalf("无管理权限渲染失败: %v", err)
	}
	if strings.Contains(out, "data-drawer-open") {
		t.Fatalf("无 i18n:manage 权限时不应出现编辑 / 新建抽屉入口")
	}
	if !strings.Contains(out, "filter-bar") || !strings.Contains(out, "site.component.gallery.prev") {
		t.Fatalf("无管理权限时列表与筛选仍应渲染")
	}
}

type navigationTranslationRow struct {
	Context    string
	NodeID     string
	Kind       string
	Path       string
	Source     string
	SourceHash string
	Target     string
	Translated bool
}

type navigationTranslationFact struct {
	Key      string
	Fallback string
}

type navigationTranslationGroup struct {
	Kind       string
	Title      string
	Rows       []navigationTranslationRow
	LoadFailed bool
	LoadError  navigationTranslationFact
}

func TestArticleTranslationsPageRenders(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	// T9 起分页片段由调用点显式传 paginationProps(...)，与生产一致地注册显示/构造全局。
	injectGlobals(set)
	data := map[string]any{
		"lang": "en-US", "Langs": []translationLangOption{{Code: "en-US", Label: "en-US", Active: true}},
		"title": "文章翻译", "menu": "article-translations", "t": TranslateFunc("en-US"),
		"csrf_token": "tok", "Lang": "en-US", "Saved": true, "SavedNote": "已保存 1 条译文（下次构建生效）。",
		"Errors": []string{}, "RowCount": 2, "Done": 1, "Total": 1,
		"Groups": []articleTranslationGroup{{
			Key: "a-1", EntityType: "article", EntityID: "a-1", Title: "标题", Subtitle: "slug",
			Rows: []articleTranslationRow{
				{Context: "article.title", Field: "title", FieldKey: "admin.article.translations.field.title", FieldFallback: "标题", Source: "中文标题", SourceHash: "h1", Target: "English", Translated: true},
				{Context: "article.body", Field: "body", FieldKey: "admin.article.translations.field.body", FieldFallback: "正文", Source: "<p>正文</p>", SourceHash: "h2", Rich: true},
			},
		}},
	}
	// T9：分页片段用执行期 t（请求级 VarMap），这个独立渲染用例按生产装配补取词作用域。
	out, err := render(t, set, "admin/content/article_translations", data, groupDRenderScope())
	if err != nil {
		t.Fatalf("文章翻译页渲染失败: %v", err)
	}
	for _, want := range []string{"保存译文", "rowContext", "rowHash", "rowTarget", "<textarea"} {
		if !strings.Contains(out, want) {
			t.Fatalf("文章翻译页缺少 %q（模板可能中途中断或语法写错）", want)
		}
	}
	if strings.Contains(out, "{{/") {
		t.Fatal("输出里残留模板语法字面量（Jet 的 if 结束是 end 而不是 /if）")
	}
}

func TestNavigationTranslationsPageRenders(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	data := map[string]any{
		"title": "导航译文", "menu": "navigation-translations", "t": TranslateFunc("en-US"),
		"csrf_token": "tok", "Lang": "en-US", "ProjectID": "p-1",
		"Langs": []translationLangOption{{Code: "en-US", Label: "en-US", Active: true}},
		"Saved": true, "SavedNote": "已保存 1 条译文；已标记受影响页面待重建（下次构建生效）。",
		"Errors": []string{}, "RowCount": 1, "Done": 0,

		"SuccessURL": "/admin/navigations/translations?lang=en-US&project=p1",
		"Groups": []navigationTranslationGroup{
			{Kind: "header", Title: "页眉导航", Rows: []navigationTranslationRow{
				{Context: "navigation.label", NodeID: "n-1", Kind: "header", Path: "/shop",
					Source: "商品", SourceHash: "h1"},
			}},
			{Kind: "footer", Title: "页脚导航", Rows: []navigationTranslationRow{}},
		},
	}
	out, err := render(t, set, "admin/navigation/navigation_translations", data)
	if err != nil {
		t.Fatalf("导航译文页渲染失败: %v", err)
	}

	for _, want := range []string{
		"保存译文", "class=\"field nav-tr-row\"",
		"name=\"context\"", "name=\"hash\"", "name=\"target\"",
		"hx-post=\"/api/navigation/translations\"",
		`data-write-builder="navigation-translations"`,
		"name=\"action\" value=\"translations\"",
		"/admin/navigations/translations?lang=",
		"商品", "/shop", "该位置还没有菜单项",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("导航译文页缺少 %q（模板可能中途中断）", want)
		}
	}
	if strings.Contains(out, "{{/") {
		t.Fatal("输出里残留模板语法字面量")
	}
}
