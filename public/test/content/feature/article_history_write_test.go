package feature

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/editlog"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

// 直接回读已提交的历史和计数，确保单行中的记录按提交顺序追加，未混入其他内容。
func articleHistoryRecords(t *testing.T, db *gorm.DB, projectID, articleID string, want int) []editlog.Entry {
	t.Helper()
	var stored struct{ Meta, Item json.RawMessage }
	if err := rls.InProjectScope(t.Context(), db, projectID, func(tx *gorm.DB) error {
		return tx.Table("contents").Select("meta", "item").Where("project_id = ? AND id = ?", projectID, articleID).Take(&stored).Error
	}); err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Edits int64 `json:"edit_count"`
	}
	var item struct {
		History []editlog.Entry `json:"history"`
	}
	if err := json.Unmarshal(stored.Meta, &meta); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(stored.Item, &item); err != nil {
		t.Fatal(err)
	}
	if len(item.History) != want || meta.Edits != int64(max(0, want-1)) {
		t.Fatalf("文章 %s 应有 %d 条记录，实际 %s %s", articleID, want, stored.Meta, stored.Item)
	}
	return item.History
}

func articleChangedFields(t *testing.T, r editlog.Entry) map[string]editlog.Field {
	t.Helper()
	got := make(map[string]editlog.Field, len(r.Fields))
	for _, change := range r.Fields {
		if _, ok := got[change.Field]; ok || change.Field == "" || change.Mode == "" && change.Before == change.After {
			t.Fatalf("本次记录包含重复或无效变更 %+v", change)
		}
		got[change.Field] = change
	}
	return got
}

func TestArticleHistoryWrite(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	author := actor.WithActor(t.Context(), actor.Actor{ID: 73, Name: "作者"})
	editor := actor.WithActor(t.Context(), actor.Actor{ID: 87, Name: "编辑"})
	projects := projectservice.NewService(db)
	project, err := projects.Create(author, &projectdto.CreateReq{Name: "文章历史"})
	if err != nil {
		t.Fatal(err)
	}
	pid := project.ID
	site, err := projectservice.NewSiteService(db, nil).GetDefaultSite(author, pid)
	if err != nil {
		t.Fatal(err)
	}
	targets := presentationservice.NewPublishTargetService(db)
	svc := contentservice.NewService(db, nil, nil)
	svc.Link(contentservice.ContentLinkDeps{Targets: targets, Projects: projects})
	create := func(kind, slug, title string) string {
		t.Helper()
		item, err := svc.Create(author, &contentdto.CreateReq{ProjectID: pid, EntityType: kind, Slug: slug, Data: map[string]any{"title": title, "featuredImageAlt": ""}})
		if err != nil {
			t.Fatal(err)
		}
		return item.ID
	}
	first := create("article", "first", "原始标题")
	second := create("article", "second", "另一篇")
	cat := create("article_category", "bulletins", "公告")
	articleHistoryRecords(t, db, pid, cat, 0)
	if result, err := svc.ArticleHistory(editor, &contentdto.ArticleHistoryQuery{ProjectID: pid, ID: cat}); err == nil || result != nil {
		t.Fatalf("不能把分类作为文章查询历史 %+v %v", result, err)
	}
	row := articleHistoryRecords(t, db, pid, first, 1)[0]
	if row.Kind != "create" || row.Source != "admin" || row.CreatedAt.IsZero() || row.OperatorID != 73 || row.OperatorName != "作者" {
		t.Fatalf("创建人不正确 %+v", row)
	}
	initial := articleChangedFields(t, row)
	if len(initial) != 2 || initial["title"].After != "原始标题" || initial["slug"].After != "first" {
		t.Fatalf("创建记录应只包含实际初值 %+v", initial)
	}
	patch := &contentdto.UpdateReq{ProjectID: pid, ID: first, PatchArticle: true, Slug: "/renamed/", Data: map[string]any{"title": "更新标题"}, TargetSitesPresent: "1", TargetSiteIDs: []string{site.ID, site.ID}}
	if _, err := svc.Update(editor, patch); err != nil {
		t.Fatal(err)
	}
	row = articleHistoryRecords(t, db, pid, first, 2)[1]
	fields := articleChangedFields(t, row)
	if row.Kind != "update" || row.OperatorID != 87 || row.OperatorName != "编辑" || len(fields) != 3 ||
		fields["title"].Before != "原始标题" || fields["title"].After != "更新标题" ||
		fields["slug"].Before != "first" || fields["slug"].After != "renamed" ||
		strings.Count(fields["targetSiteIds"].After, site.ID) != 1 {
		t.Fatalf("同次变更需合并真实字段、前后值与修改人 %+v %+v", row, fields)
	}
	patch.TargetSiteIDs = []string{site.ID}
	if _, err := svc.Update(editor, patch); err != nil {
		t.Fatal(err)
	}
	articleHistoryRecords(t, db, pid, first, 2)
	patch.TargetSiteIDs = nil
	if _, err := svc.Update(editor, patch); err != nil {
		t.Fatal(err)
	}
	fields = articleChangedFields(t, articleHistoryRecords(t, db, pid, first, 3)[2])
	if len(fields) != 1 || !strings.Contains(fields["targetSiteIds"].Before, site.ID) || fields["targetSiteIds"].After != "" {
		t.Fatalf("撤下投放时未保存原站点 %+v", fields)
	}
	for range 2 {
		if err := svc.BulkUpdateArticleCategory(editor, pid, []string{second, first, first}, cat); err != nil {
			t.Fatal(err)
		}
	}
	for id, n := range map[string]int{first: 4, second: 2} {
		last := articleHistoryRecords(t, db, pid, id, n)[n-1]
		changed := articleChangedFields(t, last)
		if last.Kind != "category" || last.OperatorID != 87 || len(changed) != 1 || changed["category"].After != "公告" {
			t.Fatalf("批量操作未按文章去重记录分类 %+v %s", changed, last.Kind)
		}
	}
	if err := svc.BulkUpdateArticleCategory(author, pid, []string{first}, ""); err != nil {
		t.Fatal(err)
	}
	fields = articleChangedFields(t, articleHistoryRecords(t, db, pid, first, 5)[4])
	if fields["category"].Before != "公告" || fields["category"].After != "" {
		t.Fatalf("清空分类时丢失原值 %+v", fields)
	}
	history, err := svc.ArticleHistory(editor, &contentdto.ArticleHistoryQuery{ProjectID: pid, ID: first})
	if err != nil {
		t.Fatal(err)
	}
	if history.Total != 4 || len(history.Rows) != 5 || history.Rows[0].Kind != "category" || history.Rows[4].Kind != "create" ||
		history.Rows[0].OperatorEdits != 1 || history.Rows[1].OperatorEdits != 3 {
		t.Fatalf("修改次数应排除创建和无效保存，记录应从最近一次开始 %+v", history)
	}
}

func TestArticleHistoryWriteRollback(t *testing.T) {
	_, db, svc, pid := newArticlePagingEnv(t)
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 27, Name: "投稿人"})
	create := func(kind, slug string) (*contentdto.ContentResp, error) {
		return svc.Create(ctx, &contentdto.CreateReq{ProjectID: pid, EntityType: kind, Slug: slug, Data: map[string]any{"title": slug}})
	}
	injected := errors.New("模拟文章历史写入失败")
	const key = "test:article_history_write"
	// 在实际追加历史后报错。批量分类的两篇记录应一次写入，并随故障一起撤销。
	failBatchSize := int64(1)
	if err := db.Callback().Update().After("gorm:update").Register(key, func(tx *gorm.DB) {
		if tx.Statement.Table == "contents" && failBatchSize > 0 && tx.RowsAffected == failBatchSize && strings.Contains(tx.Statement.SQL.String(), "item") {
			failBatchSize = 0
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Callback().Update().Remove(key); err != nil {
			t.Errorf("移除故障注入回调 %v", err)
		}
	})
	if _, err := create("article", "first"); !errors.Is(err, injected) {
		t.Fatalf("创建未返回历史写入失败 %v", err)
	}
	// 同一路径重新创建能成功，说明第一次没有残留文章。
	first, err := create("article", "first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := create("article", "second")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := create("article_category", "category")
	if err != nil {
		t.Fatal(err)
	}
	failBatchSize = 1
	if _, err := svc.Update(ctx, &contentdto.UpdateReq{ProjectID: pid, ID: first.ID, Slug: "renamed", Data: map[string]any{"title": "不应保留"}}); !errors.Is(err, injected) {
		t.Fatalf("更新未返回历史写入失败 %v", err)
	}
	failBatchSize = 2
	if err := svc.BulkUpdateArticleCategory(ctx, pid, []string{first.ID, second.ID}, cat.ID); !errors.Is(err, injected) {
		t.Fatalf("批量操作未在同一批写入两篇历史并返回失败 %v", err)
	}
	for _, initial := range []*contentdto.ContentResp{first, second} {
		got, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: pid, ID: initial.ID})
		if err != nil {
			t.Fatal(err)
		}
		if got.Revision != initial.Revision || got.Slug != initial.Slug || got.Data["title"] != initial.Data["title"] || got.Data["category"] != nil {
			t.Fatalf("记录失败后文章没有完整回滚 %+v", got)
		}
		articleHistoryRecords(t, db, pid, initial.ID, 1)
	}
}

func TestArticleHistoryWriteConcurrentEdits(t *testing.T) {
	_, db, svc, pid := newArticlePagingEnv(t)
	ctx := t.Context()
	item, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: pid, EntityType: "article", Slug: "parallel", Data: map[string]any{"title": "原文"}})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for id, name := range []string{"小林", "小周"} {
		go func() {
			<-start
			editor := actor.WithActor(ctx, actor.Actor{ID: int64(id + 1), Name: name})
			_, err := svc.Update(editor, &contentdto.UpdateReq{ProjectID: pid, ID: item.ID, PatchArticle: true, Data: map[string]any{"title": name + "修改"}})
			done <- err
		}()
	}
	close(start)
	if err := errors.Join(<-done, <-done); err != nil {
		t.Fatal(err)
	}
	previous := "原文"
	for _, row := range articleHistoryRecords(t, db, pid, item.ID, 3)[1:] {
		field := articleChangedFields(t, row)["title"]
		if field.Before != previous || field.After != row.OperatorName+"修改" {
			t.Fatalf("并发编辑必须从锁内最新值继续修改，前一版本 %q，记录 %+v", previous, field)
		}
		previous = field.After
	}
	stored, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: pid, ID: item.ID})
	if err != nil {
		t.Fatal(err)
	}
	if stored.Data["title"] != previous {
		t.Fatalf("最终标题 %v 与最新记录 %q 不符", stored.Data["title"], previous)
	}
}

func TestArticleHistoryProtectedFromContentAPI(t *testing.T) {
	_, db, svc, pid := newArticlePagingEnv(t)
	ctx := t.Context()
	item, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: pid, EntityType: "article", Slug: "source", Data: map[string]any{"title": "初始标题"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"meta", "item"} {
		if _, err := svc.Update(ctx, &contentdto.UpdateReq{
			ProjectID: pid, ID: item.ID, PatchArticle: true, Data: map[string]any{field: map[string]any{"history": []string{"伪造记录"}}},
		}); err == nil {
			t.Fatalf("普通内容接口不应接受 %s", field)
		}
	}
	api := actor.WithActor(ctx, actor.Actor{ID: 54, Name: "openapi"})
	if _, err := svc.Update(api, &contentdto.UpdateReq{ProjectID: pid, ID: item.ID, Data: map[string]any{"title": "接口修改"}}); err != nil {
		t.Fatal(err)
	}
	rows := articleHistoryRecords(t, db, pid, item.ID, 2)
	if rows[0].Source != "system" || rows[1].Source != "openapi" || rows[1].OperatorID != 54 {
		t.Fatalf("历史来源不正确 %+v", rows)
	}

	// 普通读取不能把整份历史传回应用后再丢弃。
	const key = "test:article_read_projection"
	var checked int
	if err := db.Callback().Query().After("gorm:query").Register(key, func(tx *gorm.DB) {
		if tx.Statement.Table != "contents" {
			return
		}
		checked++
		projection, _, _ := strings.Cut(tx.Statement.SQL.String(), " FROM ")
		if strings.Contains(projection, "*") || strings.Contains(projection, "meta") || strings.Contains(projection, "item") {
			t.Errorf("普通文章查询读入了历史 %s", projection)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Callback().Query().Remove(key); err != nil {
			t.Errorf("清理读取验证回调 %v", err)
		}
	})
	one, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: pid, ID: item.ID})
	if err != nil || one.Data["title"] != "接口修改" {
		t.Fatalf("普通详情错误 %+v %v", one, err)
	}
	list, err := svc.List(ctx, &contentdto.ListReq{ProjectID: pid, EntityType: "article"})
	if err != nil || len(list) != 1 || list[0].ID != item.ID || checked < 2 {
		t.Fatalf("普通列表错误 %+v %v，实际检查次数 %d", list, err, checked)
	}
}
