package feature

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/public/test/support"
)

func seedProject(t *testing.T, db *gorm.DB, id, name string) {
	t.Helper()
	if err := db.Table("projects").Create(&struct {
		ID        string    `gorm:"column:id;primaryKey"`
		Name      string    `gorm:"column:name"`
		Settings  []byte    `gorm:"column:settings;type:jsonb"`
		CreatedAt time.Time `gorm:"column:create_time;autoCreateTime"`
		UpdatedAt time.Time `gorm:"column:update_time;autoUpdateTime"`
	}{ID: id, Name: name, Settings: []byte(`{}`)}).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
}

// TestKnowledgeCitationVersion 钉住：新版本可检索，引用回到版本+分块+原文位置。
func TestKnowledgeCitationVersion(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "aaaaaaaa-1111-1111-1111-111111111111"
	seedProject(t, db, projectID, "知识测试站")
	svc := knowledgeservice.New(db, nil)
	ctx := context.Background()
	if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
		Project: projectID, DocKey: "faq", Title: "退款政策", DocType: "policy",
		Content: "退款需要订单号。客服会在三个工作日内处理。",
	}); err != nil {
		t.Fatalf("导入文档失败: %v", err)
	}
	hits, err := svc.Search(ctx, knowledgeSearchReq(projectID, "退款", 10))
	if err != nil || len(hits) != 1 {
		t.Fatalf("首次检索失败: %+v %v", hits, err)
	}
	if hits[0].VersionNo != 1 || hits[0].ChunkNo != 0 {
		t.Fatalf("首次引用版本/分块不符: %+v", hits[0])
	}
	if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
		Project: projectID, DocKey: "faq", Title: "退款政策", DocType: "policy",
		Content: "退款需要订单号。退款期限为签收后七天。客服会在三个工作日内处理。",
	}); err != nil {
		t.Fatalf("追加版本失败: %v", err)
	}
	hits, err = svc.Search(ctx, knowledgeSearchReq(projectID, "退款期限", 10))
	if err != nil || len(hits) != 1 {
		t.Fatalf("新版本检索失败: %+v %v", hits, err)
	}
	if hits[0].VersionNo != 2 || hits[0].ChunkID == "" || hits[0].StartOffset < 0 || hits[0].EndOffset <= hits[0].StartOffset {
		t.Fatalf("新版本引用不完整: %+v", hits[0])
	}
}

// TestDeletedSourceInvisible 钉住：软删除后检索立即不可见。
func TestDeletedSourceInvisible(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "bbbbbbbb-1111-1111-1111-111111111111"
	seedProject(t, db, projectID, "删除测试站")
	svc := knowledgeservice.New(db, nil)
	ctx := context.Background()
	if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
		Project: projectID, DocKey: "gone", Title: "即将删除", Content: "唯一关键词 zebra",
	}); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	page, err := svc.Page(ctx, projectID)
	if err != nil || len(page.Documents) != 1 {
		t.Fatalf("导入后列表不符: %+v %v", page, err)
	}
	if err := svc.Delete(ctx, projectID, page.Documents[0].ID); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	hits, err := svc.Search(ctx, knowledgeSearchReq(projectID, "zebra", 10))
	if err != nil {
		t.Fatalf("删除后检索失败: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("删除后仍检索到: %+v", hits)
	}
}

// TestChineseKeywordSearchAndProjectIsolation 钉住中文子串检索与工程隔离。
func TestChineseKeywordSearchAndProjectIsolation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectA := "cccccccc-1111-1111-1111-111111111111"
	projectB := "dddddddd-1111-1111-1111-111111111111"
	seedProject(t, db, projectA, "知识 A")
	seedProject(t, db, projectB, "知识 B")
	svc := knowledgeservice.New(db, nil)
	ctx := context.Background()
	if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
		Project: projectA, DocKey: "only-a", Title: "工程 A 文档", Content: "这里的退款流程只属于工程 A",
	}); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	hits, err := svc.Search(ctx, knowledgeSearchReq(projectB, "退款", 10))
	if err != nil || len(hits) != 0 {
		t.Fatalf("跨工程检索泄漏: %+v %v", hits, err)
	}
}

func knowledgeSearchReq(projectID, query string, limit int) knowledgecontract.SearchReq {
	return knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: limit}
}

// TestImportDetectsDocType 验证导入不要求用户选择类型，而是按来源扩展名与正文自动识别。
func TestImportDetectsDocType(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "13131313-1313-1313-1313-131313131313"
	seedProject(t, db, projectID, "类型识别站")
	svc := knowledgeservice.New(db, nil)
	ctx := context.Background()
	cases := []struct {
		key     string
		source  string
		content string
		want    string
	}{
		{"uri-md", "https://example.com/guide.md", "纯文本内容", "markdown"},
		{"json", "", `{"title":"退款政策","days":7}`, "json"},
		{"html", "", "<p>退款期限为七天</p>", "html"},
		{"md", "", "# 退款政策\n\n签收后七天。", "markdown"},
		{"plain", "", "退款期限为签收后七天。", "text"},
	}
	for _, tc := range cases {
		if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
			Project: projectID, DocKey: tc.key, Title: tc.key, SourceURI: tc.source, Content: tc.content,
		}); err != nil {
			t.Fatalf("导入 %s 失败: %v", tc.key, err)
		}
	}
	page, err := svc.Page(ctx, projectID)
	if err != nil {
		t.Fatalf("读取文档列表失败: %v", err)
	}
	types := map[string]string{}
	for _, doc := range page.Documents {
		types[doc.DocKey] = doc.DocType
	}
	for _, tc := range cases {
		if types[tc.key] != tc.want {
			t.Errorf("%s 类型 = %q，期望 %q", tc.key, types[tc.key], tc.want)
		}
	}
}
