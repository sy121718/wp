package templates

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 站点候选、父菜单在 GET 时按范围生成。POST 内仅替换父范围会把新工程与旧站点、旧菜单混交。
func TestPublicationFormScope(t *testing.T) {
	write := regexp.MustCompile(`(?is)<form\b[^>]*\bmethod\s*=\s*["']post["'][^>]*>.*?</form\s*>`)
	selector := regexp.MustCompile(`(?is)<select\b[^>]*\bname\s*=\s*["'](?:projectId|project|siteId)["']`)
	for _, test := range []struct {
		html string
		want bool
	}{
		{`<form method="post"><select name="projectId"></select></form>`, true},
		{`<form method="get"><select name="siteId"></select></form><form method="post"><input name="siteId"></form>`, false},
	} {
		if got := selector.MatchString(write.FindString(test.html)); got != test.want {
			t.Fatal("站点表单判据失效")
		}
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile("admin/" + name + ".html")
		if err != nil {
			t.Fatal(err)
		}
		return string(rowFactComments.ReplaceAll(b, nil))
	}
	for _, path := range []string{"page/page_new", "page/drawers/page_new", "navigation/navigation_new"} {
		s := read(path)
		for _, form := range write.FindAllString(s, -1) {
			if selector.MatchString(form) {
				t.Errorf("%s 写表单不可切换生成候选时使用的工程或站点", path)
			}
		}
		if strings.HasPrefix(path, "page/") && strings.Count(s, "yield newPageFields(") != 1 {
			t.Errorf("%s 需共用新建字段，不能分叉站点提交语义", path)
		}
	}
	if regexp.MustCompile(`(?is)<select\b[^>]*\bname\s*=\s*["']projectId["']`).MatchString(read("page/components/page_new_fields")) {
		t.Error("新建页面的工程切换必须先重新加载站点")
	}
	stale := read("page/pages_stale")
	for _, form := range write.FindAllString(stale, -1) {
		if strings.Contains(form, "/admin/pages/stale/rebuild") && !strings.Contains(form, "yield staleScope(") {
			t.Error("待重建操作必须传递当前筛选范围")
		}
	}
}

func TestPublishingReusesPanelsAndPreview(t *testing.T) {
	for _, path := range []string{"product/product_category_edit", "product/product_brand_edit", "product/product_tag_edit", "content/article_category_edit", "product/components/product_price_history_panel", "product/components/product_rating_panel"} {
		b, err := os.ReadFile("admin/" + path + ".html")
		if err != nil {
			t.Fatal(err)
		}
		src := string(rowFactComments.ReplaceAll(b, nil))
		if strings.HasSuffix(path, "_edit") {
			if strings.Contains(src, "/preview") || strings.Contains(src, "yield taxonomyPreview(") {
				t.Errorf("%s 不应在站点落地卡之外重复预览入口", path)
			}
		} else if strings.HasSuffix(path, "product_price_history_panel") {
			if !strings.Contains(src, `<ol class="work-history"`) || strings.Contains(src, "<table") {
				t.Errorf("%s 应复用工作区时间线展示调价前后记录", path)
			}
		} else if !strings.Contains(src, "x-list-card") || strings.Contains(src, `class="list-toolbar"`) {
			t.Errorf("%s 应使用列表卡基础部件", path)
		}
	}
}
