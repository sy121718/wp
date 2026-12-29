package templates

import (
	"html"
	"strings"
	"testing"
	"time"

	"go_wp/pkg/editlog"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
)

func TestArticleHistoryWidget(t *testing.T) {
	for _, page := range []string{"content/article_edit", "content/article_detail"} {
		t.Run(page, func(t *testing.T) {
			name := page + ".html"
			data := adminCatalogAccessCases()["admin/"+name].data
			data["canAccess"] = func(path string, method ...string) bool {
				return path == "/api/content/list" && (len(method) == 0 || method[0] == "GET")
			}
			out := renderAdminPage(t, name, data)
			for _, marker := range []string{
				`href="#article-changes"`, `id="article-changes"`, `data-work-refresh`, `id="article-changes-widget"`,
				`data-read-trigger="intersect"`, `/admin/articles/changes?projectId=pr1&id=a1&page=1`,
			} {
				if !strings.Contains(html.UnescapeString(out), marker) {
					t.Errorf("缺少按需读取标记 %q", marker)
				}
			}
			for _, flag := range []string{"IsNew", "EditUnavailable"} {
				data[flag] = true
				if strings.Contains(renderAdminPage(t, name, data), "article-changes") {
					t.Errorf("%s 时仍出现变更记录入口", flag)
				}
				data[flag] = false
			}
		})
	}
}

func TestProductHistoryWidget(t *testing.T) {
	for _, page := range []string{"product/product_edit", "product/product_detail"} {
		t.Run(page, func(t *testing.T) {
			name := page + ".html"
			data := adminCatalogAccessCases()["admin/"+name].data
			allowed := "/api/masterdata/change/entity"
			data["canAccess"] = func(path string, method ...string) bool {
				return path == allowed && (len(method) == 0 || method[0] == "GET")
			}
			out := html.UnescapeString(renderAdminPage(t, name, data))
			for _, marker := range []string{
				`href="#pd-changes"`, `id="pd-changes"`, "data-work-refresh", `id="pd-changes-widget"`,
				`/admin/products/changes?projectId=pr1&id=p1&page=1`,
			} {
				if !strings.Contains(out, marker) {
					t.Errorf("缺少商品变更记录标记 %q", marker)
				}
			}
			if strings.Contains(out, "/admin/masterdata/changes") {
				t.Error("只有单商品记录权限时出现全局审计入口")
			}
			allowed = "/api/masterdata/change/list"
			if strings.Contains(renderAdminPage(t, name, data), "pd-changes") {
				t.Error("全局审计权限不能代替单商品记录权限")
			}
		})
	}
}

func TestEditHistoryFragment(t *testing.T) {
	when := time.Date(2026, 12, 29, 12, 34, 56, 0, time.UTC)
	for _, tc := range []struct{ path, target, endpoint, title, description, mode, canvas string }{
		{"content/components/article_history.html", "#article-changes-widget", "/admin/articles/changes", "title", "body", "bodyMode", "正文画布"},
		{"product/components/product_history.html", "#pd-changes-widget", "/admin/products/changes", "name", "description", "descriptionMode", "描述画布"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp := &editlog.History{
				ProjectID: "pr1", ID: "a1", Total: 8, Revision: 11, UpdatedAt: when, Pagination: pagination.NewPage(9, 2, 3),
				Rows: []editlog.Entry{
					{Kind: "visual", Source: "canvas", OperatorName: "编辑甲", OperatorID: 41, OperatorEdits: 3, CreatedAt: when, Fields: []editlog.Field{
						{Field: "bodyCanvas", Mode: "canvas", Before: "内部文档", After: "heading, gallery"},
					}},
					{Kind: "update", Source: "admin", OperatorID: 77, CreatedAt: when, Fields: []editlog.Field{
						{Field: tc.title, Before: "旧标题", After: "<script>新标题</script>"},
						{Field: tc.description, Mode: "text", Before: "156", After: "368"},
						{Field: tc.mode, Before: "rich", After: "visual"},
						{Field: "images", Mode: "images", Before: "2", After: "4"},
						{Field: "metadata", Mode: "hidden", Before: "私有信息", After: "新的敏感信息"},
						{Field: "customField", Mode: "changed", Before: "旧原文", After: "新原文"},
						{Field: "futureField", Mode: "future", After: "未知模式内容"},
					}},
					{Kind: "category", Source: "batch", CreatedAt: when, Fields: []editlog.Field{{Field: "categoryIds", Mode: "changed"}}},
				},
			}
			raw := renderAdminPage(t, tc.path, view.ViewMap(resp))
			out := html.UnescapeString(raw)
			for _, marker := range []string{
				"版本 v11", "共修改 8 次", "编辑甲 #41", "此人共改 3 次", "#77", "未记录操作人", tc.canvas,
				"画布已修改，涉及组件 heading, gallery", "管理后台", "批量操作", "旧标题", "新标题", "156 个字符 → 368 个字符",
				"2 张 → 4 张", "敏感信息已修改", "customField", "<dd>富文本</dd>", "2 / 3", tc.endpoint + "?projectId=pr1&id=a1&page=1", tc.endpoint + "?projectId=pr1&id=a1&page=3",
			} {
				if !strings.Contains(out, marker) {
					t.Errorf("缺少变更记录内容 %q", marker)
				}
			}
			for _, forbidden := range []string{"#0", "内部文档", "私有信息", "新的敏感信息", "旧原文", "新原文", "未知模式内容", "查看完整内容对比"} {
				if strings.Contains(out, forbidden) {
					t.Errorf("摘要泄漏了 %q", forbidden)
				}
			}
			if strings.Contains(raw, "<script>") {
				t.Fatal("普通短值没有转义")
			}
			if strings.Count(out, `data-read-target="`+tc.target+`"`) != 2 {
				t.Error("分页没有复用同一侧栏区域")
			}
			resp.Total, resp.Pagination = 0, pagination.NewPage(1, 1, 3)
			resp.Rows = []editlog.Entry{{Kind: "create", Source: "import", CreatedAt: when, Fields: []editlog.Field{{Field: tc.title, After: "初始标题"}}}}
			out = renderAdminPage(t, tc.path, view.ViewMap(resp))
			if !strings.Contains(out, "共修改 0 次") || !strings.Contains(out, "初始标题") || strings.Contains(out, "data-read-target") {
				t.Fatal("仅创建时应显示初始摘要、零次修改，且不需要翻页")
			}
		})
	}
}
