package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
)

func TestPageThemeBindingAndFilter(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	projects := projectservice.NewService(db)

	first, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/first", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	if first.ThemeID != "" {
		t.Fatalf("无主题时页面不应挂主题: %+v", first)
	}

	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: projectID, Name: "默认主题"})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	if err = svc.AttachThemeToUnassigned(ctx, projectID, theme.ID); err != nil {
		t.Fatalf("回填未挂页面失败: %v", err)
	}
	bound, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: first.ID})
	if err != nil || bound.ThemeID != theme.ID {
		t.Fatalf("历史页面应回填到新主题: %+v err=%v", bound, err)
	}

	second, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/second", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建第二页面失败: %v", err)
	}
	if second.ThemeID != "" {
		t.Fatalf("新页面不应绑定来源主题: %+v", second)
	}
	byTheme, err := svc.List(ctx, &pagedto.ListReq{ProjectID: projectID, ThemeID: theme.ID})
	if err != nil || len(byTheme) != 2 {
		t.Fatalf("主题过滤应包含已绑定页面和未绑定页面: n=%d err=%v", len(byTheme), err)
	}
	byEmpty, err := svc.List(ctx, &pagedto.ListReq{ProjectID: projectID})
	if err != nil || len(byEmpty) != 2 {
		t.Fatalf("空主题应列该工程全部页面: n=%d err=%v", len(byEmpty), err)
	}
	byOther, err := svc.List(ctx, &pagedto.ListReq{ProjectID: projectID, ThemeID: "00000000-0000-0000-0000-000000000000"})
	if err != nil || len(byOther) != 1 || byOther[0].ID != second.ID {
		t.Fatalf("其他主题仅应返回未绑定页面: n=%d err=%v", len(byOther), err)
	}
	if err := svc.AttachThemeToUnassigned(ctx, projectID, theme.ID); err != nil {
		t.Fatal(err)
	}
	byOther, err = svc.List(ctx, &pagedto.ListReq{ProjectID: projectID, ThemeID: "00000000-0000-0000-0000-000000000000"})
	if err != nil || len(byOther) != 0 {
		t.Fatalf("所有页面显式绑定后，其他主题过滤应为空: n=%d err=%v", len(byOther), err)
	}
}
