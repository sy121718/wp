package unit

import (
	"context"
	"testing"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// 页面构建必须把主体实体登记成 l10n 依赖：译文生效时才可能精准失效这一页。
func TestPageRegistersL10nDependency(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()

	pageID := createPage(t, svc, projectID, "/l10n", pageDocument).ID
	buildAndPublish(t, svc, pageID)

	key := publish.L10nKey(l10n.EntityPage, pageID).Key
	assertDependencyRow(t, db, pageID, publish.DepKindL10n, key)

	ids, err := svc.MarkStaleByDependency(ctx, publish.DepKindL10n, key)
	if err != nil {
		t.Fatalf("按 l10n 依赖标记失败: %v", err)
	}
	if len(ids) != 1 || ids[0] != pageID {
		t.Fatalf("受影响页面应只有 %s，实际 %v", pageID, ids)
	}
	if !pageStale(t, db, pageID) {
		t.Fatalf("l10n 依赖命中后页面应 stale=true")
	}
	// 依赖事实保留：同一依赖再标一次仍命中同一页（与其它依赖类型同语义）。
	again, err := svc.MarkStaleByDependency(ctx, publish.DepKindL10n, key)
	if err != nil {
		t.Fatalf("重复标记失败: %v", err)
	}
	if len(again) != 1 || again[0] != pageID {
		t.Fatalf("重复标记应仍只命中 %s，实际 %v", pageID, again)
	}
}
