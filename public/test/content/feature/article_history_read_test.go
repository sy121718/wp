package feature

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

func TestArticleHistoryHTTP(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 521, Name: "编辑小林"})
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := casbin.Close(); err != nil {
			t.Error(err)
		}
	})
	projectID, other := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "记录站点")
	support.SeedProjectRow(t, db, other, "其他工程")
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	admin := engine.Group("/admin", func(c *web.Ctx) { jet.AttachScope(c); c.Set("user_id", int64(521)); c.Next() })
	mod, err := contenthttp.NewContentModule(contenthttp.ContentDeps{Projects: projectservice.NewService(db), Platform: &platform.Platform{DB: db, Router: engine, AdminPages: admin}})
	if err != nil {
		t.Fatal(err)
	}
	mod.Setup()
	if err := admin.BindViews(); err != nil {
		t.Fatal(err)
	}

	item, err := mod.Service.Create(ctx, &contentdto.CreateReq{ProjectID: projectID, EntityType: "article", Slug: "travel", Data: map[string]any{"title": "最初标题", "body": "<p>正文</p>"}})
	if err != nil {
		t.Fatal(err)
	}
	query := func(project, id string, page int, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/admin/articles/changes?projectId=%s&id=%s&page=%d", project, id, page), nil)
		engine.ServeHTTP(rec, req)
		if rec.Code != want || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("记录片段状态 %d，应为 %d，%.400s", rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}
	query(projectID, item.ID, 1, 403)
	if _, err := casbin.GetEnforcer().AddPolicy("521", "/api/content/list", "GET", "content:list"); err != nil {
		t.Fatal(err)
	}
	if body := query(projectID, item.ID, 1, 200); !strings.Contains(body, "最初标题") || !strings.Contains(body, "编辑小林") || !strings.Contains(body, "521") {
		t.Fatalf("缺少创建初值或操作人 %.850s", body)
	}
	query(other, item.ID, 1, 404)
	query(projectID, uuid.NewString(), 1, 404)
	query(projectID, "bad-id", 1, 400)

	prefix := strings.Repeat("中", 2200)
	suffix := strings.Repeat("末", 2300)
	for i := 1; i <= 6; i++ {
		patch := map[string]any{"title": fmt.Sprintf("标题-%d", i), "body": prefix + fmt.Sprintf("<script>修改-%d</script>", i) + suffix}
		if _, err := mod.Service.Update(ctx, &contentdto.UpdateReq{ProjectID: projectID, ID: item.ID, PatchArticle: true, Data: patch}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := mod.Service.ArticleHistory(ctx, &contentdto.ArticleHistoryQuery{ProjectID: projectID, ID: item.ID, Page: 1})
	if err != nil || res.Revision != 7 || res.UpdatedAt.IsZero() || res.Total != 6 || res.Pagination.Total != 7 || !res.Pagination.HasNext || len(res.Rows) != 5 || res.Rows[0].OperatorEdits != 6 {
		t.Fatalf("最近页计数错误 %+v %v", res, err)
	}
	field := res.Rows[0].Fields[0]
	const count = "4500" // 只计算可见正文，不包含脚本和标签。
	if field.Field != "body" || field.Mode != "text" || field.Before != count || field.After != count {
		t.Fatalf("等长正文替换应保留一次变更，摘要仅包含字符数 %+v", field)
	}
	stored := articleHistoryRecords(t, db, projectID, item.ID, 7)
	for _, record := range stored {
		summary := articleChangedFields(t, record)["body"]
		if summary.Mode != "text" || strings.Contains(summary.Before+summary.After, "修改-") || strings.Contains(summary.Before+summary.After, "正文") {
			t.Fatalf("正文历史中不应保留原文 %+v", summary)
		}
	}
	body := query(projectID, item.ID, 1, 200)
	if !strings.Contains(body, "v7") || !strings.Contains(body, count) || strings.Contains(body, "<script>") || strings.Contains(body, "修改-6") || strings.Contains(body, prefix) || !strings.Contains(body, "标题-6") || !strings.Contains(body, "page=2") || strings.Contains(body, "最初标题") {
		t.Fatalf("分页或正文转义不正确 %.600s", body)
	}
	last := query(projectID, item.ID, 999, 200)
	if !strings.Contains(last, "此人共改 6 次") || !strings.Contains(last, "最初标题") || !strings.Contains(last, "page=1") || strings.Contains(last, "标题-6") {
		t.Fatalf("末页错误 %.700s", last)
	}
}
