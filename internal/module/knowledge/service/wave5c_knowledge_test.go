package knowledgeservice

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	"go_wp/pkg/facing"
)

func TestWave5C_SnippetOfUnicodeCaseFoldNoPanic(t *testing.T) {
	// Turkish dotted capital I ('İ') expands from 1 rune to 2 runes under strings.ToLower.
	content := strings.Repeat("İ", 300) + "target"
	got := snippetOf(content, "target")
	if !strings.Contains(got, "target") {
		t.Fatalf("BUG-394 应正确截取包含 target 的摘要，实际 len=%d", len([]rune(got)))
	}
	// Short content with expanding uppercase runes
	_ = snippetOf("İİİ", "xxx")
	_ = snippetOf(strings.Repeat("İ", 500), "İİ")
}

func TestWave5C_InvalidUUIDReturns400(t *testing.T) {
	svc := New(nil, nil)
	ctx := context.Background()
	validPID := uuid.NewString()

	assert400 := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: 期望 400 错误，实际 nil", name)
		}
		if status, ok := facing.StatusOf(err); !ok || status != http.StatusBadRequest {
			t.Fatalf("%s: 期望 HTTP 400，实际 ok=%v status=%d err=%v", name, ok, status, err)
		}
	}
	assert400("Delete bad project", svc.Delete(ctx, "bad-pid", validPID))
	assert400("Delete bad docID", svc.Delete(ctx, validPID, "bad-doc"))
	_, err := svc.EnqueueBuildSpace(ctx, "bad-pid", validPID)
	assert400("EnqueueBuildSpace bad project", err)
	_, err = svc.EnqueueBuildSpace(ctx, validPID, "bad-space")
	assert400("EnqueueBuildSpace bad space", err)
	_, err = svc.BuildSpaceStatus(ctx, "bad-pid", validPID)
	assert400("BuildSpaceStatus bad project", err)
	_, err = svc.BuildSpaceStatus(ctx, validPID, "bad-space")
	assert400("BuildSpaceStatus bad space", err)
	assert400("Import bad project", svc.Import(ctx, &knowledgedto.KnowledgeImportReq{Project: "bad", Title: "t", Content: "c"}))
	_, err = svc.Search(ctx, knowledgecontract.SearchReq{ProjectID: "bad", Query: "q"})
	assert400("Search bad project", err)
}
