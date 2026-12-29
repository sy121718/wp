package templates

import (
	"html"
	"strings"
	"testing"
	"time"

	contentdto "go_wp/internal/module/content/dto"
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

func TestArticleHistoryFragment(t *testing.T) {
	when := time.Date(2026, 12, 29, 12, 34, 56, 0, time.UTC)
	resp := &contentdto.ArticleHistoryResp{
		ProjectID: "pr1", ID: "a1", Total: 8, Pagination: pagination.NewPage(9, 2, 3),
		Rows: []contentdto.ArticleChangeResp{
			{Kind: "visual", OperatorName: "编辑甲", OperatorID: 41, OperatorEdits: 3, CreatedAt: when, Fields: []contentdto.ArticleFieldChange{
				{Field: "bodyCanvas", Before: `{"text":"<script>旧</script>"}`, After: `{"text":"<img src=x onerror=test>新"}`, OldFragment: "<b>旧片段</b>", NewFragment: "<i>新片段</i>"},
			}},
			{Kind: "update", OperatorID: 77, CreatedAt: when, Fields: []contentdto.ArticleFieldChange{
				{Field: "title", Before: "旧标题", After: "新标题"},
				{Field: "body", Before: "<p>前</p>", After: "<p>后</p>"},
				{Field: "bodyMode", Before: "rich", After: "visual"},
				{Field: "customField", After: "自定义值"},
			}},
			{Kind: "category", CreatedAt: when, Fields: []contentdto.ArticleFieldChange{{Field: "category", Before: "随笔", After: "新闻"}}},
		},
	}
	name := "content/components/article_history.html"
	out := renderAdminPage(t, name, view.ViewMap(resp))
	for _, marker := range []string{
		"共修改 8 次", "此人共改 3 次", "编辑甲 #41", "#77", "未记录操作人", "正文画布", "查看完整内容对比",
		"旧标题", "新标题", "customField", "自定义值", "随笔", "新闻", "旧片段", "新片段", "<p>后</p>",
		`{"text":"<script>旧</script>"}`, `{"text":"<img src=x onerror=test>新"}`, `<dd>富文本</dd>`,
		"2 / 3", "projectId=pr1&id=a1&page=1", "projectId=pr1&id=a1&page=3",
	} {
		if !strings.Contains(html.UnescapeString(out), marker) {
			t.Errorf("缺少变更记录内容 %q", marker)
		}
	}
	for _, raw := range []string{"<script>", "<img ", "<b>", "<i>", "<p>后</p>", "#0"} {
		if strings.Contains(out, raw) {
			t.Errorf("未正确处理 %q", raw)
		}
	}
	if strings.Count(out, `data-read-target="#article-changes-widget"`) != 2 {
		t.Error("分页没有复用同一侧栏区域")
	}
	resp.Total, resp.Pagination = 0, pagination.NewPage(1, 1, 3)
	resp.Rows = []contentdto.ArticleChangeResp{{Kind: "create", CreatedAt: when, Fields: []contentdto.ArticleFieldChange{{Field: "title", After: "初始标题"}}}}
	out = renderAdminPage(t, name, view.ViewMap(resp))
	if !strings.Contains(out, "共修改 0 次") || !strings.Contains(out, "初始标题") || strings.Contains(out, "data-read-target") {
		t.Fatal("仅创建文章时应显示初始值、零次修改，且不需要翻页")
	}
}
