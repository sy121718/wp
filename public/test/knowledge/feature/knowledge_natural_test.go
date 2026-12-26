package feature

import (
	"context"
	"strings"
	"testing"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/public/test/support"
)

func TestKnowledgeChineseNaturalQuery(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	a, b := "adabcccc-1111-1111-1111-111111111111", "accbcccc-1111-1111-1111-111111111111"
	seedProject(t, db, a, "中文资料")
	seedProject(t, db, b, "工程乙")
	svc := knowledgeservice.New(db, nil)
	write := func(project, key, title, body string) {
		t.Helper()
		if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{Project: project, DocKey: key, Title: title, Content: body}); err != nil {
			t.Fatal(err)
		}
	}
	const query = "参考品牌关键词优化首页。"
	write(a, "exact", "运营", query)
	write(a, "title", "品牌关键词手册", "这是标题命中。")
	write(a, "body", "说明", strings.Repeat("资料", 240)+"围绕品牌关键词整理页面结构。")
	write(a, "retired", "旧资料", "品牌关键词过期文档")
	write(a, "retired", "修订", "过期内容已经取消")
	write(b, "private", "品牌关键词机密", query)
	req := knowledgecontract.SearchReq{ProjectID: a, Query: query, Limit: 5}
	hits, err := svc.Search(ctx, req)
	if err != nil || len(hits) != 1 || hits[0].DocKey != "exact" {
		t.Fatalf("默认关键词语义改变 %+v %v", hits, err)
	}
	req.NaturalLanguage = true
	for range 2 {
		hits, err = svc.Search(ctx, req)
		if err != nil || len(hits) != 3 || hits[0].DocKey != "exact" || hits[1].DocKey != "title" || hits[2].DocKey != "body" || !strings.Contains(hits[2].Snippet, "围绕品牌关键词整理页面结构") {
			t.Fatalf("排序、命中片段、工程或版本过滤不符 %+v %v", hits, err)
		}
	}
	req.Limit = 1
	if hits, err = svc.Search(ctx, req); err != nil || len(hits) != 1 || hits[0].DocKey != "exact" {
		t.Fatalf("精确命中必须优先 %+v %v", hits, err)
	}
	req.Query = "HOWTO-2026"
	write(a, "ascii", req.Query, "资料")
	if hits, err = svc.Search(ctx, req); err != nil || len(hits) != 1 || hits[0].DocKey != "ascii" {
		t.Fatalf("无中文短语时仍应能匹配标题 %+v %v", hits, err)
	}
}
