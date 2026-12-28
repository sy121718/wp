package templates

import (
	viewjet "go_wp/pkg/view/jet"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var partialIncludeRe = regexp.MustCompile(`\{\{include "([^"]+\.html)"`)

func hasFormLayout(src string) bool {
	return strings.Contains(src, "form-inline") || strings.Contains(src, "form-stack") || strings.Contains(src, "form-row") || strings.Contains(src, "form-grid") || strings.Contains(src, "filter-fields")
}

func TestAdminPagesExposePublicUIClasses(t *testing.T) {
	entries, err := os.ReadDir("admin")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") || entry.Name() == "layout.html" {
			continue
		}
		path := filepath.Join("admin", entry.Name())
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		html := string(src)
		checks := []struct{ legacy, public string }{
			{"pages-card", "card"},
			{"pages-form", "form-row"},
			{"pages-table", "data-table"},
			{"pages-table-wrap", "table-wrap"},
		}
		for _, check := range checks {
			if strings.Contains(html, check.legacy) && !strings.Contains(html, check.public) {
				t.Errorf("%s 使用 %s 但未接入公共类 %s", path, check.legacy, check.public)
			}
		}
	}
}

// 图表等非列表区域也能独立使用筛选壳。有表格、列表卡或分页时，仍校验完整列表骨架。
func filterWithoutList(src string) bool {
	return strings.Contains(src, "x-list-filter") && !listContent.MatchString(src)
}

var listContent = regexp.MustCompile(`(?i)<table\b|\bx-list-card\b|\blist-card\b|\bx-pagination\b|\bdata-list-|\byield\s+(?:listCard|pagination)`)

func TestFilterWithoutList(t *testing.T) {
	const filter = "<section x-list-filter></section>"
	if !filterWithoutList(filter + "<canvas></canvas>") {
		t.Fatal("单独的图表筛选被误判为列表")
	}
	for _, list := range []string{"<table>", "<table x-table>", "<section x-list-card>", "<nav x-pagination>", "<div data-list-custom-view>"} {
		if filterWithoutList(filter + list) {
			t.Errorf("列表结构 %s 漏检", list)
		}
	}
}

// TestListShellPagesUseShellBlocks 钉住列表页的外壳来源：接入 list_shell 后
// 不再手写 .list-card 头部或筛选卡，否则页面会同时受骨架与手写结构支配。
func TestListShellPagesUseShellBlocks(t *testing.T) {
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		html := stripJetComments(string(src))
		if !strings.Contains(html, "list_shell.html") && !strings.Contains(html, "x-list-card") && !strings.Contains(html, "x-list-filter") {
			return nil
		}
		if strings.Contains(html, `class="card-header list-card-head"`) || strings.Contains(html, `class="card filter-card"`) {
			t.Errorf("%s 手写了列表卡头部或筛选卡：应改用 list_shell 的 block", path)
		}
		expanded, err := viewjet.ExpandAdminSugar(path, html)
		if err != nil {
			return err
		}
		if strings.Contains(html, "x-list-filter") {
			for _, block := range []string{"yield listFilterOpen(", "yield listFilterClose()"} {
				if !strings.Contains(expanded, block) {
					t.Errorf("%s 缺少 %s，筛选区没有走共享骨架", path, block)
				}
			}
			if filterWithoutList(html) {
				return nil
			}
		}
		for _, block := range []string{"yield listCardOpen(", "yield listCardClose()"} {
			if !strings.Contains(expanded, block) {
				t.Errorf("%s 缺少 %s：列表卡没有走共享骨架", path, block)
			}
		}
		if !strings.Contains(expanded, "yield listCardTools()") && !strings.Contains(expanded, "data-list-custom-view") {
			t.Errorf("%s 缺少 listCardTools() 或 data-list-custom-view：工具栏入口没有归属", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// 优惠码的新建与编辑使用远程抽屉，内容模板新建走独立页。
func TestEntityFormsLeftListPages(t *testing.T) {
	coupons := adminTemplateSource(t, "coupons.html")
	for _, gone := range []string{"tpl-coupon-create", "/admin/coupons/edit-form"} {
		if strings.Contains(coupons, gone) {
			t.Errorf("优惠码列表仍引用已拆掉的抽屉 %q", gone)
		}
	}
	for _, want := range []string{`yield couponCreate(project=selectedProject`, `queryURL("/admin/coupons/new", "project", project)`, `queryURL("/admin/coupons/form", "project", selectedProject, "id", cp.ID)`} {
		if !strings.Contains(coupons, want) {
			t.Errorf("优惠码列表缺少抽屉入口 %q", want)
		}
	}

	templates := adminTemplateSource(t, "content_templates.html")
	if strings.Contains(templates, "ct-article-create") {
		t.Error("内容模板列表仍引用已拆掉的新建抽屉 ct-article-create")
	}
	if !strings.Contains(templates, `route("admin.contenttemplate.contentTemplatesNew"`) {
		t.Error("内容模板列表缺少新建独立页入口")
	}
}

var writeNavSelectorRe = regexp.MustCompile(`data-write-nav="\[(data-[A-Za-z0-9-]+)\]"`)

// TestWriteNavSelectorsMatchAnchors 扫描所有 [data-*] 导航选择器：
// 写基座要求选择器直接命中 a[href]，标记落在包裹 div 上会在写成功后被判成无效回执。
func TestWriteNavSelectorsMatchAnchors(t *testing.T) {
	sources := map[string]string{}
	selectors := map[string]string{}
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		html := string(src)
		sources[path] = html
		for _, m := range writeNavSelectorRe.FindAllStringSubmatch(html, -1) {
			if _, ok := selectors[m[1]]; !ok {
				selectors[m[1]] = path
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(selectors) == 0 {
		t.Fatal("没有扫描到 [data-*] 形式的 data-write-nav 选择器 —— 判据成了空转")
	}
	// 新建成功结论统一走公共 created_link.html：标记由片段的 {{ link }} 渲染到 a[href] 上，
	// 调用点把选择器名作为短标签实参传入。静态扫描认得这一份共享实现即可，
	// 运行期「标记直接落在 a[href]」仍由 pkg/view/jet 与 props_contract 的真实渲染测试守住。
	createdLinkAnchor := regexp.MustCompile(`(?s)<a\b[^>]*\{\{\s*link\s*\}\}[^>]*\bhref=`)
	createdLinkSrc := layeredTemplateSource(t, "admin/partials/created_link.html")
	createdLinkRendersAnchor := createdLinkAnchor.MatchString(createdLinkSrc)
	usesCreatedLink := func(selector string) bool {
		if !createdLinkRendersAnchor {
			return false
		}
		for _, html := range sources {
			if strings.Contains(html, "createdLink(") && strings.Contains(html, `"`+selector+`"`) {
				return true
			}
		}
		return false
	}
	for selector, declaring := range selectors {
		anchorRe := regexp.MustCompile(`(?s)<a\b[^>]*\b` + regexp.QuoteMeta(selector) + `\b[^>]*\bhref=`)
		found := false
		for _, html := range sources {
			if anchorRe.MatchString(html) {
				found = true
				break
			}
		}
		if !found && usesCreatedLink(selector) {
			found = true
		}
		if !found {
			t.Errorf("%s 声明的 %s 没有直接落在 a[href] 上（也不在 createdLink 共享片段里）", declaring, selector)
		}
	}
}

// TestWriteResultNavMarkersAreOnAnchor 钉住成功导航约定：
// write-base 要求 data-write-nav 的选择器直接命中的是 a[href]，
// 标记留在包裹 div 上会让写成功却报「缺少下一步链接」。
func TestWriteResultNavMarkersAreOnAnchor(t *testing.T) {
	for _, tc := range []struct{ name, marker string }{
		{"order_write_result.html", "data-order-next"},
	} {
		src, err := viewjet.ExpandAdminSugar(adminTemplatePath(t, tc.name), adminTemplateSource(t, tc.name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(src, "<a "+tc.marker+" href=") {
			t.Errorf("%s 的 %s 没有落在 a[href] 上", tc.name, tc.marker)
		}
	}
}

// TestNoStaticSingleLinkSuccessFragments 禁止「一句成功结论 + 一个静态返回链接」
// 单独成模板：去向在提交前已知时由发起页面的返回链接承担；只有保存后才生成的
// 实体事实（新实体 ID 等）才允许响应片段携带导航。
func TestNoStaticSingleLinkSuccessFragments(t *testing.T) {
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		html := regexp.MustCompile(`(?s)\{\*.*?\*\}`).ReplaceAllString(string(src), "")
		lines := 0
		for _, line := range strings.Split(html, "\n") {
			if strings.TrimSpace(line) != "" {
				lines++
			}
		}
		if lines > 12 || !strings.Contains(html, `role="status"`) {
			return nil
		}
		links := regexp.MustCompile(`<a\b[^>]*\bhref="([^"]+)"`).FindAllStringSubmatch(html, -1)
		if len(links) != 1 {
			return nil
		}
		href := links[0][1]
		if strings.HasPrefix(href, "/") && !strings.Contains(href, "{{") {
			t.Errorf("%s 是「成功结论 + 静态链接」的单链接模板；去向应由发起页面提供", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigratedAdminPagesDoNotUseLegacyClasses(t *testing.T) {
	for _, name := range []string{"theme.html", "theme_settings.html", "pages.html", "blocks.html", "product_brands.html", "product_categories.html", "product_tags.html", "products.html", "product_attributes.html", "product_pricing.html", "product_detail_template.html", "sources.html", "purchases.html"} {

		path := adminTemplatePath(t, name)
		html := adminTemplateSource(t, name)
		for _, legacy := range []string{"pages-", "attr-form"} {
			if strings.Contains(html, legacy) {
				t.Errorf("%s 仍依赖旧兼容类 %q", path, legacy)
			}
		}
		// 接入 list_shell 的页面由骨架块渲染 .card；源文件本身不含字面量。
		if !strings.Contains(html, "list_shell.html") && !strings.Contains(html, "card") {
			t.Errorf("%s 未使用公共类 %q", path, "card")
		}

		layoutSrc := html
		if !hasFormLayout(layoutSrc) {
			for _, m := range partialIncludeRe.FindAllStringSubmatch(html, -1) {

				ref := m[1]
				if i := strings.LastIndex(ref, "/"); i >= 0 {
					ref = ref[i+1:]
				}
				layoutSrc += adminTemplateSource(t, ref)
			}
		}
		if !hasFormLayout(layoutSrc) {
			t.Errorf("%s 未使用公共表单布局类（form-inline / form-stack / form-row）", path)
		}
		if name == "theme_settings.html" && strings.Contains(html, "theme-font-input") {
			t.Errorf("%s 仍依赖主题页私有控件视觉类", path)
		}
	}
}

func TestAdminTemplatesUseNativeComponentHosts(t *testing.T) {
	retired := regexp.MustCompile(`(?i)</?x-[a-z]`)
	for _, name := range pageTemplateFiles(t) {
		if !strings.HasPrefix(name, "admin/") {
			continue
		}
		src := stripJetComments(layeredTemplateSource(t, name))
		if match := retired.FindStringIndex(src); match != nil {
			t.Errorf("%s:%d 应在原生 HTML 元素上使用 x- 属性", name, 1+strings.Count(src[:match[0]], "\n"))
		}
	}
}

// 只切换工程的上下文表单无需清空。可编辑的列表条件必须有公共重置和无脚本提交入口。
func TestAdminFilterFormContract(t *testing.T) {
	forms := regexp.MustCompile(`(?s)<form\b.*?</form>`)
	fields := regexp.MustCompile(`\bx-(search|segmented|multiselect|date-range)\b`)
	for _, sample := range []struct {
		src     string
		invalid bool
	}{
		{`<form class="filter-fields" method="get" data-auto-filter><input x-search></form>`, true},
		{`<form method="get" data-auto-filter data-filter-scope="project"></form>`, true},
		{`<form method="get" data-auto-filter><a x-filter-reset></a></form>`, false},
	} {
		if badFilterForm(sample.src, fields) != sample.invalid {
			t.Fatalf("筛选表单判据不符 %s", sample.src)
		}
	}
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, form := range forms.FindAllString(stripJetComments(string(b)), -1) {
			if badFilterForm(form, fields) {
				t.Errorf("%s 的自动筛选需采用 GET、成对声明级联属性，并为列表筛选提供 x-filter-reset", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func badFilterForm(form string, fields *regexp.Regexp) bool {
	auto := strings.Contains(form, "data-auto-filter")
	reset := strings.Contains(form, "x-filter-reset")
	scope := strings.Contains(form, "data-filter-scope=")
	dependent := strings.Contains(form, "data-filter-dependent=")
	if !auto {
		return reset || scope || dependent
	}
	if !strings.Contains(strings.ToLower(form), `method="get"`) || scope != dependent {
		return true
	}
	return strings.Contains(form, "filter-fields") && fields.MatchString(form) && !reset
}
