package feature

import (
	"bytes"
	"strings"
	"testing"

	"go_wp/internal/builder/publish"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/designreset"
	json "go_wp/pkg/jsonx"
)

// 真实事务覆盖首个页面已落库、第二个路径冲突的回滚，并验证同工程跨站点和跨工程边界。
func TestSiteThemeInstall(t *testing.T) {
	db, pages, pid := newPageService(t)
	ctx := t.Context()
	templates := injectStructureTemplatePort(t, db, pages)
	projects := projectservice.NewService(db)
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: templates, ThemePages: pages, ThemeTemplates: templates})
	sid := defaultSiteIDForProject(t, db, pid)
	before, err := sites.GetSite(ctx, pid, sid)
	if err != nil {
		t.Fatal(err)
	}
	req := projectdto.SiteThemeInstallReq{
		ProjectID: pid, SiteID: sid, Format: "go-wp-site-theme-v1", Name: "整站视觉",
		Settings:  json.RawMessage(`{"headerTemplateId":"site-header","colors":{"primary":"#005566","text":"#112233"}}`),
		Templates: []projectdto.ThemeTemplateDraft{{Key: "site-header", Name: "品牌导航", EntityType: "header", TemplateRole: "detail", DraftDocument: json.RawMessage(headerBlockDocument)}},
		Pages: []projectdto.ThemePageDraft{
			{Key: "home", Kind: "home", DraftPath: "/pack-home", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"},"themeOverride":{"colors":{"primary":"#334455"}}},"root":[{"id":"title","type":"core.text","props":{"text":"site-header"}}]}`)},
			{Key: "journal", Kind: "archive", DraftPath: "/pack-journal", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"},"structureOverride":{"headerTemplateId":"none"}},"root":[]}`)},
		},
	}
	result, err := sites.InstallTheme(ctx, &req)
	if err != nil {
		t.Fatal(err)
	}
	theme, err := projects.GetTheme(ctx, result.ID)
	if err != nil || !strings.Contains(string(theme.Settings), result.Templates["site-header"]) {
		t.Fatalf("主题页眉未映射 %v %v", theme, err)
	}
	header, err := templates.Get(ctx, &contenttemplatedto.GetReq{ProjectID: pid, ID: result.Templates["site-header"]})
	if err != nil || header.IsDefault || !strings.Contains(string(header.DraftDocument), "GLOBAL-HEADER-MARK") {
		t.Fatalf("模板写入不正确 %v %v", header, err)
	}
	for key, id := range result.Pages {
		page, err := pages.Detail(ctx, &pagedto.DetailReq{ProjectID: pid, ID: id})
		if err != nil || page.ActiveArtifactID != nil || page.SiteID != sid || page.DraftVersion != 1 {
			t.Fatalf("页面不是本站首版草稿 %v %v", page, err)
		}
		var draft struct {
			Settings json.RawMessage `json:"settings"`
			Editor   struct {
				ThemeTemplateIDs []string `json:"themeTemplateIds"`
				SourceThemeID    string   `json:"sourceThemeId"`
			} `json:"editor"`
		}
		if json.Unmarshal(page.DraftDocument, &draft) != nil || len(draft.Editor.ThemeTemplateIDs) != 1 || draft.Editor.SourceThemeID != theme.ID {
			t.Fatal("编辑器遗漏整站来源信息")
		}
		doc := string(page.DraftDocument)
		if key == "home" && (!strings.Contains(doc, result.Templates["site-header"]) || !strings.Contains(doc, "#334455") || !strings.Contains(doc, "#112233") || !strings.Contains(doc, "site-header")) {
			t.Fatalf("样式或引用错误 %s", doc)
		}
		if key == "journal" && strings.Contains(string(draft.Settings), result.Templates["site-header"]) {
			t.Fatalf("单页隐藏无效 %s", doc)
		}
	}
	after, err := sites.GetSite(ctx, pid, sid)
	if err != nil || after.ConfigVersion != before.ConfigVersion || !bytes.Equal(after.Appearance, before.Appearance) {
		t.Fatalf("不应应用站点外观 %v", err)
	}
	if _, err = sites.InstallTheme(ctx, &req); err == nil {
		t.Fatal("重复导入必须拒绝")
	}
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "另一工程"})
	if err != nil {
		t.Fatal(err)
	}
	req.ProjectID = other.ID
	if _, err = sites.InstallTheme(ctx, &req); err == nil {
		t.Fatal("不允许跨工程指派")
	}
	req.ProjectID = pid
	all := func() (int, int, int) {
		ts, err := templates.List(ctx, &contenttemplatedto.ListReq{ProjectID: pid})
		if err != nil {
			t.Fatal(err)
		}
		ps, err := pages.List(ctx, &pagedto.ListReq{ProjectID: pid, SiteID: sid})
		if err != nil {
			t.Fatal(err)
		}
		themes, err := projects.ListThemes(ctx, pid)
		if err != nil {
			t.Fatal(err)
		}
		return len(ts), len(ps), len(themes)
	}
	a, b, c := all()
	req.Name = "冲突的副本"
	req.Pages[0].DraftPath = "/pack-copy"
	if _, err = sites.InstallTheme(ctx, &req); err == nil {
		t.Fatal("最后一个路径冲突必须失败")
	}
	if x, y, z := all(); x != a || y != b || z != c {
		t.Fatalf("事务残留 %d %d %d", x-a, y-b, z-c)
	}
	second, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: pid, Code: "new-store", Name: "另一个站点", PrimaryDomain: "pack2.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	req.SiteID = second.ID
	if _, err = sites.InstallTheme(ctx, &req); err != nil {
		t.Fatalf("同路径在第二个站点可以创建 %v", err)
	}
	// 列表为性能省略正文，专用导出口只取该站点完整草稿。
	drafts, err := pages.SiteDrafts(ctx, &pagedto.SiteDraftsReq{ProjectID: pid, SiteID: sid})
	if err != nil || len(drafts) != 2 {
		t.Fatalf("整站读取 %v %v", drafts, err)
	}
	for _, draft := range drafts {
		if draft.SiteID != sid || (draft.ID != result.Pages["home"] && draft.ID != result.Pages["journal"]) || len(draft.DraftDocument) == 0 {
			t.Fatalf("站点混入其他草稿 %s", draft.ID)
		}
	}
	if _, err = pages.SiteDrafts(ctx, &pagedto.SiteDraftsReq{ProjectID: other.ID, SiteID: sid}); err == nil {
		t.Fatal("跨工程读取必须拒绝")
	}
	headerIDs := []string{result.Templates["site-header"]}
	if _, err = templates.ThemeDrafts(ctx, &contenttemplatedto.ThemeDraftsReq{ProjectID: other.ID, IDs: headerIDs}); err == nil {
		t.Fatal("跨工程读取模板必须拒绝")
	}
	exported, err := templates.ThemeDrafts(ctx, &contenttemplatedto.ThemeDraftsReq{ProjectID: pid, IDs: headerIDs})
	if err != nil || len(exported) != 1 || exported[0].ID != headerIDs[0] || len(exported[0].DraftDocument) == 0 {
		t.Fatalf("模板读取不完整 %v", err)
	}

}

// 页面和模板均须在校验、序列化与数据库回读之后仍能区分来源，不可把本站设计固化进草稿。
func TestSiteThemeInstallDesignInheritance(t *testing.T) {
	db, pages, pid := newPageService(t)
	ctx := t.Context()
	templates := injectStructureTemplatePort(t, db, pages)
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: templates, ThemePages: pages, ThemeTemplates: templates})
	sid := defaultSiteIDForProject(t, db, pid)
	const doc = `{"settings":{"layout":{"mode":"full"}},"root":[{"type":"core.text","id":"sample","props":{"text":"保留文字","advanced":{"backgroundColor":{"desktop":"#112233"},"interaction":{"entrance":"fade-in-up"}}}}]}`
	req := projectdto.SiteThemeInstallReq{
		ProjectID: pid, SiteID: sid, Format: "go-wp-site-theme-v1", Name: "跟随本站动效", DesignMode: "motion",
		Settings:  json.RawMessage(`{"headerTemplateId":"header","colors":{"primary":"#345678"},"motion":{"scrollProgress":"top-bar"}}`),
		Templates: []projectdto.ThemeTemplateDraft{{Key: "header", Name: "导航", EntityType: "header", TemplateRole: "detail", DraftDocument: json.RawMessage(doc)}},
		Pages:     []projectdto.ThemePageDraft{{Key: "home", Kind: "home", DraftPath: "/follow-motion", DraftDocument: json.RawMessage(doc)}},
	}
	created, err := sites.InstallTheme(ctx, &req)
	if err != nil {
		t.Fatal(err)
	}
	page, err := pages.Detail(ctx, &pagedto.DetailReq{ProjectID: pid, ID: created.Pages["home"]})
	if err != nil {
		t.Fatal(err)
	}
	header, err := templates.Get(ctx, &contenttemplatedto.GetReq{ProjectID: pid, ID: created.Templates["header"]})
	if err != nil {
		t.Fatal(err)
	}
	for _, draft := range []json.RawMessage{page.DraftDocument, header.DraftDocument} {
		if !bytes.Contains(draft, []byte("保留文字")) || bytes.Contains(draft, []byte("fade-in-up")) || bytes.Contains(draft, []byte("top-bar")) {
			t.Fatalf("内容或动效不符合导入选择 %s", draft)
		}
		if !bytes.Contains(draft, []byte("#112233")) {
			t.Fatal("来源配色丢失")
		}
		next, report, err := designreset.Apply(draft, designreset.Options{Mode: "smart", ImportedOnly: true})
		if err != nil || report.Changed == 0 || bytes.Contains(next, []byte("#112233")) {
			t.Fatalf("来源记录不完整 %v %v", report, err)
		}
	}
	for _, progress := range []string{"off", "top-bar"} {
		merged, err := pipeline.MergeAppearanceIntoDocument(page.DraftDocument, json.RawMessage(`{"colors":{"primary":"#999999"},"motion":{"scrollProgress":"`+progress+`"}}`))
		if err != nil {
			t.Fatal(err)
		}
		var actual struct {
			Settings struct {
				Theme builder.ThemeSettings `json:"theme"`
			} `json:"settings"`
		}
		if err = json.Unmarshal(merged, &actual); err != nil {
			t.Fatal(err)
		}
		if actual.Settings.Theme.Motion.ScrollProgress != progress || actual.Settings.Theme.Colors.Primary != "#345678" {
			t.Fatalf("站点动效与来源配色未分开继承 %s", merged)
		}
	}
}
