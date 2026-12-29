package feature

import (
	"context"
	"fmt"
	"strings"
	"testing"

	blockdto "go_wp/internal/module/block/dto"
	blockservice "go_wp/internal/module/block/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	workbenchservice "go_wp/internal/module/workbench/service"
	json "go_wp/pkg/jsonx"
)

// 两个页面共用同一站点、页眉与引用块。页面和组件覆盖不能改写来源主题或其他页面。
func TestThemeCascadeAcrossSitePageAndSharedBlock(t *testing.T) {
	db, pages, pid := newPageService(t)
	ctx := context.Background()
	templates := injectStructureTemplatePort(t, db, pages)
	projects := projectservice.NewService(db)
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: templates})
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: templates})
	workbench := workbenchservice.New(pages, projects, nil, nil, nil, sites)
	sid := defaultSiteIDForProject(t, db, pid)
	header, err := templates.Create(ctx, &contenttemplatedto.CreateReq{ProjectID: pid, Name: "共享页眉", EntityType: contenttemplatemodel.EntityTypeHeader, DraftDocument: json.RawMessage(headerBlockDocument)})
	if err != nil {
		t.Fatal(err)
	}
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: pid, Name: "基础外观", Settings: json.RawMessage(fmt.Sprintf(`{"headerTemplateId":%q,"colors":{"primary":"#912345"}}`, header.ID))})
	if err != nil {
		t.Fatal(err)
	}
	req := &projectdto.SiteAppearanceApplyReq{ProjectID: pid, SiteID: sid, ThemeID: theme.ID, ExpectedVersion: 1}
	if _, err = sites.ApplyAppearance(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err = sites.ApplyAppearance(ctx, req); err == nil {
		t.Fatal("旧版本不应再次提交")
	}
	imported, err := projects.ImportTheme(ctx, theme.ID, json.RawMessage(`{"colors":{"primary":"#123456"},"headerTemplateId":"foreign"}`))
	if err != nil || !strings.Contains(string(imported.Settings), header.ID) {
		t.Fatalf("导入应保留当前工程的页眉：%v %v", imported, err)
	}
	reset, err := projects.ApplyThemePreset(ctx, theme.ID, "reset")
	if err != nil || !strings.Contains(string(reset.Settings), header.ID) {
		t.Fatalf("重置应保留页眉：%v %v", reset, err)
	}
	block, err := blockservice.NewService(db, projects, nil).Create(ctx, &blockdto.CreateReq{ProjectID: pid, Name: "公共按钮", Kind: "block", Document: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"type":"core.button","id":"cta","props":{"text":"SHARED-CTA","action":"external","value":"https://example.com","palette":"primary","hoverBg":"#136246"}},{"type":"core.button","id":"plain","props":{"text":"INHERITED","action":"external","value":"https://example.com"}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		override, primary string
		header            bool
	}{
		{`,"themeOverride":{"colors":{"primary":"#186493"},"button":{"hoverBackground":"#208956"}},"structureOverride":{"headerTemplateId":"none"}`, "#186493", false},
		{"", "#912345", true},
	} {
		doc := json.RawMessage(fmt.Sprintf(`{"settings":{"layout":{"mode":"full"}%s},"root":[{"type":"core.globalref","id":"ref","props":{"blockId":%q}}]}`, tc.override, block.ID))
		page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: pid, SiteID: sid, Kind: "home", ContentTargetType: "none", DraftPath: fmt.Sprintf("/cascade-%d", i), DraftDocument: doc})
		if err != nil {
			t.Fatal(err)
		}
		page.ThemeID = theme.ID
		base, err := workbench.ThemeSettingsOf(ctx, page)
		if err != nil || !strings.Contains(string(base), "#912345") {
			t.Fatalf("画布不得读取变更后的源主题：%s %v", base, err)
		}
		preview, err := pages.CompilePreview(pagecontract.WithPreviewPageID(ctx, page.ID), doc, pid, page.DraftPath, "", true)
		if err != nil {
			t.Fatal(err)
		}
		built, err := pages.Build(ctx, &pagedto.BuildReq{ID: page.ID})
		if err != nil {
			t.Fatal(err)
		}
		for layer, html := range map[string]string{"画布": string(preview), "产物": readBuiltHTML(t, built.StagedHash)} {
			if strings.Contains(html, "GLOBAL-HEADER-MARK") != tc.header {
				t.Fatalf("%s 页眉与页面覆盖不符：%d", layer, i)
			}
			compact := strings.ReplaceAll(html, " ", "")
			if strings.Contains(compact, "--sky-btn-hover-bg:#208956") != (i == 0) {
				t.Errorf("%s 页面 %d 的共享按钮悬停配色串页或未生效", layer, i)
			}
			for _, token := range []string{"INHERITED", "var(--sky-btn-hover-bg,", "SHARED-CTA", "--sky-c-primary:" + tc.primary, "#136246", "var(--sky-c-primary"} {
				if !strings.Contains(compact, token) {
					t.Errorf("%s 页面 %d 缺少 %s", layer, i, token)
				}
			}
		}
	}
}
