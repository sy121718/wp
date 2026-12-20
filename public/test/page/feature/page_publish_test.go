package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/publish"

	"github.com/google/uuid"
)

const docV2 = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"你好"}}]}`

const docAlpha = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"Alpha页面"}}]}`

const docBeta = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"Beta页面"}}]}`

func TestPagePublishLifecycle(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()

	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建 Page 失败: %v", err)
	}

	built, err := svc.Build(ctx, &pagedto.BuildReq{ID: created.ID})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if built.Status != "ready" || built.StagedHash == "" {
		t.Fatalf("构建后应 ready: %+v", built)
	}

	published, err := svc.Publish(ctx, &pagedto.PublishReq{ID: created.ID})
	if err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	if published.ActiveHash != built.StagedHash || published.Status != "published" {
		t.Fatalf("发布结果错误: %+v", published)
	}
	var routeKind, activeArtifact string
	db.Raw(`SELECT route_kind FROM page_routes WHERE project_id = ? AND path = ?`, projectID, "/about").Scan(&routeKind)
	db.Raw(`SELECT active_artifact_id FROM pages WHERE id = ?`, created.ID).Scan(&activeArtifact)
	if routeKind != pubmodel.RouteActive || activeArtifact == "" {
		t.Fatalf("发布后路由与指针错误: kind=%s active=%s", routeKind, activeArtifact)
	}

	saved, err := svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: created.ID, ExpectedVersion: created.DraftVersion,
		DraftPath: "/about", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("保存 v2 失败: %v", err)
	}
	built2, err := svc.Build(ctx, &pagedto.BuildReq{ID: created.ID})
	if err != nil {
		t.Fatalf("构建 v2 失败: %v", err)
	}
	if _, err = svc.Publish(ctx, &pagedto.PublishReq{ID: created.ID}); err != nil {
		t.Fatalf("发布 v2 失败: %v", err)
	}

	rolledBack, err := svc.Rollback(ctx, &pagedto.RollbackReq{ID: created.ID, TargetHash: built.StagedHash})
	if err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	if rolledBack.ActiveHash != built.StagedHash || rolledBack.ActiveHash == built2.StagedHash {
		t.Fatalf("回滚目标错误: %+v", rolledBack)
	}

	if _, err = svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: created.ID, ExpectedVersion: saved.DraftVersion - 1,
		DraftPath: "/about", DraftDocument: json.RawMessage(pageDocument),
	}); err == nil || err.Error() != pageenums.ErrDraftVersionConflict {
		t.Fatalf("旧版本保存应被拒绝: %v", err)
	}

	moved, err := svc.UpdateURL(ctx, &pagedto.UpdateURLReq{ID: created.ID, NewPath: "/about-us/", WithRedirect: false})
	if err != nil {
		t.Fatalf("URL 更新失败: %v", err)
	}
	if moved.OldPath != "/about" || moved.DraftPath != "/about-us" {
		t.Fatalf("URL 结果错误: %+v", moved)
	}
	detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: created.ID})
	if err != nil || detail.DraftPath != "/about-us" || detail.ActivePath == nil || *detail.ActivePath != "/about-us" {
		t.Fatalf("改 URL 后详情错误: %+v err=%v", detail, err)
	}
}

func createAndPublishForSite(t *testing.T, svc pagecontract.PageService, projectID, siteID, path, doc string) *pagedto.PageResp {
	t.Helper()
	ctx := context.Background()
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: path, DraftDocument: json.RawMessage(doc),
	})
	if err != nil {
		t.Fatalf("创建 Page(%s) 失败: %v", path, err)
	}
	if _, err = svc.Build(ctx, &pagedto.BuildReq{ID: created.ID}); err != nil {
		t.Fatalf("构建 Page(%s) 失败: %v", path, err)
	}
	if _, err = svc.Publish(ctx, &pagedto.PublishReq{ID: created.ID}); err != nil {
		t.Fatalf("发布 Page(%s) 失败: %v", path, err)
	}
	return created
}

func TestPageUpdateURLBindsArtifactRowUUID(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	created := createAndPublishForSite(t, svc, projectID, siteID, "/about", docV2)

	moved, err := svc.UpdateURL(ctx, &pagedto.UpdateURLReq{ID: created.ID, NewPath: "/about-us", WithRedirect: false})
	if err != nil {
		t.Fatalf("URL 更新失败: %v", err)
	}

	var routeArtifactID string
	if err := db.Raw(`SELECT artifact_id FROM page_routes WHERE project_id = ? AND path = ?`,
		projectID, "/about-us").Scan(&routeArtifactID).Error; err != nil || routeArtifactID == "" {
		t.Fatalf("读取路由 artifact_id 失败: %q err=%v", routeArtifactID, err)
	}
	if _, perr := uuid.Parse(routeArtifactID); perr != nil {
		t.Fatalf("路由 artifact_id 应为合法 uuid，实际: %q (%v)", routeArtifactID, perr)
	}

	var rowID string
	if err := db.Raw(`SELECT id FROM page_artifacts WHERE page_id = ? AND artifact_hash = ?`,
		created.ID, moved.ActiveHash).Scan(&rowID).Error; err != nil {
		t.Fatalf("查询产物行失败: %v", err)
	}
	if rowID == "" || rowID != routeArtifactID {
		t.Fatalf("路由应绑定产物行 ID: route=%s artifactRow=%s", routeArtifactID, rowID)
	}
}

func TestPageUpdateURLRejectsOccupiedPath(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	pageA := createAndPublishForSite(t, svc, projectID, siteID, "/a", docAlpha)
	createAndPublishForSite(t, svc, projectID, siteID, "/b", docBeta)

	if _, err := svc.UpdateURL(ctx, &pagedto.UpdateURLReq{ID: pageA.ID, NewPath: "/b", WithRedirect: false}); err == nil ||
		!strings.Contains(err.Error(), pageenums.ErrPathOccupied) {
		t.Fatalf("新路径被他人占用应被拒绝: %v", err)
	}

	activeDir, serr := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if serr != nil {
		t.Fatal(serr)
	}
	data, rerr := os.ReadFile(filepath.Join(activeDir, "b", "index.html"))
	if rerr != nil || !strings.Contains(string(data), "Beta页面") {
		t.Fatalf("FS 应保持 B 的激活产物: %v %q", rerr, data)
	}

	row := db.Table("page_routes").Select("route_kind", "page_id").
		Where("project_id = ? AND path = ?", projectID, "/b").Row()
	var kind string
	var ownerID *string
	if err := row.Scan(&kind, &ownerID); err != nil {
		t.Fatalf("读取路由归属失败: %v", err)
	}
	if kind != pubmodel.RouteActive || ownerID == nil {
		t.Fatalf("/b 路由应保持 active: kind=%s owner=%v", kind, ownerID)
	}
	detailB, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: *ownerID})
	if err != nil || detailB.DraftPath != "/b" {
		t.Fatalf("占用者页面详情错误: %+v err=%v", detailB, err)
	}

	detailA, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: pageA.ID})
	if err != nil || detailA.DraftPath != "/a" {
		t.Fatalf("被拒绝方草稿路径不应迁移: %+v err=%v", detailA, err)
	}
}
