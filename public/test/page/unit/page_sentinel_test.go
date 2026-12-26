package unit

import (
	"context"
	"errors"
	"strings"
	"testing"

	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	navigationservice "go_wp/internal/module/navigation/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/public/test/support"
)

func TestPageServiceErrorsAreSentinel(t *testing.T) {
	_, svc, _, projectID := newPageService(t)
	ctx := context.Background()

	_, err := svc.Create(ctx, nil)
	if !errors.Is(err, pageservice.ErrInvalidParam) {
		t.Fatalf("Create(nil) 应匹配 ErrInvalidParam: %v", err)
	}

	_, err = svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: "6f2c9d0e-1a2b-3c4d-8e9f-0a1b2c3d4e5f"})
	if !errors.Is(err, pageservice.ErrPageNotFound) {
		t.Fatalf("不存在的页面应匹配 ErrPageNotFound: %v", err)
	}

	if err.Error() == "" {
		t.Fatalf("sentinel 不应为空文案")
	}
}

func TestPageCreateDefaultsNormalization(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	ctx := context.Background()
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "默认归一化测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	defaultSiteID := recordDefaultSite(t, db, project.ID)
	if err := db.Exec(`DELETE FROM themes WHERE project_id = ?`, project.ID).Error; err != nil {
		t.Fatalf("清理默认主题失败: %v", err)
	}
	svc := pageservice.NewService(db,
		artifactservice.NewService(db),
		pubservice.NewService(db),
		projects,
		blockservice.NewService(db, projects, nil),
		nil,
		navigationservice.NewService(db, projects),
		nil)
	svc.Link(pageservice.PageLinkDeps{Sites: projectservice.NewSiteService(db, nil)})

	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: project.ID,
		Kind:      "home",
		DraftPath: "/back-to-school-norm",
	})
	if err != nil {
		t.Fatalf("省略 contentTargetType/siteId/draftDocument 应能自动归一化并创建成功: %v", err)
	}
	var storedSiteID string
	if err := db.Raw(`SELECT site_id FROM pages WHERE id = ?`, created.ID).Scan(&storedSiteID).Error; err != nil {
		t.Fatalf("查询落库 site_id 失败: %v", err)
	}
	if storedSiteID != defaultSiteID {
		t.Fatalf("siteId 应回退到默认站点 %q，实际 %q", defaultSiteID, storedSiteID)
	}
	if created.ContentTargetType != "none" {
		t.Fatalf("contentTargetType 应归一化为 none，实际 %q", created.ContentTargetType)
	}
	if !strings.Contains(string(created.DraftDocument), `"root":[]`) {
		t.Fatalf("draftDocument 应初始化为空白文档，实际 %s", string(created.DraftDocument))
	}

	if _, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: project.ID,
		Kind:      "invalid",
		DraftPath: "/invalid-kind",
	}); !errors.Is(err, pageservice.ErrInvalidKind) {
		t.Fatalf("非法 kind 应返回 ErrInvalidKind，实际 %v", err)
	}

	if _, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: project.ID,
		Kind:      "page",
		DraftPath: "/missing-target",
	}); !errors.Is(err, pageservice.ErrInvalidKind) {
		t.Fatalf("kind=page 缺少 contentTargetId 应返回 ErrInvalidKind，实际 %v", err)
	}
}

func TestPageListKeywordAndLimit(t *testing.T) {
	_, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	for _, p := range []string{"/alpha-one", "/alpha-two", "/beta-only"} {
		if _, err := svc.Create(ctx, &pagedto.CreateReq{
			ProjectID:         projectID,
			SiteID:            defaultSiteIDOf(t, projectID),
			Kind:              "home",
			ContentTargetType: "none",
			DraftPath:         p,
			DraftDocument:     []byte(pageDocument),
		}); err != nil {
			t.Fatalf("创建页面 %s 失败: %v", p, err)
		}
	}

	for _, lang := range []string{"", "zh-CN"} {
		req := &pagedto.ListReq{ProjectID: projectID, Lang: lang, Keyword: "home", Page: 2, Limit: 1}
		if lang != "" {
			req.LangState = "draft"
		}
		second, err := svc.ListPaged(ctx, req)
		if err != nil || second.Total != 3 || second.Page != 2 || len(second.Items) != 1 || second.Items[0].DraftPath != "/alpha-two" {
			t.Fatalf("按类型和语言筛选后第二页错误 lang=%s result=%+v err=%v", lang, second, err)
		}
		req.Page = int(^uint(0) >> 1)
		last, err := svc.ListPaged(ctx, req)
		if err != nil || last.Total != 3 || last.Page != 3 || len(last.Items) != 1 || last.Items[0].DraftPath != "/alpha-one" || req.Limit != 1 || req.Keyword != "home" {
			t.Fatalf("末页或请求条件错误 lang=%s result=%+v err=%v", lang, last, err)
		}
	}
	matched, err := svc.List(ctx, &pagedto.ListReq{ProjectID: projectID, Keyword: "ALPHA"})
	if err != nil {
		t.Fatal(err)
	}
	if len(matched) != 2 {
		t.Fatalf("keyword=ALPHA 应返回 2 条，实际 %d", len(matched))
	}

	limited, err := svc.List(ctx, &pagedto.ListReq{ProjectID: projectID, Keyword: "alpha", Page: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 1 {
		t.Fatalf("keyword=alpha&limit=1 应返回 1 条，实际 %d", len(limited))
	}

	beyond, err := svc.List(ctx, &pagedto.ListReq{ProjectID: projectID, Keyword: "alpha", Page: 3, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(beyond) != 0 {
		t.Fatalf("超出页码应返回空切片，实际 %d", len(beyond))
	}
}
