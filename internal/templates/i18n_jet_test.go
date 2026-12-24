package templates

import (
	"bytes"
	jetpkg "go_wp/pkg/view/jet"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/i18n"
)

func memSet(t *testing.T, files map[string]string) *jet.Set {
	t.Helper()
	l := jet.NewInMemLoader()
	for name, src := range files {
		l.Set(name, src)
	}
	set := jet.NewSet(l, jet.WithTemplateNameExtensions([]string{"", ".html"}), jetpkg.WithAdminSugar())
	injectGlobals(set)
	return set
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
	// 生产装配始终带请求级取词作用域；测试默认按同一路径注入执行期 t，
	// 避免模板用执行期 t 后还要每个用例手抄一份 VarMap。
	scope := groupDRenderScope()
	if len(scopes) > 0 {
		scope = scopes[0]
	} else {
		scope = groupDRenderScopeFor(dataLanguage(data))
		// 部分用例把自定义取词闭包放在 data 的 t 上；走生产同一条 VarMap 通道。
		if fn, ok := dataField(data, "t").(func(string, string) string); ok {
			scope.Translate = fn
		}
	}
	vars := scope.VarMap()
	if fn := dataField(data, "resource"); fn != nil {
		vars.Set("resource", fn)
	}
	if fn := dataField(data, "canAccess"); fn != nil {
		vars.Set("canAccess", fn)
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, vars, data)
	return buf.String(), err
}

// dataField 从页面 data map 里取一个键；data 可能是 map[string]any 或 map[string]any。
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
	if got := tf("navBrand", "管理后台"); got != "管理后台" {
		t.Fatalf("缺 key 应回退原文，实际 %q", got)
	}

	if got := tf("shell.unknown.key", ""); got != "shell.unknown.key" {
		t.Fatalf("fallback 为空应返回 key 本身，实际 %q", got)
	}

	if got := tf("", "原文"); got != "原文" {
		t.Fatalf("空 key 应返回 fallback，实际 %q", got)
	}

	if got := TranslateFunc("")("navBrand", "管理后台"); got != "管理后台" {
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

// 执行期 t 必须穿透 import / include / block+yield 三种组合方式。
func TestJetTranslateFuncPath(t *testing.T) {
	set := memSet(t, map[string]string{
		"root.html": "{{import \"blk.html\"}}ROOT[{{ t(\"k\", \"兜底\") }}]" +
			"{{include \"inc.html\"}}{{yield blk(nodes=.Nodes, depth=0)}}",
		"inc.html": "INC[{{ t(\"k\", \"兜底\") }}]",
		"blk.html": "{{block blk(nodes, depth)}}BLK[{{ t(\"k\", \"兜底\") }}][len={{len(nodes)}}]{{end}}",
	})
	data := map[string]any{
		"t":     func(key, fallback string) string { return "T(" + fallback + ")" },
		"Nodes": []map[string]any{{"Title": "n1"}},
	}
	out, err := render(t, set, "root.html", data)
	if err != nil {
		t.Fatalf("执行期取词路径应渲染成功，实际 %v", err)
	}
	want := "ROOT[T(兜底)]INC[T(兜底)]BLK[T(兜底)][len=1]"
	if out != want {
		t.Fatalf("执行期取词输出 = %q，want %q", out, want)
	}
}

func TestAdminShellTemplatesRender(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), jetpkg.WithAdminSugar())
	injectGlobals(set)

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

	// 登录页唯一提交入口是 login.js 调用 POST /api/admin/login（不存在 POST /admin/login 路由）；
	// 语言切换已改为 <details> 下拉链接（/admin/login?lang=zh-CN），不再使用 <select>/<option>。
	for _, want := range []string{"用户名", "密码", "登 录", `id="login-form"`, `name="username"`, `name="password"`, `name="captcha"`, `name="captcha_id"`, `/static/js/ui/login.js`, `href="/admin/login?lang=zh-CN"`} {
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
		"navBrand":        "Admin Console",
		"navActFlipTheme": "Toggle theme",
		"navActClose":     "Close",
		"loginTitle":      "Sign in",
		"loginUsername":   "Username",
		"loginPassword":   "Password",
		"loginCaptcha":    "Captcha",
		"loginSubmit":     "Sign in",
		"loginCaptRetry":  "Click to refresh",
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
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), jetpkg.WithAdminSugar())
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
		"固定后点击空白处不收起", "已固定", "点击空白处不收起",
		"展开 / 收起子菜单",
		"data-label-pinned=\"已固定\"", "data-hint-unpinned=\"点击空白处收起\"",
	} {
		if !strings.Contains(zh, want) {
			t.Fatalf("侧栏中文渲染缺少 %q", want)
		}
	}

	en := map[string]string{
		"sidebarPinTitle": "Keep the sidebar open when clicking outside",
		"sidebarPinned":   "Pinned",
		"sidebarPin":      "Pin sidebar",
		"sidePinnedHint":  "Stays open when clicking outside",
		"sideUnpinHint":   "Collapses when clicking outside",
		"navFlipChildren": "Expand / collapse submenu",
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
	for _, want := range []string{"Pinned", "Stays open when clicking outside", "Expand / collapse submenu"} {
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
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), jetpkg.WithAdminSugar())
	injectGlobals(set)
	page, err := set.GetTemplate("admin/system/i18n.html")
	if err != nil {
		t.Fatal(err)
	}
	renderPage := func(data any) (string, error) {
		var out bytes.Buffer
		vars := (RenderScope{Lang: "zh-CN", Translate: TranslateFunc("zh-CN")}).VarMap()
		if m, ok := data.(map[string]any); ok {
			if fn, has := m["canAccess"]; has {
				vars.Set("canAccess", fn)
			}
		}
		err := page.Execute(&out, vars, data)
		return out.String(), err
	}
	base := map[string]any{
		"lang": "zh-CN", "langs": LanguageOptions("zh-CN"), "title": "文案词条",
		"t": TranslateFunc("zh-CN"), "csrf_token": "tok",
		"canAccess": func(path string, method ...string) bool { return path == "/api/i18n/save" },
		"Keyword":   "", "CatFilter": "", "ScopeFilter": "", "MissingLang": "", "OnlyCustomized": false,
		"Langs": []string{"zh-CN", "en-US"},
		"Rows": []i18n.KeyRow{{
			Key: "siteGalleryPrev", Scope: "site_ui", Category: "ui", Customized: true,
			UpdateTime: "2026-09-14 10:00",
			Cells: []i18n.KeyCell{
				{Lang: "zh-CN", Value: "上一张", Customized: true, HasDefault: true, DefaultValue: "上一张"},
				{Lang: "en-US", Value: "Previous", Missing: false},
			},
		}},
		"Categories": []string{"ui", "shell"},
	}
	out, err := renderPage(base)
	if err != nil {
		t.Fatalf("词条页渲染失败: %v", err)
	}

	for _, want := range []string{
		"文案词条", "list-card-head", "filter-card",
		"table-scroll", "data-table",
		"siteGalleryPrev", "Previous",
		`method="post" action="/api/i18n/save"`, `data-write="bulk"`,
		"data-write-reload", "data-write-status", `id="i18n-write-result"`, `name="action" value="bulkDelete"`,
		// 行内保存单条译文 + 缺译 / 仅看已改筛选 + 恢复默认。
		`name="action" value="update"`, `name="missing"`, `name="customized"`, `name="action" value="restoreDefault"`,
		`href="/admin/i18n/new"`,
		`href="/admin/i18n/edit?key=siteGalleryPrev&amp;lang=zh-CN"`,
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
	empty["Rows"] = []i18n.KeyRow{}
	empty["Categories"] = []string{}
	out, err = renderPage(empty)
	if err != nil {
		t.Fatalf("空列表渲染失败: %v", err)
	}
	for _, want := range []string{"empty-state"} {
		if !strings.Contains(out, want) {
			t.Fatalf("空列表缺少 %q", want)
		}
	}

	readonly := map[string]any{}
	for k, v := range base {
		readonly[k] = v
	}
	readonly["canAccess"] = func(string, ...string) bool { return false }
	out, err = renderPage(readonly)
	if err != nil {
		t.Fatalf("无管理权限渲染失败: %v", err)
	}
	if strings.Contains(out, "data-drawer-open") {
		t.Fatalf("无 i18n:manage 权限时不应出现编辑 / 新建抽屉入口")
	}
	if !strings.Contains(out, "filter-bar") || !strings.Contains(out, "siteGalleryPrev") {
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
