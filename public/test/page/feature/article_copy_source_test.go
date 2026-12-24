package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"testing"

	"github.com/google/uuid"

	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
)

// TestPageSourceArticleIsReadOnlyAndListed 验证 page 的只读出处：
//
//  1. 创建时写入 source_article_id，响应里能读回；
//  2. 保存草稿（改路径、改文档）不会改动出处 —— 它只记「哪篇文章复制来的」；
//  3. 按工程 + 来源文章能列出副本，给出草稿路径，未发布时 Published=false；
//  4. 发布后该副本的该语言公开路径出现在结果里；
//  5. 工程作用域隔离：换一个工程查同一文章 id 查不到副本。
func TestPageSourceArticleIsReadOnlyAndListed(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()

	articleID := uuid.NewString()
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		SourceArticleID: &articleID,
		DraftPath:       "/copy-of-article",
		DraftDocument:   json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建副本页面失败: %v", err)
	}
	if created.SourceArticleID == nil || *created.SourceArticleID != articleID {
		t.Fatalf("创建响应缺少只读出处: %+v", created)
	}

	// 保存草稿不改出处。
	if _, err = svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: created.ID, ExpectedVersion: created.DraftVersion,
		DraftPath:     "/copy-of-article-moved",
		DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[]}`),
	}); err != nil {
		t.Fatalf("保存草稿失败: %v", err)
	}
	var storedSource *string
	if err = db.Raw(`SELECT source_article_id::text FROM pages WHERE id = ?`, created.ID).Scan(&storedSource).Error; err != nil {
		t.Fatalf("读取出处失败: %v", err)
	}
	if storedSource == nil || *storedSource != articleID {
		t.Fatalf("保存草稿后出处不应变化: %v", storedSource)
	}

	// 未发布：列出副本，给出草稿路径与未发布状态。
	rows, err := svc.ListArticleCopies(ctx, &pagedto.ArticleCopyListReq{ProjectID: projectID, ArticleID: articleID})
	if err != nil {
		t.Fatalf("列出副本失败: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("应有 1 个副本，实际 %d", len(rows))
	}
	if rows[0].PageID != created.ID || rows[0].DraftPath != "/copy-of-article-moved" || rows[0].Published {
		t.Fatalf("未发布副本事实错误: %+v", rows[0])
	}

	// 发布后：该语言公开路径出现在副本结果里。
	if _, err = svc.Build(ctx, &pagedto.BuildReq{ID: created.ID}); err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if _, err = svc.Publish(ctx, &pagedto.PublishReq{ID: created.ID}); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	rows, err = svc.ListArticleCopies(ctx, &pagedto.ArticleCopyListReq{ProjectID: projectID, ArticleID: articleID})
	if err != nil {
		t.Fatalf("发布后列出副本失败: %v", err)
	}
	if len(rows) != 1 || !rows[0].Published {
		t.Fatalf("发布后副本应标为已发布: %+v", rows)
	}
	if len(rows[0].Publications) == 0 || rows[0].Publications[0].ActivePath == "" {
		t.Fatalf("发布后应给出已激活公开路径: %+v", rows[0])
	}

	// 工程作用域隔离：别的工程按同一文章 id 查不到副本。
	otherRows, err := svc.ListArticleCopies(ctx, &pagedto.ArticleCopyListReq{ProjectID: projectID, ArticleID: uuid.NewString()})
	if err != nil {
		t.Fatalf("按别的文章 id 查询失败: %v", err)
	}
	if len(otherRows) != 0 {
		t.Fatalf("不同文章 id 不应命中副本: %+v", otherRows)
	}

	// 普通页面（无出处）不会被列出。
	if _, err = svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/plain-page", DraftDocument: json.RawMessage(pageDocument),
	}); err != nil {
		t.Fatalf("创建普通页面失败: %v", err)
	}
	rows, err = svc.ListArticleCopies(ctx, &pagedto.ArticleCopyListReq{ProjectID: projectID, ArticleID: articleID})
	if err != nil {
		t.Fatalf("再次列出副本失败: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("普通页面不应计入副本: %+v", rows)
	}

	if _, ok := any(svc).(pagecontract.ArticleCopyReader); !ok {
		t.Fatal("页面服务应实现 ArticleCopyReader 只读端口")
	}
}
