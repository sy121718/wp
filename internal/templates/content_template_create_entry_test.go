package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContentTemplateArticleCreateEntry 钉住内容模板页的文章详情模板入口：
// 列表只给独立页链接，表单在新建页，字段名与 ArticleTemplateCreateReq 一致。
func TestContentTemplateArticleCreateEntry(t *testing.T) {
	list, err := os.ReadFile(filepath.Join("admin", "contenttemplate", "content_templates.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(list), "/admin/content-templates/new") {
		t.Error("内容模板列表缺少新建独立页入口")
	}
	for _, gone := range []string{`id="ct-article-create"`, `data-drawer-open="#ct-article-create"`} {
		if strings.Contains(string(list), gone) {
			t.Errorf("内容模板列表仍引用已拆掉的抽屉 %q", gone)
		}
	}

	raw, err := os.ReadFile(filepath.Join("admin", "contenttemplate", "content_template_new.html"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		`hx-post="/admin/content-templates/create-article"`,
		`name="project"`,
		`name="name"`,
		`id="ct-article-create-form"`,
		`t("artTplNew"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("内容模板新建页缺少创建入口标记 %q", want)
		}
	}
}
