package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContentTemplateArticleCreateEntry 钉住内容模板页的文章详情模板入口：
// 表单必须走页面写端点，字段名与 ArticleTemplateCreateReq 一致，且只在有创建权限时出现。
func TestContentTemplateArticleCreateEntry(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("admin", "contenttemplate", "content_templates.html"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		`hx-post="/admin/content-templates/create-article"`,
		`name="project"`,
		`name="name"`,
		`id="ct-article-create"`,
		`data-drawer-open="#ct-article-create"`,
		`isset(.Buttons["contenttemplate.create"])`,
		`t("artTplNew"`,
		`t("artTplHint"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("内容模板页缺少文章详情模板创建入口标记 %q", want)
		}
	}
}
