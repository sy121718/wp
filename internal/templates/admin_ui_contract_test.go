package templates

import (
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
		html := string(src)
		if !strings.Contains(html, "list_shell.html") {
			return nil
		}
		if strings.Contains(html, `class="card-header list-card-head"`) || strings.Contains(html, `class="card filter-card"`) {
			t.Errorf("%s 手写了列表卡头部或筛选卡：应改用 list_shell 的 block", path)
		}
		for _, need := range []string{"yield listCardOpen(", "yield listCardClose()"} {
			if !strings.Contains(html, need) {
				t.Errorf("%s 缺少 %s：列表卡没有走共享骨架", path, need)
			}
		}
		if !strings.Contains(html, "yield listCardTools()") && !strings.Contains(html, "data-list-custom-view") {
			t.Errorf("%s 缺少 listCardTools() 或 data-list-custom-view：工具栏入口没有归属", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigratedAdminPagesDoNotUseLegacyClasses(t *testing.T) {
	for _, name := range []string{"theme.html", "theme_settings.html", "pages.html", "blocks.html", "product_brands.html", "product_categories.html", "product_tags.html", "products.html", "product_attributes.html", "product_pricing.html", "product_detail_template.html", "product_translations.html", "inventory.html", "sources.html", "purchases.html"} {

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
