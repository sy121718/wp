package feature

import (
	"context"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentservice "go_wp/internal/module/content/service"

	"go_wp/public/test/support"
)

// 文章选择器的读口：关键词走 title 模糊匹配（idx_contents_title_trgm），
// 关键词为空给最近更新，ids 非空按 id 回填标题。
func TestArticleOptions(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	var port contentcontract.ArticleOptionPort = svc
	projectID := seedContentProject(t, db)
	seedArticles(t, db, projectID, 5)
	ctx := context.Background()

	// 1) 按标题关键词命中一条。
	hits, err := port.ArticleOptions(ctx, projectID, "0002", nil, 0)
	if err != nil {
		t.Fatalf("按标题搜索失败：%v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("关键词 0002 应命中 1 篇，实际 %d：%+v", len(hits), hits)
	}
	if hits[0].Title != "文章 0002" || hits[0].Slug != "art-0002" {
		t.Errorf("命中行事实错误：%+v", hits[0])
	}
	if hits[0].UpdatedAt.IsZero() {
		t.Error("命中行必须带更新时间（选择器要显示它）")
	}

	// 2) 关键词为空取最近更新，条数按 limit 截断。
	recent, err := port.ArticleOptions(ctx, projectID, "", nil, 3)
	if err != nil {
		t.Fatalf("取最近更新失败：%v", err)
	}
	if len(recent) != 3 {
		t.Fatalf("limit=3 应给 3 条，实际 %d", len(recent))
	}
	if recent[0].Title != "文章 0000" || recent[2].Title != "文章 0002" {
		t.Errorf("最近更新应按 update_time 倒序：%+v", []string{recent[0].Title, recent[1].Title, recent[2].Title})
	}

	// 3) ids 非空按 id 回填：作者重开面板要看到已选文章叫什么。
	var id string
	if err := db.Raw("SELECT id FROM contents WHERE slug = ?", "art-0004").Scan(&id).Error; err != nil || id == "" {
		t.Fatalf("读取文章 id 失败：%v", err)
	}
	picked, err := port.ArticleOptions(ctx, projectID, "", []string{id}, 0)
	if err != nil {
		t.Fatalf("按 id 回填失败：%v", err)
	}
	if len(picked) != 1 || picked[0].ID != id || picked[0].Title != "文章 0004" {
		t.Fatalf("按 id 回填结果错误：%+v", picked)
	}

	// 4) 非 uuid 的 id 直接丢弃，不当成「没有文章」：回落到关键词路径。
	fallback, err := port.ArticleOptions(ctx, projectID, "0003", []string{"not-a-uuid"}, 0)
	if err != nil {
		t.Fatalf("脏 id 应被丢弃而不是报错：%v", err)
	}
	if len(fallback) != 1 || fallback[0].Title != "文章 0003" {
		t.Errorf("脏 id 丢弃后应按关键词搜索：%+v", fallback)
	}
}

func TestNavigationOptions(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := context.Background()
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	seedArticles(t, db, projectID, 1001)
	candidates, err := svc.NavigationOptions(ctx, projectID, contentcontract.EntityTypeArticle, nil)
	if err != nil || len(candidates) != 1000 || candidates[999].Title != "文章 0999" {
		t.Fatalf("候选窗口错误，条数=%d 错误=%v", len(candidates), err)
	}
	var id string
	if err := db.Raw("SELECT id FROM contents WHERE project_id = ? AND slug = ?", projectID, "art-1000").Scan(&id).Error; err != nil || id == "" {
		t.Fatalf("读取窗口外 ID 失败 %v", err)
	}
	picked, err := svc.NavigationOptions(ctx, projectID, contentcontract.EntityTypeArticle, []string{"bad", id, id})
	if err != nil || len(picked) != 1 || picked[0].Title != "文章 1000" {
		t.Fatalf("回填窗口外引用 %v %v", picked, err)
	}
	if invalid, err := svc.NavigationOptions(ctx, projectID, contentcontract.EntityTypeArticle, []string{"bad"}); err != nil || len(invalid) != 0 {
		t.Fatalf("错误引用不应返回全部候选 %v %v", invalid, err)
	}
	if err := db.Exec(`INSERT INTO contents(project_id,entity_type,slug,revision,data) VALUES (?, 'article_category', 'my-category',1,'{"name":"分类名称"}')`, projectID).Error; err != nil {
		t.Fatal(err)
	}
	cats, err := svc.NavigationOptions(ctx, projectID, contentcontract.EntityTypeArticleCategory, nil)
	if err != nil || len(cats) != 1 || cats[0].Title != "分类名称" {
		t.Fatalf("分类回填 %v %v", cats, err)
	}
}
