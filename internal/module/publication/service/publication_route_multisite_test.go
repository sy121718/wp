package pubservice_test

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	pubdto "go_wp/internal/module/publication/dto"
	pubmodel "go_wp/internal/module/publication/model"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestMultiSiteSamePathIsolation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := pubservice.NewService(db)
	ctx := context.Background()

	projectID := "91111111-1111-4111-8111-111111111111"
	siteA := "92222222-2222-4222-8222-222222222221"
	siteB := "92222222-2222-4222-8222-222222222222"
	pageA := "93333333-3333-4333-8333-333333333331"
	pageB := "93333333-3333-4333-8333-333333333332"
	artA := "94444444-4444-4444-8444-444444444441"
	artB := "94444444-4444-4444-8444-444444444442"

	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, 'dual-site', '{}'::jsonb, NOW(), NOW())`, projectID).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
	for _, s := range []struct {
		id, code string
		def      bool
	}{
		{siteA, "site-a", true},
		{siteB, "site-b", false},
	} {
		if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default)
			VALUES (?, ?, ?, ?, 'draft', ?)`, s.id, projectID, s.code, s.code, s.def).Error; err != nil {
			t.Fatalf("造站点 %s 失败: %v", s.code, err)
		}
	}
	for _, p := range []struct {
		id, siteID, path string
	}{
		{pageA, siteA, "/about"},
		{pageB, siteB, "/about"},
	} {
		if err := db.Exec(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document,
			draft_version, stale, create_time, update_time)
			VALUES (?, ?, ?, 'home', 'none', ?, '{"root":[]}'::jsonb, 1, false, NOW(), NOW())`,
			p.id, projectID, p.siteID, p.path).Error; err != nil {
			t.Fatalf("造页面 %s 失败: %v", p.id, err)
		}
	}

	readRoute := func(siteID, path string) *pubmodel.RouteEntity {
		t.Helper()
		var row pubmodel.RouteEntity
		err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
			return tx.Where("project_id = ? AND site_id = ? AND path = ?", projectID, siteID, path).First(&row).Error
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			t.Fatalf("读取路由 (%s, %s) 失败: %v", siteID, path, err)
		}
		return &row
	}

	// 1. ReservePath / ReservePathTx 双站同路径预占 + 空 SiteID 拒绝
	if err := db.Transaction(func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if err := svc.ReservePathTx(ctx, tx, &pubdto.ReserveReq{
			ProjectID: projectID, Path: "/shared", PageID: pageA,
		}); err == nil {
			t.Fatalf("ReservePathTx 缺少 SiteID 应返回错误")
		}
		if err := svc.ReservePathTx(ctx, tx, &pubdto.ReserveReq{
			ProjectID: projectID, SiteID: siteA, Path: "/shared", PageID: pageA,
		}); err != nil {
			return err
		}
		return svc.ReservePathTx(ctx, tx, &pubdto.ReserveReq{
			ProjectID: projectID, SiteID: siteB, Path: "/shared", PageID: pageB,
		})
	}); err != nil {
		t.Fatalf("双站同路径 ReservePathTx 失败: %v", err)
	}
	if err := svc.ReservePath(ctx, &pubdto.ReserveReq{
		ProjectID: projectID, SiteID: siteA, Path: "/reserved", PageID: pageA,
	}); err != nil {
		t.Fatalf("siteA ReservePath 失败: %v", err)
	}
	if err := svc.ReservePath(ctx, &pubdto.ReserveReq{
		ProjectID: projectID, SiteID: siteB, Path: "/reserved", PageID: pageB,
	}); err != nil {
		t.Fatalf("siteB ReservePath 失败: %v", err)
	}

	// 2. RenameReserved 只改 siteA，不影响 siteB
	if err := svc.RenameReserved(ctx, &pubdto.RenameReservedReq{
		ProjectID: projectID, SiteID: siteA, PageID: pageA,
		OldPath: "/reserved", NewPath: "/reserved-a", OnlyReserved: true,
	}); err != nil {
		t.Fatalf("siteA RenameReserved 失败: %v", err)
	}
	if readRoute(siteA, "/reserved") != nil || readRoute(siteA, "/reserved-a") == nil {
		t.Fatalf("siteA 预占路由未按预期重命名")
	}
	if r := readRoute(siteB, "/reserved"); r == nil || r.PageID == nil || *r.PageID != pageB {
		t.Fatalf("siteB 预占路由被误伤: %+v", r)
	}

	// 3. Activate + RouteOwnersForSiteTx + Redirect 双站隔离
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteA, Path: "/about", PageID: pageA, ArtifactID: artA,
	}); err != nil {
		t.Fatalf("siteA Activate 失败: %v", err)
	}
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteB, Path: "/about", PageID: pageB, ArtifactID: artB,
	}); err != nil {
		t.Fatalf("siteB Activate 失败: %v", err)
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		ownersA, err := svc.RouteOwnersForSiteTx(ctx, tx, projectID, siteA, []string{"/about"})
		if err != nil {
			return err
		}
		if ownersA["/about"] == nil || ownersA["/about"].SiteID != siteA || ownersA["/about"].PageID == nil || *ownersA["/about"].PageID != pageA {
			t.Fatalf("RouteOwnersForSiteTx(siteA) 返回异常: %+v", ownersA["/about"])
		}
		ownersAll, err := svc.RouteOwnersTx(ctx, tx, projectID, []string{"/about"})
		if err != nil {
			return err
		}
		if ownersAll["/about"] == nil || ownersAll["/about"].SiteID == "" {
			t.Fatalf("RouteOwnersTx 未填充 SiteID: %+v", ownersAll["/about"])
		}
		return nil
	}); err != nil {
		t.Fatalf("校验 RouteOwners* 失败: %v", err)
	}

	if _, err := svc.Redirect(ctx, &pubdto.RedirectReq{
		ProjectID: projectID, SiteID: siteA, OldPath: "/about", PageID: pageA, ArtifactID: artA,
	}); err != nil {
		t.Fatalf("siteA Redirect 失败: %v", err)
	}
	if r := readRoute(siteA, "/about"); r == nil || r.RouteKind != pubmodel.RouteRedirect {
		t.Fatalf("siteA /about 应变为 redirect，实际: %+v", r)
	}
	if r := readRoute(siteB, "/about"); r == nil || r.RouteKind != pubmodel.RouteActive {
		t.Fatalf("siteB /about 被误伤，应保持 active，实际: %+v", r)
	}

	readRedirectTarget := func(siteID, path string) string {
		t.Helper()
		var target string
		err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
			return tx.Raw(`SELECT redirect_target FROM page_routes WHERE project_id = ? AND site_id = ? AND path = ?`,
				projectID, siteID, path).Scan(&target).Error
		})
		if err != nil {
			t.Fatalf("读取 redirect_target (%s, %s) 失败: %v", siteID, path, err)
		}
		return target
	}

	// 4. MovePageRouteForSiteTx & RetargetRedirectsForSiteTx 双站隔离
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE page_routes SET redirect_target = '/target' WHERE project_id = ? AND site_id IN (?, ?) AND path = '/about'`,
			projectID, siteA, siteB).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE page_routes SET route_kind = 'redirect' WHERE project_id = ? AND site_id = ? AND path = '/about'`,
			projectID, siteB).Error; err != nil {
			return err
		}
		if err := svc.RetargetRedirectsForSiteTx(ctx, tx, projectID, siteA, map[string]string{"/target": "/target-a"}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("RetargetRedirectsForSiteTx 失败: %v", err)
	}
	if got := readRedirectTarget(siteA, "/about"); got != "/target-a" {
		t.Fatalf("siteA redirect_target 未更新: %q", got)
	}
	if got := readRedirectTarget(siteB, "/about"); got != "/target" {
		t.Fatalf("siteB redirect_target 被误伤: %q", got)
	}

	// 恢复 /move 为 active 测 MovePageRouteForSiteTx & DeactivateBatchForSiteTx
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteA, Path: "/move", PageID: pageA, ArtifactID: artA,
	}); err != nil {
		t.Fatalf("siteA Activate /move 失败: %v", err)
	}
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteB, Path: "/move", PageID: pageB, ArtifactID: artB,
	}); err != nil {
		t.Fatalf("siteB Activate /move 失败: %v", err)
	}
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return svc.MovePageRouteForSiteTx(ctx, tx, projectID, siteA, "/move", "/moved-a", pageA)
	}); err != nil {
		t.Fatalf("MovePageRouteForSiteTx 失败: %v", err)
	}
	if readRoute(siteA, "/move") != nil || readRoute(siteA, "/moved-a") == nil {
		t.Fatalf("siteA /move 未迁移到 /moved-a")
	}
	if readRoute(siteB, "/move") == nil {
		t.Fatalf("siteB /move 被误伤")
	}

	// 5. DeactivateBatchForSiteTx / Deactivate 只撤 siteA，不伤 siteB
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return svc.DeactivateBatchForSiteTx(ctx, tx, projectID, siteA, []string{"/moved-a"}, pageA, "")
	}); err != nil {
		t.Fatalf("DeactivateBatchForSiteTx 失败: %v", err)
	}
	if readRoute(siteA, "/moved-a") != nil {
		t.Fatalf("siteA /moved-a 应已撤下")
	}
	if readRoute(siteB, "/move") == nil {
		t.Fatalf("siteB /move 被 DeactivateBatchForSiteTx 误伤")
	}
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteA, Path: "/same", PageID: pageA, ArtifactID: artA,
	}); err != nil {
		t.Fatalf("siteA Activate /same 失败: %v", err)
	}
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{
		ProjectID: projectID, SiteID: siteB, Path: "/same", PageID: pageB, ArtifactID: artB,
	}); err != nil {
		t.Fatalf("siteB Activate /same 失败: %v", err)
	}
	if err := svc.Deactivate(ctx, &pubdto.DeactivateReq{
		ProjectID: projectID, SiteID: siteA, Path: "/same", PageID: pageA,
	}); err != nil {
		t.Fatalf("siteA Deactivate 失败: %v", err)
	}
	if readRoute(siteA, "/same") != nil {
		t.Fatalf("siteA /same 应已撤下")
	}
	if readRoute(siteB, "/same") == nil {
		t.Fatalf("siteB /same 被 Deactivate 误伤")
	}

	// 6. BUG-463: ReservePath / Activate / Redirect 空 SiteID 拒绝
	if err := svc.ReservePath(ctx, &pubdto.ReserveReq{ProjectID: projectID, Path: "/no-site", PageID: pageA}); err == nil {
		t.Fatalf("ReservePath 缺少 SiteID 应返回错误")
	}
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{ProjectID: projectID, Path: "/no-site", PageID: pageA, ArtifactID: artA}); err == nil {
		t.Fatalf("Activate 缺少 SiteID 应返回错误")
	}
	if _, err := svc.Redirect(ctx, &pubdto.RedirectReq{ProjectID: projectID, OldPath: "/no-site", PageID: pageA}); err == nil {
		t.Fatalf("Redirect 缺少 SiteID 应返回错误")
	}

	// 7. BUG-310: ListActiveRoutesBySite 隔离同路径多站点
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{ProjectID: projectID, SiteID: siteA, Path: "/dup", PageID: pageA, ArtifactID: artA}); err != nil {
		t.Fatalf("siteA Activate /dup 失败: %v", err)
	}
	if _, err := svc.Activate(ctx, &pubdto.ActivateReq{ProjectID: projectID, SiteID: siteB, Path: "/dup", PageID: pageB, ArtifactID: artB}); err != nil {
		t.Fatalf("siteB Activate /dup 失败: %v", err)
	}
	activeA, err := svc.ListActiveRoutesBySite(ctx, projectID, siteA)
	if err != nil {
		t.Fatalf("ListActiveRoutesBySite(siteA) 失败: %v", err)
	}
	foundDupA := false
	for _, r := range activeA {
		if r.SiteID != siteA {
			t.Fatalf("ListActiveRoutesBySite(siteA) 混入其他站点路由: %+v", r)
		}
		if r.Path == "/dup" {
			if r.PageID != pageA {
				t.Fatalf("siteA /dup 归属错误: %+v", r)
			}
			foundDupA = true
		}
	}
	if !foundDupA {
		t.Fatalf("ListActiveRoutesBySite(siteA) 缺少 /dup: %+v", activeA)
	}

	// 8. BUG-311: RetargetRedirectsForSiteTx 链式与交换迁移不产生二次覆盖
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		rows := []struct {
			path, target string
		}{
			{"/old-chain-a", "/a"},
			{"/old-chain-b", "/b"},
			{"/old-swap-x", "/x"},
			{"/old-swap-y", "/y"},
		}
		for _, r := range rows {
			if err := tx.Exec(`INSERT INTO page_routes (project_id, site_id, path, page_id, route_kind, redirect_target, update_time)
				VALUES (?, ?, ?, ?, 'redirect', ?, NOW())`, projectID, siteA, r.path, pageA, r.target).Error; err != nil {
				return err
			}
		}
		return svc.RetargetRedirectsForSiteTx(ctx, tx, projectID, siteA, map[string]string{
			"/a": "/b",
			"/b": "/c",
			"/x": "/y",
			"/y": "/x",
		})
	}); err != nil {
		t.Fatalf("RetargetRedirectsForSiteTx 链式/交换测试失败: %v", err)
	}
	wantTargets := map[string]string{
		"/old-chain-a": "/b",
		"/old-chain-b": "/c",
		"/old-swap-x":  "/y",
		"/old-swap-y":  "/x",
	}
	for path, want := range wantTargets {
		if got := readRedirectTarget(siteA, path); got != want {
			t.Fatalf("redirect_target (%s) = %q，期望 %q", path, got, want)
		}
	}
}
