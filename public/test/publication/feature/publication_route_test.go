package feature

import (
	"context"
	"strings"
	"testing"

	pubdto "go_wp/internal/module/publication/dto"
	pubenums "go_wp/internal/module/publication/enums"
	pubmodel "go_wp/internal/module/publication/model"
	pubservice "go_wp/internal/module/publication/service"

	"go_wp/public/test/support"
)

const (
	projectID = "cccccccc-0000-0000-0000-000000000001"
	siteID    = "cccccccc-0000-0000-0000-000000000011"
	pageID    = "dddddddd-0000-0000-0000-000000000001"

	otherPageID = "dddddddd-0000-0000-0000-000000000002"

	missingPageID = "ffffffff-0000-0000-0000-000000000009"

	artifactUUID         = "11111111-1111-1111-1111-111111111101"
	redirectArtifactUUID = "11111111-1111-1111-1111-111111111102"
	pendingArtifactUUID  = "11111111-1111-1111-1111-111111111103"
)

func newPublicationService(t *testing.T) *pubservice.Service {
	t.Helper()

	db := support.NewMigratedPGTestDB(t)

	if err := db.Exec("INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, '站点', '{}', NOW(), NOW())", projectID).Error; err != nil {
		t.Fatalf("准备工程失败: %v", err)
	}
	if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default, appearance, settings, default_lang, enabled_langs, config_version, create_time, update_time)
		VALUES (?, ?, 'default', '默认站', 'active', true, '{}', '{}', 'zh-CN', '{"zh-CN"}', 1, NOW(), NOW())`, siteID, projectID).Error; err != nil {
		t.Fatalf("准备默认站点失败: %v", err)
	}
	return pubservice.NewService(db)
}

func seedReservedRoute(t *testing.T, svc *pubservice.Service, path, pageID string) {
	t.Helper()
	ctx := context.Background()
	if err := svc.Model().RouteDB(ctx).Exec(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, input_version, excluded_langs, create_time, update_time)
		VALUES (?, ?, ?, 'home', 'none', ?, '{}'::jsonb, 1, false, 0, '{}', NOW(), NOW()) ON CONFLICT (id) DO NOTHING`, pageID, projectID, siteID, path).Error; err != nil {
		t.Fatalf("准备测试页面失败: %v", err)
	}
	if err := svc.Model().RouteDB(ctx).Create(&pubmodel.RouteEntity{
		ProjectID: projectID, SiteID: siteID, Path: path, PageID: strPtr(pageID),
		RouteKind: pubmodel.RouteReserved, UpdatedAt: timeNow(),
	}).Error; err != nil {
		t.Fatalf("准备 reserved 占用失败: %v", err)
	}
}

func TestPublicationActivateAndDeactivate(t *testing.T) {
	svc := newPublicationService(t)
	ctx := context.Background()
	seedReservedRoute(t, svc, "/about", pageID)

	route, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteID, Path: "/about/", PageID: pageID, ArtifactID: artifactUUID,
	})
	if err != nil {
		t.Fatalf("激活失败: %v", err)
	}
	if route.RouteKind != pubmodel.RouteActive || route.ArtifactID == nil || *route.ArtifactID != artifactUUID {
		t.Fatalf("激活后路由状态错误: %+v", route)
	}
	var committed int64
	checkDB(ctx, t, svc, "publication_receipts", "receipt_state = ?", pubmodel.ReceiptCommitted, &committed)
	if committed != 1 {
		t.Fatalf("应有 1 条 committed 回执: %d", committed)
	}

	if err = svc.Deactivate(ctx, &pubdto.DeactivateReq{ProjectID: projectID, SiteID: siteID, Path: "/about"}); err != nil {
		t.Fatalf("取消激活失败: %v", err)
	}
	var remaining int64
	checkDB(ctx, t, svc, "page_routes", "path = ?", "/about", &remaining)
	if remaining != 0 {
		t.Fatalf("取消激活后路由应删除: %d", remaining)
	}
}

func TestPublicationActivateRejectsForeignRoute(t *testing.T) {
	svc := newPublicationService(t)
	ctx := context.Background()
	seedReservedRoute(t, svc, "/taken", otherPageID)

	_, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteID, Path: "/taken", PageID: pageID, ArtifactID: artifactUUID,
	})
	if err == nil || !strings.Contains(err.Error(), pubenums.ErrRouteOccupied) {
		t.Fatalf("他人占用应被拒绝: %v", err)
	}
	var rolledBack int64
	checkDB(ctx, t, svc, "publication_receipts", "receipt_state = ?", pubmodel.ReceiptRolledBack, &rolledBack)
	if rolledBack != 1 {
		t.Fatalf("路由事务失败后 pending 回执应补偿为 rolled_back: %d", rolledBack)
	}
	var pending int64
	checkDB(ctx, t, svc, "publication_receipts", "receipt_state = ?", pubmodel.ReceiptPending, &pending)
	if pending != 0 {
		t.Fatalf("不应残留 pending 回执: %d", pending)
	}

	route, gerr := svc.Model().GetRoute(ctx, projectID, "/taken")
	if gerr != nil || route.RouteKind != pubmodel.RouteReserved || route.PageID == nil || *route.PageID != otherPageID {
		t.Fatalf("原占用应保持不变: %+v err=%v", route, gerr)
	}
}

func TestPublicationRenameReservedConflict(t *testing.T) {
	svc := newPublicationService(t)
	ctx := context.Background()
	seedReservedRoute(t, svc, "/old", pageID)
	seedReservedRoute(t, svc, "/new", otherPageID)

	err := svc.RenameReserved(ctx, &pubdto.RenameReservedReq{
		ProjectID: projectID, SiteID: siteID, PageID: pageID, OldPath: "/old", NewPath: "/new",
	})
	if err == nil || !strings.Contains(err.Error(), pubenums.ErrRouteOccupied) {
		t.Fatalf("新路径被他人占用时应返回 ErrRouteTaken: %v", err)
	}
	route, gerr := svc.Model().GetRoute(ctx, projectID, "/old")
	if gerr != nil || route.RouteKind != pubmodel.RouteReserved || route.PageID == nil || *route.PageID != pageID {
		t.Fatalf("改名失败后原占用应保持不变: %+v err=%v", route, gerr)
	}
}

func TestPublicationRedirectAndNotFound(t *testing.T) {
	svc := newPublicationService(t)
	ctx := context.Background()
	seedReservedRoute(t, svc, "/old", pageID)

	route, err := svc.Redirect(ctx, &pubdto.RedirectReq{
		ProjectID: projectID, SiteID: siteID, OldPath: "/old", PageID: pageID, ArtifactID: redirectArtifactUUID,
	})
	if err != nil {
		t.Fatalf("重定向标记失败: %v", err)
	}
	if route.RouteKind != pubmodel.RouteRedirect {
		t.Fatalf("旧路径应为 redirect: %+v", route)
	}
	if err := svc.Model().RouteDB(ctx).Exec(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, input_version, excluded_langs, create_time, update_time)
		VALUES (?, ?, ?, 'home', 'none', '/missing', '{}'::jsonb, 1, false, 0, '{}', NOW(), NOW()) ON CONFLICT (id) DO NOTHING`, missingPageID, projectID, siteID).Error; err != nil {
		t.Fatalf("准备 missingPage 失败: %v", err)
	}
	if _, err = svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteID, Path: "/missing", PageID: missingPageID, ArtifactID: artifactUUID,
	}); err != nil {
		t.Fatalf("幂等激活应成功建立占用: %v", err)
	}
}

func TestPublicationPendingReceiptRollback(t *testing.T) {
	svc := newPublicationService(t)
	ctx := context.Background()
	seedReservedRoute(t, svc, "/pending", pageID)

	if err := svc.Model().ReceiptDB(ctx).Create(&pubmodel.ReceiptEntity{
		SourceType: "page", SourceID: pageID,
		Action: "activate", Path: "/pending", ToArtifact: strPtr(pendingArtifactUUID),
		ReceiptState: pubmodel.ReceiptPending,
		ReceiptData:  []byte(`{}`), CreateTime: timeNow(),
	}).Error; err != nil {
		t.Fatalf("制造 pending 回执失败: %v", err)
	}
	count, err := svc.RollbackReceipts(ctx)
	if err != nil || count != 1 {
		t.Fatalf("恢复应处理 1 条回执: count=%d err=%v", count, err)
	}
	pending, err := svc.Model().ListPendingReceipts(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("恢复后不应再有 pending: %+v err=%v", pending, err)
	}
}

func TestRenameForeignReservationKeepsActiveTarget(t *testing.T) {
	svc := newPublicationService(t)
	ctx := context.Background()
	seedReservedRoute(t, svc, "/live", pageID)
	seedReservedRoute(t, svc, "/foreign", otherPageID)
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{ProjectID: projectID, SiteID: siteID, PageID: pageID, ArtifactID: artifactUUID, Path: "/live"}); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{"", siteID} {
		for _, only := range []bool{false, true} {
			req := &pubdto.RenameReservedReq{ProjectID: projectID, SiteID: sid, PageID: pageID, OldPath: "/foreign", NewPath: "/live", OnlyReserved: only}
			if err := svc.RenameReserved(ctx, req); err == nil {
				t.Fatal("不允许借用其他页面的预占路由")
			}
			live, err := svc.Model().GetRouteForSite(ctx, projectID, siteID, "/live")
			if err != nil || live.RouteKind != pubmodel.RouteActive || live.ArtifactID == nil || *live.ArtifactID != artifactUUID || live.PageID == nil || *live.PageID != pageID {
				t.Fatalf("目标路由被改变 %+v %v", live, err)
			}
			src, err := svc.Model().GetRouteForSite(ctx, projectID, siteID, "/foreign")
			if err != nil || src.RouteKind != pubmodel.RouteReserved || src.PageID == nil || *src.PageID != otherPageID {
				t.Fatalf("源路由被改变 %+v %v", src, err)
			}
		}
	}
}
