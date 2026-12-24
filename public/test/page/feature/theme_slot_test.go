package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"os"
	"path/filepath"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
)

const announcementBlockDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"type":"core.text","id":"ann-mark","props":{"text":"SITE-ANNOUNCEMENT"}}]}`

func TestThemeAnnouncementSlotAppliesToAllPages(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	tplSvc := injectStructureTemplatePort(t, db, svc)

	projects := projectservice.NewService(db)
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: tplSvc})

	announcement, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: projectID, Name: "全站公告条", EntityType: contenttemplatemodel.EntityTypeAnnouncement,
		DraftDocument: json.RawMessage(announcementBlockDocument),
	})
	if err != nil {
		t.Fatalf("创建公告条模板失败: %v", err)
	}

	themeSettings, _ := json.Marshal(map[string]any{
		"colors":        map[string]any{"primary": "#2563eb"},
		"slotTemplates": map[string]string{"announcement": announcement.ID},
	})
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "默认主题", Settings: themeSettings,
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applySiteTheme(t, db, projectID, theme.ID)

	pages := []struct{ path, kind string }{
		{"/slot-a", "home"},
		{"/slot-b", "search"},
	}
	for _, pc := range pages {
		p := pc.path
		page, cerr := svc.Create(ctx, &pagedto.CreateReq{
			ProjectID: projectID, SiteID: siteID, Kind: pc.kind, ContentTargetType: "none",
			DraftPath: p, DraftDocument: json.RawMessage(pageDocument),
		})
		if cerr != nil {
			t.Fatalf("创建页面 %s 失败: %v", p, cerr)
		}
		if page.ThemeID != "" {
			t.Fatalf("页面 %s 不应绑定来源主题: %+v", p, page.ThemeID)
		}
		// 主题槽位绑定在编译期合并；产物中必须出现公告条模板内容。
		built, berr := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID})
		if berr != nil {
			t.Fatalf("构建页面 %s 失败: %v", p, berr)
		}
		html, rerr := os.ReadFile(filepath.Join(os.Getenv("GO_WP_ARTIFACT_ROOT"), "artifacts", built.StagedHash, "index.html"))
		if rerr != nil {
			t.Fatalf("读取 %s 产物失败: %v", p, rerr)
		}
		if !containsBytes(html, []byte("SITE-ANNOUNCEMENT")) {
			t.Fatalf("页面 %s 的产物应包含公告条内容（主题配一次，全站生效）", p)
		}
	}
}
