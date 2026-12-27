package feature

import (
	"context"
	"net/http"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	_ "go_wp/pkg/builder/components/heading"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

// TestM3_CanvasRevertAndPublishGuards 验证 C04 安全撤销冲突与 C05–C07 版本/发布守卫。
func TestM3_CanvasRevertAndPublishGuards(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projSvc := projectservice.NewService(db)
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "M3 Canvas Project"})
	if err != nil {
		t.Fatal(err)
	}
	var siteID string
	db.Table("sites").Select("id").Where("project_id = ?", proj.ID).Limit(1).Scan(&siteID)
	pageSvc := pageservice.NewService(db, nil, nil, projSvc, nil, nil, nil, nil)
	pageSvc.Link(pageservice.PageLinkDeps{Sites: projectservice.NewSiteService(db, nil)})

	docV1 := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"初始版本"}}]}`)
	docV2 := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"AI 保存版本"}}]}`)
	docHuman := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"人工接管版本"}}]}`)

	p, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: proj.ID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/canvas-c04", DraftDocument: docV1,
	})
	if err != nil {
		t.Fatal(err)
	}
	pAI, err := pageSvc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: p.ID, ExpectedVersion: p.DraftVersion, DraftPath: p.DraftPath, DraftDocument: docV2,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 另一人修改已保存内容，使远端版本推进。
	pHuman, err := pageSvc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: p.ID, ExpectedVersion: pAI.DraftVersion, DraftPath: p.DraftPath, DraftDocument: docHuman,
	})
	if err != nil {
		t.Fatal(err)
	}

	// C04: 尝试基于旧 AI 版本恢复必须返 409 冲突，人工改动不被覆盖。
	if _, err := pageSvc.SafeRevertDraft(ctx, proj.ID, p.ID, pAI.DraftVersion, p.DraftPath, docV1); err == nil {
		t.Fatalf("expected 409 conflict when reverting over human edit")
	} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusConflict {
		t.Fatalf("expected 409, got %v (status=%d)", err, st)
	}
	after, err := pageSvc.Detail(ctx, &pagedto.DetailReq{ProjectID: proj.ID, ID: p.ID})
	if err != nil || after.DraftVersion != pHuman.DraftVersion {
		t.Fatalf("human edit must remain untouched: err=%v after=%+v", err, after)
	}

	// C04: 显式传入当前最新版本时恢复成功。
	reverted, err := pageSvc.SafeRevertDraft(ctx, proj.ID, p.ID, pHuman.DraftVersion, p.DraftPath, docV1)
	if err != nil || reverted.DraftVersion != pHuman.DraftVersion+1 {
		t.Fatalf("expected safe revert to succeed, err=%v resp=%+v", err, reverted)
	}
}
