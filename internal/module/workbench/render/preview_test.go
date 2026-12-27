package workbenchrender

import (
	"context"
	"strings"
	"testing"
)

type ctxProbeKey struct{}

type ctxProbeResolver struct {
	gotValue any
	gotErr   error
	called   bool
}

func (r *ctxProbeResolver) ResolveCollection(ctx context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	r.called = true
	r.gotValue = ctx.Value(ctxProbeKey{})
	r.gotErr = ctx.Err()
	return []map[string]any{
		{"id": "a1", "slug": "post-1", "title": "上下文透传测试", "excerpt": "摘要"},
	}, nil
}

func TestCompileNodePreviewForwardsContextToCollectionResolver(t *testing.T) {
	nodeJSON := []byte(`{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","collectionLimit":1}}`)
	ctx := context.WithValue(context.Background(), ctxProbeKey{}, "req-scope-123")
	resolver := &ctxProbeResolver{}

	html, _, err := CompileNodePreview(ctx, nodeJSON, "proj-1", "/news", "zh-CN", resolver)
	if err != nil {
		t.Fatalf("CompileNodePreview failed: %v", err)
	}
	if !resolver.called {
		t.Fatal("expected CollectionResolver to be called")
	}
	if resolver.gotValue != "req-scope-123" {
		t.Fatalf("expected context value req-scope-123, got %v", resolver.gotValue)
	}
	if resolver.gotErr != nil {
		t.Fatalf("expected active context, got err=%v", resolver.gotErr)
	}
	if html == "" {
		t.Fatal("expected non-empty compiled HTML")
	}
}

func TestCompileNodePreviewAllowsPreviewModeWorkflowRefs(t *testing.T) {
	nodeJSON := []byte(`{"id":"btn-1","type":"core.button","props":{"text":"打开弹窗","advanced":{"workflow":{"rules":[{"trigger":{"type":"click","block":true},"actions":[{"type":"openDialog","target":"dlg-outside"}]}]}}}}`)
	html, _, err := CompileNodePreview(context.Background(), nodeJSON, "proj-1", "/page", "zh-CN", nil)
	if err != nil {
		t.Fatalf("CompileNodePreview should tolerate cross-node workflow refs in preview mode, got: %v", err)
	}
	if !strings.Contains(html, `data-wb-wf-preview="1"`) {
		t.Fatalf("expected preview workflow marker data-wb-wf-preview=\"1\", got:\n%s", html)
	}
}
