package unit

import (
	"context"
	"testing"

	json "go_wp/pkg/jsonx"

	pagedto "go_wp/internal/module/page/dto"
)

func TestPageSaveDraftPreservesEditorMetadata(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	created := createPage(t, svc, projectID, "/guides", `{"editor":{"guides":{"desktop":[{"id":"g1","axis":"y","position":120}]}},"settings":{"layout":{"mode":"full"}},"root":[]}`)
	doc := `{"editor":{"guides":{"desktop":[{"id":"g2","axis":"x","position":200}]}},"settings":{"layout":{"mode":"full"}},"root":[]}`
	saved, err := svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: created.ID, ExpectedVersion: created.DraftVersion,
		DraftPath: "/guides", DraftDocument: []byte(doc),
	})
	if err != nil {
		t.Fatalf("保存草稿失败: %v", err)
	}
	if saved == nil {
		t.Fatal("保存草稿未返回结果")
	}
	var raw string
	if err := db.Raw("SELECT draft_document::text FROM pages WHERE id = ?", created.ID).Scan(&raw).Error; err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Editor struct {
			Guides map[string][]struct {
				ID       string  `json:"id"`
				Axis     string  `json:"axis"`
				Position float64 `json:"position"`
			} `json:"guides"`
		} `json:"editor"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("草稿 JSON 解析失败: %v", err)
	}
	guides := parsed.Editor.Guides["desktop"]
	if len(guides) != 1 || guides[0].Position != 200 || guides[0].Axis != "x" {
		t.Fatalf("保存草稿后顶层 editor 画布参考线被主题合并抹掉: %s", raw)
	}
}
