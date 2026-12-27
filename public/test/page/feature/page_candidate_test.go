package feature

import (
	"context"
	"errors"
	"strings"
	"testing"

	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintservice "go_wp/internal/module/blueprint/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	_ "go_wp/pkg/builder/components/imagecarousel"
	json "go_wp/pkg/jsonx"
)

const invalidCarousel = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hero","type":"core.imagecarousel","props":{"items":[{"url":"/assets/banner.jpg"}]}}]}`

func TestCandidateRejectsInvalidCarouselAtItsNode(t *testing.T) {
	_, service, projectID := newPageService(t)
	svc := service.(*pageservice.Service)
	ctx := context.Background()
	doc := json.RawMessage(invalidCarousel)
	res, err := svc.ValidateCandidate(ctx, &pagedto.ValidateCandidateReq{ProjectID: projectID, DraftPath: "/preview", Document: doc})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(ctx, &pagedto.CreateReq{ProjectID: projectID, Kind: "home", DraftPath: "/preview", DraftDocument: doc})
	if !errors.Is(err, pageservice.ErrInvalidDocument) || res.Valid || len(res.Issues) == 0 || res.Issues[0].NodeID != "hero" {
		t.Fatalf("创建与预演应同时拒绝且定位轮播节点，预演 %+v 创建 %v", res, err)
	}
}

func TestPageDraftPreviewUsesSavingRules(t *testing.T) {
	db, service, projectID := newPageService(t)
	svc := service.(*pageservice.Service)
	ctx := context.Background()
	sites := projectservice.NewSiteService(db, nil)
	defaultID := defaultSiteIDForProject(t, db, projectID)
	other, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: projectID, Code: "alt", Name: "另一站", PrimaryDomain: "alt-preview.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	base := pagedto.CreateReq{ProjectID: projectID, Kind: "home", DraftPath: "/sample"}
	blank, err := svc.PreviewCreate(ctx, &base)
	if err != nil || !blank.DryRun || !blank.DiffPreview.Valid || blank.DiffPreview.SiteID != defaultID {
		t.Fatalf("默认站点空白页 %+v %v", blank, err)
	}
	bpSvc := blueprintservice.NewService(db)
	svc.Link(pageservice.PageLinkDeps{Blueprints: bpSvc})
	bp, err := bpSvc.Create(ctx, &blueprintdto.CreateReq{Name: "合法蓝图", Kind: "page", DraftDocument: json.RawMessage(blueprintDocument)})
	if err != nil {
		t.Fatal(err)
	}
	req := base
	req.BlueprintID = bp.ID
	req.DraftDocument = json.RawMessage(invalidCarousel)
	if _, err := svc.PreviewCreate(ctx, &req); err != nil {
		t.Fatalf("蓝图优先级需与创建相同 %v", err)
	}
	req.BlueprintID = "865ad694-8d3d-488d-a673-06a2b105133c"
	if _, err := svc.PreviewCreate(ctx, &req); err == nil {
		t.Fatal("不存在的蓝图不能预演")
	}
	req = base
	req.DraftDocument = json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hero","type":"core.imagecarousel","props":{"items":[]}}]}`)
	if _, err := svc.PreviewCreate(ctx, &req); err != nil {
		t.Fatalf("可安全保存的未完成节点应允许预演 %v", err)
	}
	req.DraftDocument = json.RawMessage(invalidCarousel)
	if _, err := svc.PreviewCreate(ctx, &req); !errors.Is(err, pageservice.ErrInvalidDocument) {
		t.Fatal(err)
	}
	req = base
	req.Kind = "custom"
	if _, err := svc.PreviewCreate(ctx, &req); !errors.Is(err, pageservice.ErrInvalidKind) {
		t.Fatal(err)
	}
	req = base
	req.DraftPath = "/admin/control"
	if _, err := svc.PreviewCreate(ctx, &req); !errors.Is(err, pageservice.ErrInvalidPath) {
		t.Fatal(err)
	}
	foreign, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	req = base
	req.SiteID = defaultSiteIDForProject(t, db, foreign.ID)
	if _, err := svc.PreviewCreate(ctx, &req); err == nil {
		t.Fatal("预演接受了跨工程站点")
	}
	if _, err := svc.Create(ctx, &req); err == nil {
		t.Fatal("创建接受了跨工程站点")
	}
	if _, err := svc.CompileDraftPreview(ctx, []byte(blueprintDocument), projectID, req.SiteID, base.DraftPath, "zh-CN"); err == nil {
		t.Fatal("编译接受了跨工程站点")
	}
	body, err := svc.CompileDraftPreview(ctx, []byte(blueprintDocument), projectID, other.ID, base.DraftPath, "zh-CN")
	if err != nil || !strings.Contains(string(body), "<style") || !strings.Contains(string(body), "FROM-BLUEPRINT") {
		t.Fatalf("站点预演缺少正文或内联样式 %v", err)
	}
	var n int64
	if err := db.Table("pages").Where("project_id = ?", projectID).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("预演不写入 %d %v", n, err)
	}
	req = base
	req.SiteID = other.ID
	saved, err := svc.Create(ctx, &req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PreviewCreate(ctx, &base); err != nil {
		t.Fatalf("不能因另一站同路径拒绝默认站点 %v", err)
	}
	if _, err := svc.PreviewCreate(ctx, &req); !errors.Is(err, pageservice.ErrPathOccupied) {
		t.Fatalf("同站重复路径 %v", err)
	}
	patch := &pagedto.OpenAPIPagePatchReq{ProjectID: projectID, ExpectedVersion: 1, DraftPath: req.DraftPath, DraftDocument: json.RawMessage(invalidCarousel)}
	if _, err := svc.PreviewPatch(ctx, saved.ID, patch); !errors.Is(err, pageservice.ErrInvalidDocument) {
		t.Fatalf("无效补丁 %v", err)
	}
	patch.DraftDocument = json.RawMessage(blueprintDocument)
	if got, err := svc.PreviewPatch(ctx, saved.ID, patch); err != nil || got.DiffPreview.SiteID != other.ID {
		t.Fatalf("未改路径应通过 %+v %v", got, err)
	}
	patch.ExpectedVersion = 2
	if _, err := svc.PreviewPatch(ctx, saved.ID, patch); !errors.Is(err, pageservice.ErrDraftVersionConflict) {
		t.Fatalf("版本冲突 %v", err)
	}
	read, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: saved.ID})
	if err != nil || read.DraftVersion != 1 || strings.Contains(string(read.DraftDocument), "FROM-BLUEPRINT") {
		t.Fatalf("预演不应实改 %v", err)
	}
}
