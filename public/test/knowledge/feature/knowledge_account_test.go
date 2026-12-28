package feature

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/rls"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

type deniedDirectory struct{ t *testing.T }

func (d deniedDirectory) ListProjectOptions(context.Context) ([]knowledgedto.ProjectOption, error) {
	d.t.Fatal("无权读工程目录时调用了目录")
	return nil, nil
}

func TestKnowledgeAccountIsolation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := knowledgeservice.New(db, deniedDirectory{t})
	publish := true
	svc.Link(knowledgeservice.KnowledgeLinkDeps{
		CanListProjects: func(uid int64) (bool, error) { return false, nil },
		CanPublish:      func(uid int64) (bool, error) { return uid == 101 && publish, nil },
	})
	ctx := context.Background()
	a := actor.WithActor(ctx, actor.Actor{ID: 101})
	b := actor.WithActor(ctx, actor.Actor{ID: 202})
	doc := func(content string) *knowledgedto.KnowledgeImportReq {
		return &knowledgedto.KnowledgeImportReq{DocKey: "manual", Title: "退货说明", Content: content}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	reject := func(err error, status int) {
		t.Helper()
		if got, _ := facing.StatusOf(err); got != status {
			t.Fatalf("预期 HTTP %d，实际 %d：%v", status, got, err)
		}
	}
	search := func(c context.Context, q string, n int) []knowledgecontract.Hit {
		t.Helper()
		hits, err := svc.Search(c, knowledgecontract.SearchReq{Query: q, NaturalLanguage: true})
		must(err)
		if len(hits) != n {
			t.Fatalf("%s 应命中 %d 篇，实际 %+v", q, n, hits)
		}
		return hits
	}
	_, err := svc.Page(ctx, "")
	reject(err, 401)
	_, err = svc.Search(ctx, knowledgecontract.SearchReq{Query: "退货"})
	reject(err, 401)
	reject(svc.Import(ctx, doc("匿名")), 401)
	_, err = svc.Search(a, knowledgecontract.SearchReq{SiteID: uuid.NewString(), Query: "退货"})
	reject(err, 400)
	reject(svc.ImportPlatform(b, doc("伪造共享")), 403)
	must(svc.Import(a, doc("青梅手册")))
	must(svc.Import(b, doc("蓝莓手册")))
	must(svc.ImportPlatform(a, doc("橘子手册")))
	old := search(a, "青梅", 1)[0]
	platform := search(b, "橘子", 1)[0]
	if old.Scope != "personal" || platform.Scope != "platform" || platform.DocumentID == old.DocumentID || old.VersionNo != 1 {
		t.Fatalf("知识归属错误 %+v / %+v", old, platform)
	}
	search(b, "青梅", 0)
	search(a, "蓝莓", 0)
	search(b, "退货说明", 2)
	page, err := svc.Page(b, "")
	must(err)
	if len(page.Projects) != 0 || len(page.Documents) != 2 || page.Selected != "" || page.Documents[0].ChunkCount != 1 {
		t.Fatalf("账号列表错误 %+v", page)
	}
	reject(svc.Delete(b, "", old.DocumentID), 404)
	reject(svc.Delete(b, "", platform.DocumentID), 404)
	reject(svc.Delete(a, "", platform.DocumentID), 404)
	reject(svc.DeletePlatform(a, "", old.DocumentID), 404)
	reject(svc.DeletePlatform(b, "", platform.DocumentID), 403)
	publish = false
	reject(svc.DeletePlatform(a, "", platform.DocumentID), 403)
	publish = true
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.Import(a, doc("草莓手册")); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	search(a, "青梅", 0)
	current := search(a, "草莓", 1)[0]
	if current.VersionNo != 2 || current.DocumentID != old.DocumentID || current.DocumentVersionID == old.DocumentVersionID {
		t.Fatalf("版本未隔离 %+v", current)
	}
	must(svc.Delete(a, "", current.DocumentID))
	search(a, "草莓", 0)
	must(svc.Import(a, doc("草莓手册")))
	if got := search(a, "草莓", 1)[0]; got.VersionNo != 3 || got.DocumentID != old.DocumentID {
		t.Fatalf("恢复后版本不正确 %+v", got)
	}
	must(svc.ImportPlatform(a, doc("西瓜手册")))
	search(b, "橘子", 0)
	if got := search(b, "西瓜", 1)[0]; got.DocumentID != platform.DocumentID || got.VersionNo != 2 {
		t.Fatalf("平台版本错误 %+v", got)
	}
	project := uuid.NewString()
	seedProject(t, db, project, "工程隔离")
	projectDoc := doc("工程手册")
	projectDoc.Project = project
	reject(svc.ImportPlatform(a, projectDoc), 400)
	reject(svc.Import(a, projectDoc), 403)
	reject(svc.Delete(a, project, old.DocumentID), 403)
	_, err = svc.Page(a, project)
	reject(err, 403)
	_, err = svc.RetrievalPage(a, project)
	reject(err, 403)
	_, err = svc.VectorsPage(a, project, false)
	reject(err, 403)
	_, err = svc.Search(a, knowledgecontract.SearchReq{ProjectID: project, Query: "手册"})
	reject(err, 403)
	reject(svc.SaveSpace(a, &knowledgedto.EmbeddingSpaceSaveReq{Project: project, SpaceKey: "main", Name: "main", ProviderID: 1, Model: "model"}), 403)
	_, err = svc.EnqueueBuildSpace(a, project, old.DocumentID)
	reject(err, 403)
	_, err = svc.BuildSpaceStatus(a, project, old.DocumentID)
	reject(err, 403)
	reject(svc.BuildSpace(a, project, old.DocumentID), 403)
	trusted := knowledgeservice.New(db, nil)
	must(trusted.Import(a, projectDoc))
	search(a, "工程", 0)
	hits, err := trusted.Search(a, knowledgecontract.SearchReq{ProjectID: project, Query: "手册"})
	must(err)
	if len(hits) != 1 || hits[0].Scope != "project" {
		t.Fatalf("工程串读 %+v", hits)
	}
	_, err = svc.SearchPage(ctx, project, "手册", "keyword")
	reject(err, 401)
	_, err = svc.SearchPage(a, project, "手册", "keyword")
	reject(err, 403)
	systemHits, err := svc.Search(ctx, knowledgecontract.SearchReq{ProjectID: project, Query: "手册"})
	must(err)
	if len(systemHits) != 1 || systemHits[0].Scope != "project" {
		t.Fatal("服务端工程检索不可用")
	}
	site := uuid.NewString()
	must(rls.InProjectScope(ctx, db, project, func(tx *gorm.DB) error {
		return tx.Table("kb_documents").Where("project_id=? AND id=?", project, hits[0].DocumentID).Update("site_id", site).Error
	}))
	for _, otherSite := range []string{"", uuid.NewString()} {
		otherHits, err := svc.Search(ctx, knowledgecontract.SearchReq{ProjectID: project, SiteID: otherSite, Query: "手册"})
		must(err)
		if len(otherHits) != 0 {
			t.Fatal("站点资料越界")
		}
	}
	siteHits, err := svc.Search(ctx, knowledgecontract.SearchReq{ProjectID: project, SiteID: site, Query: "手册"})
	must(err)
	if len(siteHits) != 1 || siteHits[0].Scope != "site" {
		t.Fatal("本站资料未命中")
	}
	reject(trusted.Delete(ctx, project, hits[0].DocumentID), 404)
	reject(trusted.Import(ctx, projectDoc), 404)
	shared, err := trusted.Page(ctx, project)
	must(err)
	if len(shared.Documents) != 0 {
		t.Fatal("未选站点时列出站点专属文档")
	}
	must(svc.DeletePlatform(a, "", platform.DocumentID))
	search(b, "西瓜", 0)
	search(b, "蓝莓", 1)
}

func TestKnowledgeAccountRowSecurity(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{CanPublish: func(int64) (bool, error) { return true, nil }})
	a := actor.WithActor(context.Background(), actor.Actor{ID: 12})
	b := actor.WithActor(context.Background(), actor.Actor{ID: 34})
	doc := &knowledgedto.KnowledgeImportReq{Title: "知识隔离", Content: "统一内容"}
	for _, err := range []error{svc.Import(a, doc), svc.Import(b, doc), svc.ImportPlatform(a, doc)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	tx := db.Begin()
	defer tx.Rollback()
	role := "kb_check_" + uuid.NewString()[:8]
	for _, stmt := range []string{"CREATE ROLE " + role + " NOLOGIN NOBYPASSRLS", "GRANT USAGE ON SCHEMA public TO " + role, "GRANT SELECT, UPDATE ON kb_account_documents,kb_account_chunks TO " + role, "SET LOCAL ROLE " + role} {
		if err := tx.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int64) {
		t.Helper()
		for _, table := range []string{"kb_account_documents", "kb_account_chunks"} {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil || count != want {
				t.Fatalf("%s 可见 %d 条，应为 %d 条：%v", table, count, want, err)
			}
		}
	}
	check(0)
	for _, uid := range []int{12, 34} {
		if err := tx.Exec("SELECT set_config('app.kb_owner_id',?,true)", fmt.Sprint(uid)).Error; err != nil {
			t.Fatal(err)
		}
		check(2)
		for _, table := range []string{"kb_account_documents", "kb_account_chunks"} {
			r := tx.Exec("UPDATE "+table+" SET content='越权' WHERE owner_id<>?", uid)
			if r.Error != nil || r.RowsAffected != 0 {
				t.Fatalf("可更新他人或平台资料 %s %v", table, r.Error)
			}
		}
	}
	if err := tx.Exec("SELECT set_config('app.kb_platform_write','true',true)").Error; err != nil {
		t.Fatal(err)
	}
	if r := tx.Exec("UPDATE kb_account_documents SET title='仅平台' WHERE owner_id<>34"); r.Error != nil || r.RowsAffected != 1 {
		t.Fatalf("发布权限未限定平台 %v", r.Error)
	}
}
