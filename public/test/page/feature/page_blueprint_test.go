package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintservice "go_wp/internal/module/blueprint/service"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
)

const blueprintDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"bp-node-1","type":"core.text","props":{"text":"FROM-BLUEPRINT"}}]}`

func TestPageCreateFromBlueprint(t *testing.T) {
	db, pageSvc, projectID := newPageService(t)
	ctx := context.Background()
	bpSvc := blueprintservice.NewService(db)
	injectable, ok := pageSvc.(interface {
		Link(pageservice.PageLinkDeps)
	})
	if !ok {
		t.Fatalf("page service 应提供 Link 注入点")
	}
	injectable.Link(pageservice.PageLinkDeps{Blueprints: bpSvc})

	bp, err := bpSvc.Create(ctx, &blueprintdto.CreateReq{
		Name: "落地页骨架", Kind: "page", DraftDocument: json.RawMessage(blueprintDocument),
	})
	if err != nil {
		t.Fatalf("创建蓝图失败: %v", err)
	}

	var siteID string
	if err := db.Raw(`SELECT id FROM sites WHERE project_id = ? AND is_default = true`, projectID).Scan(&siteID).Error; err != nil || siteID == "" {
		t.Fatalf("查询测试工程默认站点失败: siteID=%q err=%v", siteID, err)
	}

	created, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/from-blueprint", BlueprintID: bp.ID,
	})
	if err != nil {
		t.Fatalf("从蓝图建页失败: %v", err)
	}
	detail, err := pageSvc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: created.ID})
	if err != nil {
		t.Fatalf("查询新页面失败: %v", err)
	}
	if !strings.Contains(string(detail.DraftDocument), "FROM-BLUEPRINT") {
		t.Fatalf("页面文档应来自蓝图，实际: %s", string(detail.DraftDocument)[:min(len(detail.DraftDocument), 200)])
	}

	if strings.Contains(string(detail.DraftDocument), "bp-node-1") {
		t.Fatalf("蓝图节点 ID 应被重生成，实际文档: %s", string(detail.DraftDocument))
	}
}

func TestPageCreateWithoutBlueprintInitializesBlankDocument(t *testing.T) {
	db, pageSvc, projectID := newPageService(t)
	ctx := context.Background()
	req := &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none", DraftPath: "/no-doc",
	}
	created, err := pageSvc.Create(ctx, req)
	if err != nil {
		t.Fatalf("未传蓝图和文档时应初始化空白画布，得到 %v", err)
	}
	detail, err := pageSvc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: created.ID})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Settings struct {
			Layout struct {
				Mode string `json:"mode"`
			} `json:"layout"`
		} `json:"settings"`
		Root []json.RawMessage `json:"root"`
	}
	if err := json.Unmarshal(detail.DraftDocument, &doc); err != nil || doc.Settings.Layout.Mode != "full" || doc.Root == nil || len(doc.Root) != 0 || detail.DraftVersion != 1 {
		t.Fatalf("初始版本或空白画布不正确，版本 %d，文档 %s，错误 %v", detail.DraftVersion, detail.DraftDocument, err)
	}
	req.DraftPath = "/invalid-doc"
	req.DraftDocument = json.RawMessage("{")
	if _, err := pageSvc.Create(ctx, req); err == nil || !strings.Contains(err.Error(), pageenums.ErrInvalidDocument) {
		t.Fatalf("显式传入损坏文档必须拒绝，得到 %v", err)
	}
}

func TestPageCreateFromBlueprintWithoutPortFails(t *testing.T) {
	db, pageSvc, projectID := newPageService(t)
	ctx := context.Background()

	if _, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/bp-missing", BlueprintID: "00000000-0000-0000-0000-000000000001",
	}); err == nil || !strings.Contains(err.Error(), pageenums.ErrBlueprintUnavailable) {
		t.Fatalf("未注入蓝图端口时应返回 %s，实际: %v", pageenums.ErrBlueprintUnavailable, err)
	}
}
