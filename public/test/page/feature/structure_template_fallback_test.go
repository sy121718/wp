package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	pipeline "go_wp/internal/builder/publish"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/core"

	"gorm.io/gorm"
)

const structureTemplateDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"type":"core.text","id":"tpl-mark","props":{"text":"STRUCTURE-TEMPLATE-HEADER"}}]}`

type structureTemplatePortForTest struct {
	svc *contenttemplateservice.Service
}

func (p structureTemplatePortForTest) ResolveStructureDocument(ctx context.Context, projectID, templateID string) ([]byte, error) {
	tpl, err := p.svc.ResolveTemplateByIDScoped(ctx, projectID, templateID)
	if err != nil {
		return nil, err
	}
	if tpl == nil || len(tpl.Document) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return tpl.Document, nil
}

func injectStructureTemplatePort(t *testing.T, db *gorm.DB, svc *pageservice.Service) *contenttemplateservice.Service {
	t.Helper()
	projects := projectservice.NewService(db)
	tplSvc := contenttemplateservice.NewService(db, projects, core.NewEntitySourceRegistry())
	svc.Link(pageservice.PageLinkDeps{StructureTemplate: structureTemplatePortForTest{svc: tplSvc}})
	// 页面写入事务内的模板存在性复核端口：缺了它，任何引用结构模板的写入都会
	// fail-closed（这正是生产行为），夹具必须与生产装配一样注入。
	svc.Link(pageservice.PageLinkDeps{TemplateExistence: tplSvc})
	return tplSvc
}

func bindThemeStructure(t *testing.T, db *gorm.DB, projectID string, settings map[string]any) {
	t.Helper()
	projects := projectservice.NewService(db)
	// 主题写入同样在事务内复核结构模板引用；夹具必须像生产装配那样注入端口，
	// 否则任何带 headerTemplateId 的主题写入都会 fail-closed。
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: contenttemplateservice.NewService(db, projects, core.NewEntitySourceRegistry())})
	raw, err := json.Marshal(settings)
	if err != nil {
		t.Fatalf("序列化主题设置失败: %v", err)
	}
	theme, err := projects.CreateTheme(context.Background(), &projectdto.ThemeCreateReq{
		ProjectID: projectID, Name: "默认主题", Settings: raw,
	})
	if err != nil {
		t.Fatalf("创建主题失败: %v", err)
	}
	applySiteTheme(t, db, projectID, theme.ID)
}

func applySiteTheme(t *testing.T, db *gorm.DB, projectID, themeID string) {
	t.Helper()
	ctx := context.Background()
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: contenttemplateservice.NewService(db, projectservice.NewService(db), nil)})
	site, err := sites.GetDefaultSite(ctx, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sites.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{
		ProjectID: projectID, SiteID: site.ID, ExpectedVersion: site.ConfigVersion, ThemeID: themeID,
	}); err != nil {
		t.Fatalf("应用站点外观失败: %v", err)
	}
}

func createPageAndReadStructure(t *testing.T, db *gorm.DB, svc *pageservice.Service, projectID, path string) (pageID, headerTemplateID string) {
	t.Helper()
	ctx := context.Background()
	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: path, DraftDocument: json.RawMessage(pageDocument),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: page.ID})
	if err != nil {
		t.Fatalf("查询页面失败: %v", err)
	}
	parsed, err := pipeline.ParseStructureBindings(detail.DraftDocument)
	if err != nil {
		t.Fatalf("解析 settings.structure 失败: %v", err)
	}
	return page.ID, parsed.HeaderTemplateID
}

func readBuiltHTML(t *testing.T, stagedHash string) string {
	t.Helper()
	html, err := os.ReadFile(filepath.Join(os.Getenv("GO_WP_ARTIFACT_ROOT"), "artifacts", stagedHash, "index.html"))
	if err != nil {
		t.Fatalf("读取产物失败: %v", err)
	}
	return string(html)
}

func readBuiltManifest(t *testing.T, stagedHash string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(os.Getenv("GO_WP_ARTIFACT_ROOT"), "artifacts", stagedHash, "manifest.json"))
	if err != nil {
		t.Fatalf("读取 manifest 失败: %v", err)
	}
	return string(raw)
}

func countStagedDepRows(t *testing.T, db *gorm.DB, pageID, kind, key string) int64 {
	t.Helper()
	q := `SELECT COUNT(*) FROM page_dependencies d JOIN pages p ON p.id = d.page_id
		WHERE d.page_id = ? AND d.dependency_kind = ? AND d.dependency_key = ?
		AND d.artifact_id IN (p.active_artifact_id, p.staged_artifact_id)`
	var n int64
	if err := db.Raw(q, pageID, kind, key).Scan(&n).Error; err != nil {
		t.Fatalf("统计依赖记录失败: %v", err)
	}
	return n
}

func stagedArtifactIDOf(t *testing.T, svc *pageservice.Service, projectID, pageID string) string {
	t.Helper()
	detail, err := svc.Detail(context.Background(), &pagedto.DetailReq{ProjectID: projectID, ID: pageID})
	if err != nil {
		t.Fatalf("查询页面失败: %v", err)
	}
	if detail.StagedArtifactID == nil {
		return ""
	}
	return *detail.StagedArtifactID
}

func previewOf(t *testing.T, svc *pageservice.Service, projectID, pageID, currentPath string) string {
	t.Helper()
	ctx := context.Background()
	detail, err := svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: pageID})
	if err != nil {
		t.Fatalf("查询页面失败: %v", err)
	}
	html, err := svc.CompilePreview(ctx, detail.DraftDocument, projectID, currentPath, "", false)
	if err != nil {
		t.Fatalf("预览不该失败（编辑期容忍配置缺失）: %v", err)
	}
	return string(html)
}

func TestPageStructureTemplateMissingFailsPublish(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	injectStructureTemplatePort(t, db, svc)

	missing := uuid.NewString()
	// 单页自行指定的结构模板也必须在写入阶段拒绝悬空引用。
	_, createErr := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/structure-missing", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"},"structureOverride":{"headerTemplateId":"` + missing + `"}},"root":[]}`),
	})
	if createErr == nil {
		t.Fatal("引用不存在的结构模板时页面创建必须失败（旧行为：先落库悬空引用）")
	}
	// 失败必须落在写入阶段：没有页面行、没有暂存产物、也没有依赖登记。
	var pageCount int64
	if err := db.Table("pages").Where("draft_path = ?", "/structure-missing").Count(&pageCount).Error; err != nil {
		t.Fatalf("统计页面失败: %v", err)
	}
	if pageCount != 0 {
		t.Fatalf("引用缺失模板的创建不该落库，实际 %d 行", pageCount)
	}
}

func TestThemeRejectsDanglingGlobalSlots(t *testing.T) {
	db, svc, pid := newPageService(t)
	ctx := t.Context()
	templates := injectStructureTemplatePort(t, db, svc)
	projects := projectservice.NewService(db)
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: templates})
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: templates})
	sid := defaultSiteIDForProject(t, db, pid)
	for _, raw := range []string{`{"headerTemplateId":"` + uuid.NewString() + `"}`, `{"slotTemplates":{"popup":"` + uuid.NewString() + `"}}`} {
		if _, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: pid, Name: "缺失区块", Settings: json.RawMessage(raw)}); err == nil {
			t.Fatal("主题不应接受悬空引用")
		}
		if _, err := sites.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{ProjectID: pid, SiteID: sid, Appearance: json.RawMessage(raw), ExpectedVersion: 1}); err == nil {
			t.Fatal("站点不应接受悬空引用")
		}
	}
	site, err := sites.GetSite(ctx, pid, sid)
	if err != nil || site.ConfigVersion != 1 {
		t.Fatalf("拒绝后站点版本不应推进: %+v %v", site, err)
	}
}

func TestPageStructureTemplateInvalidDocumentFailsPublish(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	tplSvc := injectStructureTemplatePort(t, db, svc)

	tpl, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		EntityType: contenttemplatemodel.EntityTypeHeader, Name: "页眉模板",
		DraftDocument: []byte(structureTemplateDocument), ProjectID: projectID,
	})
	if err != nil {
		t.Fatalf("创建结构模板失败: %v", err)
	}
	bindThemeStructure(t, db, projectID, map[string]any{
		"headerTemplateId": tpl.ID,
	})
	pageID, _ := createPageAndReadStructure(t, db, svc, projectID, "/structure-invalid")

	built, err := svc.Build(ctx, &pagedto.BuildReq{ID: pageID})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	html := readBuiltHTML(t, built.StagedHash)
	if !containsBytes([]byte(html), []byte("STRUCTURE-TEMPLATE-HEADER")) {
		t.Fatalf("模板可用时应渲染模板内容: %s", html[:min(len(html), 400)])
	}
	if n := countStagedDepRows(t, db, pageID, publish.DepKindContentTemplate, "content_template:"+tpl.ID); n != 1 {
		t.Fatalf("模板被消费时应登记 content_template:%s，实际 %d 条", tpl.ID, n)
	}
	stagedBefore := stagedArtifactIDOf(t, svc, projectID, pageID)

	if err := db.Exec(`UPDATE content_template_versions SET document = ?::jsonb WHERE template_id = ?`,
		`{"settings":{"layout":{"mode":"full"}},"root":"not-an-array"}`, tpl.ID).Error; err != nil {
		t.Fatalf("构造非法模板文档失败: %v", err)
	}

	_, err = svc.Build(ctx, &pagedto.BuildReq{ID: pageID})
	if err == nil {
		t.Fatal("模板文档非法时发布必须失败")
	}
	if !strings.Contains(err.Error(), "结构槽位 header") || !strings.Contains(err.Error(), tpl.ID) {
		t.Fatalf("失败原因必须能定位到槽位与那套模板，实际: %v", err)
	}

	if got := stagedArtifactIDOf(t, svc, projectID, pageID); got != stagedBefore || got == "" {
		t.Fatalf("发布失败不得改动暂存指针：失败前 %q，失败后 %q", stagedBefore, got)
	}
	if again := readBuiltHTML(t, built.StagedHash); again != html {
		t.Fatal("发布失败不得改动已有产物字节")
	}

	preview := previewOf(t, svc, projectID, pageID, "/structure-invalid")
	if len(preview) == 0 {
		t.Fatal("预览不应失败或返回空正文")
	}
}
