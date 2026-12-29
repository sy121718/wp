package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	"gorm.io/gorm"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/components/layoutslot"
	"go_wp/pkg/builder/core"
)

const emptyHeaderTemplateDocument = `{"settings":{"layout":{"mode":"full"}},"root":[]}`

func bindHeaderTemplateForSlotTest(t *testing.T, db *gorm.DB, svc *contenttemplateservice.Service, projectID, document string) string {
	t.Helper()
	tpl, err := svc.Create(context.Background(), &contenttemplatedto.CreateReq{
		ProjectID: projectID, Name: "页眉模板", EntityType: contenttemplatemodel.EntityTypeHeader,
		DraftDocument: json.RawMessage(document),
	})
	if err != nil {
		t.Fatalf("创建页眉模板失败: %v", err)
	}
	bindThemeStructure(t, db, projectID, map[string]any{"headerTemplateId": tpl.ID})
	return tpl.ID
}

func TestPageStructureSlotTemplateMissingFailsPublish(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	tplSvc := injectStructureTemplatePort(t, db, svc)

	missing := bindHeaderTemplateForSlotTest(t, db, tplSvc, projectID, structureTemplateDocument)
	pageID, _ := createPageAndReadStructure(t, db, svc, projectID, "/slot-template-missing")
	// 页面写入时模板必须有效。删掉版本以模拟写入之后、构建之前引用失效。
	if err := db.Exec(`DELETE FROM content_template_versions WHERE template_id = ?`, missing).Error; err != nil {
		t.Fatalf("构造模板版本缺失失败: %v", err)
	}

	_, err := svc.Build(ctx, &pagedto.BuildReq{ID: pageID})
	if err == nil {
		t.Fatal("槽位模板版本不存在时发布必须失败")
	}
	if !strings.Contains(err.Error(), "结构槽位 header") || !strings.Contains(err.Error(), missing) {
		t.Fatalf("失败原因必须能定位到槽位与被引用的模板，实际: %v", err)
	}
	if got := stagedArtifactIDOf(t, svc, projectID, pageID); got != "" {
		t.Fatalf("发布失败不该产生暂存产物，实际 %q", got)
	}

	preview := previewOf(t, svc, projectID, pageID, "/slot-template-missing")
	for _, want := range []string{
		`data-sky-id="__layout_header"`,
		`data-sky-slot="header"`,
		`data-sky-ref="` + layoutslot.StructureTemplateRef(missing) + `"`,
		`data-sky-degrade="` + core.RefReasonTemplateUnavailable + `"`,
	} {
		if !containsBytes([]byte(preview), []byte(want)) {
			t.Fatalf("预览占位必须可归因：缺 %s\n%s", want, preview[:min(len(preview), 800)])
		}
	}
}

func TestPageStructureSlotTemplateCrossProjectFailsPublish(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	tplSvc := injectStructureTemplatePort(t, db, svc)

	projects := projectservice.NewService(db)
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "另一个工程"})
	if err != nil {
		t.Fatalf("创建另一工程失败: %v", err)
	}
	foreign, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		EntityType: contenttemplatemodel.EntityTypeHeader, Name: "别的工程的页眉",
		DraftDocument: []byte(structureTemplateDocument), ProjectID: other.ID,
	})
	if err != nil {
		t.Fatalf("创建跨工程模板失败: %v", err)
	}

	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: tplSvc})
	if _, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: projectID, Name: "跨工程主题", Settings: json.RawMessage(`{"headerTemplateId":"` + foreign.ID + `"}`)}); err == nil {
		t.Fatal("跨工程绑定必须在主题创建时拒绝")
	}
	// 跨工程模板在写入事务内按工程作用域复核：本工程看不到它，页面创建必须拒绝，
	// 而不是先落一份跨工程引用、等到发布才失败。
	_, createErr := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/slot-cross-project", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"},"structureOverride":{"headerTemplateId":"` + foreign.ID + `"}},"root":[]}`),
	})
	if createErr == nil {
		t.Fatal("绑定别的工程的结构模板时页面创建必须失败")
	}
}

func TestPageStructureSlotEmptyTemplatePublishesWithManifestDiagnostic(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	tplSvc := injectStructureTemplatePort(t, db, svc)

	emptyID := bindHeaderTemplateForSlotTest(t, db, tplSvc, projectID, emptyHeaderTemplateDocument)
	pageID, _ := createPageAndReadStructure(t, db, svc, projectID, "/slot-empty-template")

	built, err := svc.Build(ctx, &pagedto.BuildReq{ID: pageID})
	if err != nil {
		t.Fatalf("空结构模板不应阻断发布: %v", err)
	}
	manifest := readBuiltManifest(t, built.StagedHash)
	want := `"diagnostics":[{"slot":"header","kind":"template","refId":"` + emptyID + `","reason":"` + core.RefReasonTemplateEmpty + `"}]`
	if !strings.Contains(manifest, want) {
		t.Fatalf("空模板降级必须进 Manifest 诊断（字段序确定）：缺\n%s\n实际\n%s", want, manifest)
	}
}

func TestPageStructureSlotPlainTemplateHasNoDiagnosticsField(t *testing.T) {
	db, svc, projectID := newPageService(t)
	ctx := context.Background()
	tplSvc := injectStructureTemplatePort(t, db, svc)

	bindHeaderTemplateForSlotTest(t, db, tplSvc, projectID, structureTemplateDocument)
	pageID, _ := createPageAndReadStructure(t, db, svc, projectID, "/slot-plain-template")

	built, err := svc.Build(ctx, &pagedto.BuildReq{ID: pageID})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	manifest := readBuiltManifest(t, built.StagedHash)
	if strings.Contains(manifest, "diagnostics") {
		t.Fatalf("无降级产物不该出现 diagnostics 字段: %s", manifest)
	}
	html := readBuiltHTML(t, built.StagedHash)
	if !strings.Contains(html, "STRUCTURE-TEMPLATE-HEADER") {
		t.Fatalf("正常模板绑定必须进产物: %s", html[:min(len(html), 400)])
	}
}
