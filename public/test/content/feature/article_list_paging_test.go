package feature

import (
	"fmt"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go_wp/pkg/web"
	"gorm.io/gorm"

	contentcontract "go_wp/internal/module/content/contract"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"

	"go_wp/public/test/support"
)

// newArticlePagingEnv 建库 + 一个工程：contents 是工程隔离表，
// 列表与写入口都必须带 projectId，测试不做「不限工程」的假设。
func newArticlePagingEnv(t *testing.T) (*web.Router, *gorm.DB, contentcontract.ContentService, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil, nil, nil, ""
	}
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "文章列表站点")
	svc := contentservice.NewService(db, nil, nil)
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(*web.Ctx, string, string) bool { return false }})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	// 生产装配在基础层挂请求取词作用域：模板的 t 依赖它（T9 后分页/徽标片段用执行期 t）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	page := contenthttp.NewHandle(svc, nil)
	engine.GET("/admin/articles", page.ArticlesPage).Page(contenthttp.ArticlesPageTemplate)
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	return engine, db, svc, projectID
}

func seedArticles(t *testing.T, db *gorm.DB, projectID string, n int) {
	t.Helper()
	values := make([]string, 0, n)
	args := make([]any, 0, n*5)
	for i := 0; i < n; i++ {
		values = append(values, "(?, ?, 'article', ?, 1, ?::jsonb, now() - (? * interval '1 minute'), now() - (? * interval '1 minute'))")
		args = append(args,
			uuid.NewString(),
			projectID,
			fmt.Sprintf("art-%04d", i),
			fmt.Sprintf(`{"title":"文章 %04d","excerpt":"摘要 %04d"}`, i, i),
			i, i,
		)
	}
	sql := "INSERT INTO contents (id, project_id, entity_type, slug, revision, data, create_time, update_time) VALUES " +
		strings.Join(values, ", ")
	if err := db.Exec(sql, args...).Error; err != nil {
		t.Fatalf("批量造文章失败：%v", err)
	}
}

func articlePageBody(t *testing.T, engine *web.Router, projectID, query string) string {
	t.Helper()
	target := "/admin/articles?projectId=" + projectID
	if query != "" {
		target += "&" + query
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("文章列表应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func articleRowCount(body string) int {
	return strings.Count(body, `class="row-title-link"`)
}

func paginationText(body string) string {
	idx := strings.Index(body, `class="pagination"`)
	if idx < 0 {
		return "（页面没有分页条）"
	}
	end := idx + 400
	if end > len(body) {
		end = len(body)
	}
	return body[idx:end]
}

func TestArticlesListPagingUsesSourceCountAndClampsPage(t *testing.T) {
	engine, db, _, projectID := newArticlePagingEnv(t)
	if engine == nil {
		return
	}
	seedArticles(t, db, projectID, 45)

	first := articlePageBody(t, engine, projectID, "")
	if strings.Contains(first, `name="ids"`) {
		t.Fatal("只读角色不应显示批量勾选控件")
	}
	if got := articleRowCount(first); got != 20 {
		t.Fatalf("第 1 页应渲染 20 行，实际 %d 行", got)
	}
	if !strings.Contains(first, "共 45 条，第 1-20 条") {
		t.Fatalf("分页信息应取契约 Count 的真源总数（共 45 条）：%s", paginationText(first))
	}
	if !strings.Contains(first, "已发布") || !strings.Contains(first, "未发布") {
		t.Fatalf("筛选栏应包含发布状态分段选项：%s", first[:min(len(first), 400)])
	}
	if !strings.Contains(first, "文章 0000") || strings.Contains(first, "文章 0044") {
		t.Fatalf("第 1 页应是最近更新的 20 篇（文章 0000-0019）")
	}

	third := articlePageBody(t, engine, projectID, "page=3")
	if got := articleRowCount(third); got != 5 {
		t.Fatalf("第 3 页应渲染 5 行（45 = 20 + 20 + 5），实际 %d 行", got)
	}
	if !strings.Contains(third, "共 45 条，第 41-45 条") {
		t.Fatalf("第 3 页的分页信息应为「第 41-45 条」：%s", paginationText(third))
	}
	if !strings.Contains(third, "文章 0044") {
		t.Fatalf("第 3 页应包含最后一篇（文章 0044）")
	}

	overflow := articlePageBody(t, engine, projectID, "page=9")
	if got := articleRowCount(overflow); got != 5 {
		t.Fatalf("越界页码应收敛到最后一页（5 行），实际 %d 行", got)
	}
	if !strings.Contains(overflow, "共 45 条，第 41-45 条") {
		t.Fatalf("越界页码收敛后分页信息应与最后一页一致：%s", paginationText(overflow))
	}

	small := articlePageBody(t, engine, projectID, "limit=10")
	if got := articleRowCount(small); got != 10 {
		t.Fatalf("limit=10 时应渲染 10 行，实际 %d 行", got)
	}
	if !strings.Contains(small, "共 45 条，第 1-10 条") {
		t.Fatalf("limit=10 的分页信息应为「第 1-10 条」：%s", paginationText(small))
	}
}

func TestArticlesListPagingSinglePageHasNoPager(t *testing.T) {
	engine, db, _, projectID := newArticlePagingEnv(t)
	if engine == nil {
		return
	}
	seedArticles(t, db, projectID, 5)

	body := articlePageBody(t, engine, projectID, "")
	if got := articleRowCount(body); got != 5 {
		t.Fatalf("5 篇文章应渲染 5 行，实际 %d 行", got)
	}

	if strings.Contains(body, `class="pagination"`) {
		t.Fatalf("单页列表不应渲染分页条：%s", paginationText(body))
	}
	if !strings.Contains(body, "article-filter") {
		t.Fatalf("单页时筛选栏仍应正常渲染")
	}
}
