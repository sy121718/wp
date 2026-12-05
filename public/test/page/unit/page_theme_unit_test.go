package unit

import (
	"context"
	json "go_wp/pkg/jsonx"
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

func TestPageCreateThemeMerge(t *testing.T) {
	_, svc, projects, templates, projectID := newPageServiceWithTemplates(t)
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
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/merged", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	if created.ThemeID != theme.ID {
		t.Errorf("页面应挂接激活主题: %+v", created)
	}
	assertThemeSnapshot(t, created.DraftDocument, "#ff0000", "Arial")
	assertStructureSnapshot(t, created.DraftDocument, header, footer)
}

func TestPageSaveDraftThemeMerge(t *testing.T) {
	_, svc, projects, templates, projectID := newPageServiceWithTemplates(t)
	ctx := context.Background()
	header := createHeaderTemplate(t, templates, projectID, "站点页眉", emptyStructureDocument)
	if _, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#00ff00"},"headerTemplateId":"` + header + `"}`),
	}); err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	created := createPage(t, svc, projectID, "/save-merge", pageDocument)
	saved, err := svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: created.ID, ExpectedVersion: created.DraftVersion,
		DraftPath: "/save-merge", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("保存草稿失败: %v", err)
	}
	assertThemeSnapshot(t, saved.DraftDocument, "#00ff00", "")
	assertStructureSnapshot(t, saved.DraftDocument, header, "")
}

func TestPageCreateNoTheme(t *testing.T) {
	_, svc, _, projectID := newPageService(t)
	created := createPage(t, svc, projectID, "/no-theme", headingDocument)
	if created.ThemeID != "" {
		t.Errorf("无主题时 ThemeID 应为空: %+v", created)
	}
	assertThemeSnapshot(t, created.DraftDocument, "", "")
	assertStructureSnapshot(t, created.DraftDocument, "", "")
}

func TestPageCreateThemeBrokenSettings(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	themeID := "8f2c9d0e-1a2b-3c4d-8e9f-0a1b2c3d4e5f"
	if err := db.Exec(`INSERT INTO themes (id, project_id, name, settings, is_active, create_time, update_time)
		VALUES (?, ?, '坏主题', '[1,2,3]', true, now(), now())`, themeID, projectID).Error; err != nil {
		t.Fatalf("插入非法主题失败: %v", err)
	}
	created, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/broken-theme", DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("主题设置非法不应阻塞页面创建: %v", err)
	}

	assertThemeSnapshot(t, created.DraftDocument, "", "")
	assertStructureSnapshot(t, created.DraftDocument, "", "")
}

func TestPageRefreshThemeForTheme(t *testing.T) {
	_, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#111111"}}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	pageA := createPage(t, svc, projectID, "/ref-a", pageDocument)
	pageB := createPage(t, svc, projectID, "/ref-b", pageDocument)

	newTheme := json.RawMessage(`{"colors":{"primary":"#abcdef"},"fontFamily":"Serif"}`)
	if err := svc.RefreshThemeForTheme(ctx, theme.ID, newTheme); err != nil {
		t.Fatalf("刷新主题失败: %v", err)
	}
	for _, p := range []*pagedto.PageResp{pageA, pageB} {
		detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: p.ID})
		if err != nil {
			t.Fatalf("详情失败: %v", err)
		}
		assertThemeSnapshot(t, detail.DraftDocument, "#abcdef", "Serif")
		if detail.DraftVersion != p.DraftVersion {
			t.Errorf("主题刷新不应改动 draft_version: got %d want %d", detail.DraftVersion, p.DraftVersion)
		}
	}
}

func TestPageRefreshStructureForTheme(t *testing.T) {
	_, svc, projects, templates, projectID := newPageServiceWithTemplates(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	page := createPage(t, svc, projectID, "/struct", pageDocument)
	newHeader := createHeaderTemplate(t, templates, projectID, "新页眉", emptyStructureDocument)

	if err := svc.RefreshStructureForTheme(ctx, theme.ID, json.RawMessage(`{"headerTemplateId":"`+newHeader+`"}`)); err != nil {
		t.Fatalf("刷新结构失败: %v", err)
	}
	detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: page.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	assertStructureSnapshot(t, detail.DraftDocument, newHeader, "")

	keepFooter := createFooterTemplate(t, templates, projectID, "页面自有页脚", emptyStructureDocument)
	footerDoc := mergePageStructure(t, []byte(pageDocument), "", keepFooter)
	_, err = svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: page.ID, ExpectedVersion: detail.DraftVersion,
		DraftPath: "/struct", DraftDocument: footerDoc,
	})
	if err != nil {
		t.Fatalf("保存页脚绑定失败: %v", err)
	}
	newHeader2 := createHeaderTemplate(t, templates, projectID, "二次页眉", emptyStructureDocument)
	themeFooter := createFooterTemplate(t, templates, projectID, "主题页脚", emptyStructureDocument)
	if err := svc.RefreshStructureForTheme(ctx, theme.ID, json.RawMessage(`{"headerTemplateId":"`+newHeader2+`","footerTemplateId":"`+themeFooter+`"}`)); err != nil {
		t.Fatalf("二次刷新结构失败: %v", err)
	}
	detail2, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: page.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	assertStructureSnapshot(t, detail2.DraftDocument, newHeader2, keepFooter)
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

	db.Table("pages").Where("id = ?", page.ID).Update("stale", false)

	marked, err := svc.MarkStaleForTheme(ctx, theme.ID)
	if err != nil {
		t.Fatalf("标记 stale 失败: %v", err)
	}
	if len(marked) == 0 {
		t.Error("MarkStaleForTheme 应返回命中的页面 id（调用方靠它自动重建）")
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

func TestPageThemeOverrideMergesIntoSnapshot(t *testing.T) {
	_, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	if _, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#111111","border":"#dddddd"}}`),
	}); err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	doc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"themeOverride":{"colors":{"primary":"#ff0000"}}},"root":[]}`)
	created := createPage(t, svc, projectID, "/override", string(doc))

	settings := docSettings(t, created.DraftDocument)
	colors := colorsOf(t, themeSnapshotOf(t, created.DraftDocument))
	if colors["primary"] != "#ff0000" {
		t.Errorf("页面覆盖的主色应进快照，got %v", colors["primary"])
	}
	if colors["border"] != "#dddddd" {
		t.Errorf("页面没覆盖的边框色应跟随主题，got %v", colors["border"])
	}
	if _, ok := settings["themeOverride"]; !ok {
		t.Errorf("themeOverride 必须保留在文档里（主题刷新时重算快照的唯一依据）")
	}
}

func TestPageRefreshThemeKeepsPageOverride(t *testing.T) {
	_, svc, projects, projectID := newPageService(t)
	ctx := context.Background()
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "主题",
		Settings: json.RawMessage(`{"colors":{"primary":"#111111","border":"#dddddd"}}`),
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	overrideDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"themeOverride":{"colors":{"primary":"#ff0000"}}},"root":[]}`)
	pageWithOverride := createPage(t, svc, projectID, "/refresh-override", string(overrideDoc))
	pagePlain := createPage(t, svc, projectID, "/refresh-plain", pageDocument)

	newTheme := json.RawMessage(`{"colors":{"primary":"#222222","border":"#eeeeee"}}`)
	if err := svc.RefreshThemeForTheme(ctx, theme.ID, newTheme); err != nil {
		t.Fatalf("刷新主题失败: %v", err)
	}

	withOv, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: pageWithOverride.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	colors := colorsOf(t, themeSnapshotOf(t, withOv.DraftDocument))
	if colors["primary"] != "#ff0000" {
		t.Errorf("页面覆盖过的主色不应被主题刷新冲掉，got %v", colors["primary"])
	}
	if colors["border"] != "#eeeeee" {
		t.Errorf("页面没覆盖的边框色应跟新主题，got %v", colors["border"])
	}

	plain, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: pagePlain.ID})
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	plainColors := colorsOf(t, themeSnapshotOf(t, plain.DraftDocument))
	if plainColors["primary"] != "#222222" || plainColors["border"] != "#eeeeee" {
		t.Errorf("无覆盖的页面应整体跟随新主题，got %v", plainColors)
	}
}
