package unit

import (
	"context"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
)

func docSettings(t *testing.T, doc []byte) map[string]json.RawMessage {
	t.Helper()
	var page struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(doc, &page); err != nil {
		t.Fatalf("解析文档失败: %v", err)
	}
	return page.Settings
}

func assertThemeSnapshot(t *testing.T, doc []byte, wantPrimary, wantFont string) {
	t.Helper()
	settings := docSettings(t, doc)
	raw, ok := settings["theme"]
	if !ok {
		t.Fatalf("文档缺少 settings.theme 快照: %s", doc)
	}
	var theme struct {
		Colors     map[string]string `json:"colors"`
		FontFamily string            `json:"fontFamily"`
	}
	if err := json.Unmarshal(raw, &theme); err != nil {
		t.Fatalf("解析 theme 快照失败: %v", err)
	}
	if theme.Colors["primary"] != wantPrimary || theme.FontFamily != wantFont {
		t.Errorf("theme 快照错误: primary=%q font=%q", theme.Colors["primary"], theme.FontFamily)
	}
}

func assertNoThemeSnapshot(t *testing.T, doc []byte) {
	t.Helper()
	settings := docSettings(t, doc)
	if raw, ok := settings["theme"]; ok && len(raw) > 0 && string(raw) != "null" {
		t.Errorf("草稿不应再写 settings.theme 快照，实际 %s", raw)
	}
	if raw, ok := settings["structure"]; ok && len(raw) > 0 && string(raw) != "null" && string(raw) != "{}" {
		t.Errorf("草稿不应再写 settings.structure 快照，实际 %s", raw)
	}
}

func mergePageStructure(t *testing.T, base []byte, header, footer string) json.RawMessage {
	t.Helper()
	settings := docSettings(t, base)
	structure, _ := json.Marshal(map[string]string{
		"headerTemplateId": header,
		"footerTemplateId": footer,
	})
	if settings == nil {
		settings = map[string]json.RawMessage{}
	}
	settings["structure"] = structure
	out, err := json.Marshal(map[string]any{"settings": settings, "root": json.RawMessage(`[]`)})
	if err != nil {
		t.Fatalf("构造 structure 文档失败: %v", err)
	}
	return out
}

func assertStructureSnapshot(t *testing.T, doc []byte, wantHeader, wantFooter string) {
	t.Helper()
	settings := docSettings(t, doc)
	raw, ok := settings["structure"]
	if !ok {
		t.Fatalf("文档缺少 settings.structure 快照: %s", doc)
	}
	var structure struct {
		HeaderTemplateID string `json:"headerTemplateId"`
		FooterTemplateID string `json:"footerTemplateId"`
	}
	if err := json.Unmarshal(raw, &structure); err != nil {
		t.Fatalf("解析 structure 快照失败: %v", err)
	}
	if structure.HeaderTemplateID != wantHeader || structure.FooterTemplateID != wantFooter {
		t.Errorf("structure 快照错误: header=%q footer=%q", structure.HeaderTemplateID, structure.FooterTemplateID)
	}
}

// 页面使用站点已复制的外观。仅创建或更新主题库条目不会改变站点。
func applyDefaultSiteTheme(t *testing.T, db *gorm.DB, projectID, themeID string) {
	t.Helper()
	ctx := context.Background()
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: contenttemplateservice.NewService(db, projectservice.NewService(db), nil)})
	siteID := defaultSiteIDOf(t, projectID)
	site, err := sites.GetSite(ctx, projectID, siteID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sites.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{ProjectID: projectID, SiteID: siteID, ThemeID: themeID, ExpectedVersion: site.ConfigVersion})
	if err != nil {
		t.Fatalf("应用站点外观失败: %v", err)
	}
}

func TestPageCreateThemeMerge(t *testing.T) {
	db, svc, projects, templates, projectID := newPageServiceWithTemplates(t)
	ctx := context.Background()
	header := createHeaderTemplate(t, templates, projectID, "站点页眉", emptyStructureDocument)
	footer := createFooterTemplate(t, templates, projectID, "站点页脚", emptyStructureDocument)
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "亮色主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#ff0000"},"fontFamily":"Arial","headerTemplateId":"` + header + `","footerTemplateId":"` + footer + `"}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/merged", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	if created.ThemeID != "" {
		t.Errorf("页面不应直接绑定主题库: %s", created.ThemeID)
	}
	preview, err := svc.CompilePreview(ctx, created.DraftDocument, projectID, created.DraftPath, "", false)
	if err != nil || !strings.Contains(string(preview), "#ff0000") || !strings.Contains(string(preview), "Arial") {
		t.Fatalf("页面预览未应用站点配色和字体: %v", err)
	}
	assertNoThemeSnapshot(t, created.DraftDocument)
}

func TestPageSaveDraftThemeMerge(t *testing.T) {
	db, svc, projects, templates, projectID := newPageServiceWithTemplates(t)
	ctx := context.Background()
	header := createHeaderTemplate(t, templates, projectID, "站点页眉", emptyStructureDocument)
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#00ff00"},"headerTemplateId":"` + header + `"}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	created := createPage(t, svc, projectID, "/save-merge", pageDocument)
	saved, err := svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: created.ID, ExpectedVersion: created.DraftVersion,
		DraftPath: "/save-merge", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("保存草稿失败: %v", err)
	}
	assertNoThemeSnapshot(t, saved.DraftDocument)
}

func TestPageCreateNoTheme(t *testing.T) {
	_, svc, _, projectID := newPageService(t)
	created := createPage(t, svc, projectID, "/no-theme", headingDocument)
	if created.ThemeID != "" {
		t.Errorf("无主题时 ThemeID 应为空: %+v", created)
	}
	assertNoThemeSnapshot(t, created.DraftDocument)
}

func TestPageCreateThemeBrokenSettings(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	themeID := "8f2c9d0e-1a2b-3c4d-8e9f-0a1b2c3d4e5f"
	if err := db.Exec(`INSERT INTO themes (id, project_id, name, settings, create_time, update_time)
		VALUES (?, ?, '坏主题', '[1,2,3]', now(), now())`, themeID, projectID).Error; err != nil {
		t.Fatalf("插入非法主题失败: %v", err)
	}
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/broken-theme", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("主题设置非法不应阻塞页面创建: %v", err)
	}

	assertNoThemeSnapshot(t, created.DraftDocument)
}

func TestPageRefreshThemeForTheme(t *testing.T) {
	db, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#111111"}}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	pageA := createPage(t, svc, projectID, "/ref-a", pageDocument)
	pageB := createPage(t, svc, projectID, "/ref-b", pageDocument)
	newTheme := json.RawMessage(`{"colors":{"primary":"#abcdef"},"fontFamily":"Serif"}`)
	if _, err := projects.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: theme.ID, Name: theme.Name, Settings: newTheme}); err != nil {
		t.Fatalf("更新主题失败: %v", err)
	}
	before, err := svc.CompilePreview(ctx, pageA.DraftDocument, projectID, pageA.DraftPath, "", false)
	if err != nil || !strings.Contains(string(before), "#111111") || strings.Contains(string(before), "#abcdef") {
		t.Fatalf("仅修改主题库不得改变站点外观: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	for _, p := range []*pagedto.PageResp{pageA, pageB} {
		detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: p.ID})
		if err != nil {
			t.Fatalf("详情失败: %v", err)
		}
		assertNoThemeSnapshot(t, detail.DraftDocument)
		if detail.DraftVersion != p.DraftVersion {
			t.Errorf("主题更新不应改动草稿版本: got %d want %d", detail.DraftVersion, p.DraftVersion)
		}
		html, err := svc.CompilePreview(ctx, detail.DraftDocument, projectID, detail.DraftPath, "", false)
		if err != nil {
			t.Fatalf("动态合并主题编译失败: %v", err)
		}
		if !strings.Contains(string(html), "#abcdef") {
			t.Errorf("编译预览应动态合并激活主题新主色，got %s", html)
		}
	}
}

func TestPageThemeUpdateKeepsDraftStructureOverride(t *testing.T) {
	db, svc, projects, templates, projectID := newPageServiceWithTemplates(t)
	ctx := context.Background()
	themeHeader := createHeaderTemplate(t, templates, projectID, "主题页眉", emptyStructureDocument)
	themeHeader2 := createHeaderTemplate(t, templates, projectID, "主题页眉二", emptyStructureDocument)
	pageHeader := createHeaderTemplate(t, templates, projectID, "页面页眉", emptyStructureDocument)
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题", Settings: json.RawMessage(`{"headerTemplateId":"` + themeHeader + `"}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	doc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"structureOverride":{"headerTemplateId":"` + pageHeader + `"}},"root":[]}`)
	page := createPage(t, svc, projectID, "/struct-override", string(doc))
	if _, err := projects.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: theme.ID, Name: theme.Name, Settings: json.RawMessage(`{"headerTemplateId":"` + themeHeader2 + `"}`)}); err != nil {
		t.Fatalf("更新主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: page.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	assertNoThemeSnapshot(t, detail.DraftDocument)
	settings := docSettings(t, detail.DraftDocument)
	if !strings.Contains(string(settings["structureOverride"]), pageHeader) {
		t.Errorf("页面自有结构覆盖不应被主题更新冲掉: %s", detail.DraftDocument)
	}
}

func TestPageMarkStaleForTheme(t *testing.T) {
	db, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题", Settings: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	page := createPage(t, svc, projectID, "/stale", pageDocument)

	// 该入口只处理显式挂接的页面，普通站点页面不跟随主题库变更。
	if err := svc.AttachThemeToUnassigned(ctx, projectID, theme.ID); err != nil {
		t.Fatal(err)
	}
	unassigned := createPage(t, svc, projectID, "/not-attached", pageDocument)
	if err := db.Table("pages").Where("id IN ?", []string{page.ID, unassigned.ID}).Update("stale", false).Error; err != nil {
		t.Fatal(err)
	}

	marked, err := svc.MarkStaleForTheme(ctx, projectID, theme.ID)
	if err != nil {
		t.Fatalf("标记 stale 失败: %v", err)
	}
	if len(marked) != 1 || marked[0] != page.ID {
		t.Errorf("应仅标记显式挂接页面，实际 %v", marked)
	}
	var stale bool
	db.Raw(`SELECT stale FROM pages WHERE id = ?`, page.ID).Scan(&stale)
	if !stale {
		t.Errorf("页面应被标记为待重建")
	}
}

func TestPageAttachThemeToUnassigned(t *testing.T) {
	_, svc, projects, projectID := newPageService(t)
	ctx := context.Background()

	pageA := createPage(t, svc, projectID, "/attach-a", pageDocument)
	pageB := createPage(t, svc, projectID, "/attach-b", pageDocument)

	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "首主题", Settings: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}

	theme2, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "次主题", Settings: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("创建次主题失败: %v", err)
	}
	if err := svc.AttachThemeToUnassigned(ctx, projectID, theme2.ID); err != nil {
		t.Fatalf("回填失败: %v", err)
	}

	for _, id := range []string{pageA.ID, pageB.ID} {
		detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: id})
		if err != nil || detail.ThemeID == "" {
			t.Errorf("页面 %s 应被回填主题: %+v err=%v", id, detail, err)
		}
	}

	if err := svc.AttachThemeToUnassigned(ctx, projectID, theme.ID); err != nil {
		t.Errorf("重复回填应幂等: %v", err)
	}
}

func themeSnapshotOf(t *testing.T, doc []byte) map[string]any {
	t.Helper()
	raw, ok := docSettings(t, doc)["theme"]
	if !ok {
		t.Fatalf("文档缺少 settings.theme: %s", doc)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("解析快照失败: %v", err)
	}
	return m
}

func colorsOf(t *testing.T, snapshot map[string]any) map[string]any {
	t.Helper()
	colors, _ := snapshot["colors"].(map[string]any)
	if colors == nil {
		t.Fatalf("快照缺少 colors: %+v", snapshot)
	}
	return colors
}

func TestPageThemeOverrideKeptInDraftWithoutSnapshot(t *testing.T) {
	db, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#111111","border":"#dddddd"}}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	doc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"themeOverride":{"colors":{"primary":"#ff0000"}}},"root":[]}`)
	created := createPage(t, svc, projectID, "/override", string(doc))

	settings := docSettings(t, created.DraftDocument)
	assertNoThemeSnapshot(t, created.DraftDocument)
	if raw, ok := settings["themeOverride"]; !ok || !strings.Contains(string(raw), "#ff0000") {
		t.Errorf("页面 themeOverride 必须保留在文档里: %s", created.DraftDocument)
	}
	html, err := svc.CompilePreview(ctx, created.DraftDocument, projectID, created.DraftPath, "", false)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(string(html), "#ff0000") || !strings.Contains(string(html), "#dddddd") {
		t.Errorf("编译期应动态合并页面覆盖与激活主题: %s", html)
	}
}

func TestPageRefreshThemeKeepsPageOverride(t *testing.T) {
	db, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#111111","border":"#dddddd"}}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)
	overrideDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"themeOverride":{"colors":{"primary":"#ff0000"}}},"root":[]}`)
	pageWithOverride := createPage(t, svc, projectID, "/refresh-override", string(overrideDoc))
	pagePlain := createPage(t, svc, projectID, "/refresh-plain", pageDocument)

	newTheme := json.RawMessage(`{"colors":{"primary":"#222222","border":"#eeeeee"}}`)
	if _, err := projects.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: theme.ID, Name: theme.Name, Settings: newTheme}); err != nil {
		t.Fatalf("更新主题失败: %v", err)
	}
	applyDefaultSiteTheme(t, db, projectID, theme.ID)

	withOv, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: pageWithOverride.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	ovHTML, err := svc.CompilePreview(ctx, withOv.DraftDocument, projectID, withOv.DraftPath, "", false)
	if err != nil {
		t.Fatalf("覆盖页编译失败: %v", err)
	}
	if !strings.Contains(string(ovHTML), "#ff0000") || !strings.Contains(string(ovHTML), "#eeeeee") {
		t.Errorf("页面覆盖主色应保留且未覆盖边框跟随新主题，got %s", ovHTML)
	}

	plain, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: pagePlain.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	plainHTML, err := svc.CompilePreview(ctx, plain.DraftDocument, projectID, plain.DraftPath, "", false)
	if err != nil {
		t.Fatalf("普通页编译失败: %v", err)
	}
	if !strings.Contains(string(plainHTML), "#222222") || !strings.Contains(string(plainHTML), "#eeeeee") {
		t.Errorf("无覆盖页面应整体跟随新主题，got %s", plainHTML)
	}
}
