package feature

import (
	"context"
	"net/http"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

func TestOverrideDocumentPreservesDynamicBindingsAndExplicitFreeze(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "独立文档绑定测试"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	contentSvc := contentservice.NewService(db, nil, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contentSvc.RegisterEntityTypes(registry); err != nil {
		t.Fatalf("注册实体类型失败: %v", err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	pubSvc := pubservice.NewService(db)
	var routes pubcontract.PublicationService = pubSvc
	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil, routes, presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{Sites: projectservice.NewSiteService(db, nil)})

	tplDoc := `{
		"settings":{"layout":{"mode":"full"}},
		"root":[
			{"id":"h1","type":"core.heading","props":{"text":"模板标题","tag":"h1"},"bindings":{"text":{"field":"article.title"}}},
			{"id":"b1","type":"core.badge","props":{"text":"模板摘要"},"bindings":{"text":{"field":"article.excerpt"}}}
		]
	}`
	if _, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Name: "动态绑定模板", DraftDocument: []byte(tplDoc),
	}); err != nil {
		t.Fatalf("创建模板失败: %v", err)
	}
	entity, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Slug: "override-bind",
		Data: map[string]any{"title": "初始标题", "excerpt": "初始摘要"},
	})
	if err != nil {
		t.Fatalf("创建实体失败: %v", err)
	}
	siteID := defaultSiteIDForProject(t, db, project.ID)
	inst, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: project.ID, SiteID: siteID, EntityType: "article", EntityID: entity.ID, URLPath: "/override-bind",
	})
	if err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}

	// 1. 仅改写了 h1（在前端已解绑 h1.text），保留 b1.bindings.text，默认 FreezeBindings=false。
	overrideDoc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"手写自定义标题","tag":"h1"}},{"id":"b1","type":"core.badge","props":{"text":"模板摘要"},"bindings":{"text":{"field":"article.excerpt"}}}]}`
	save := func(doc string, version int64) (*presentationdto.InstanceResp, error) {
		req := presentationdto.WorkbenchSaveReq{
			ProjectID: project.ID, ID: inst.ID, DraftDocument: []byte(doc), ConfirmDetach: true, ExpectedVersion: version,
		}
		return presSvc.SaveOverrideDocument(ctx, req.Override())
	}
	firstDoc := strings.Replace(overrideDoc, "手写自定义标题", "手写初稿", 1)
	first, err := save(firstDoc, inst.DraftVersion)
	if err != nil || first.RenderMode != presentationmodel.RenderModeDocument || first.DraftVersion != inst.DraftVersion+1 {
		t.Fatalf("首次保存应转独立文档并推进版本: %+v err=%v", first, err)
	}
	second, err := save(overrideDoc, first.DraftVersion)
	if err != nil || second.DraftVersion != first.DraftVersion+1 {
		t.Fatalf("用首次返回的版本继续保存失败: %+v err=%v", second, err)
	}
	for _, version := range []int64{first.DraftVersion, 0} {
		stale, err := save(firstDoc, version)
		status, _ := facing.StatusOf(err)
		fact, _ := facing.FactOf(err)
		if stale != nil || status != http.StatusConflict || fact.Key != presentationenums.ErrDraftClash {
			t.Fatalf("旧版本 %d 必须返回 409 草稿冲突: %+v err=%v", version, stale, err)
		}
	}
	current, err := presentationmodel.NewModel(db).GetInstance(ctx, project.ID, inst.ID)
	if err != nil || current.DraftVersion != second.DraftVersion || !strings.Contains(string(current.OverrideDocument), "手写自定义标题") {
		t.Fatalf("旧版本不能覆盖已保存的文档或推进版本: %+v err=%v", current, err)
	}

	// 2. 更新实体数据后 Rebuild：独立文档未修改的 b1.bindings.text 应继续跟随新摘要，同时保留手写标题。
	if _, err := contentSvc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: project.ID, ID: entity.ID,
		Data: map[string]any{"title": "后端改标题不影响手写", "excerpt": "全新摘要实时同步"},
	}); err != nil {
		t.Fatalf("更新文章失败: %v", err)
	}
	if _, err := presSvc.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: project.ID, SiteID: siteID, EntityID: entity.ID}); err != nil {
		t.Fatalf("重建实例失败: %v", err)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	pubStore, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	art, _, err := pubStore.ActiveArtifact(store, "/override-bind")
	if err != nil || art == nil {
		t.Fatalf("读取活跃产物失败: %v", err)
	}
	html := string(art.Entries["index.html"])
	if !strings.Contains(html, "手写自定义标题") {
		t.Fatalf("手写标题应保留，实际 HTML:\n%s", html)
	}
	if !strings.Contains(html, "全新摘要实时同步") {
		t.Fatalf("未解绑的 excerpt 绑定应实时更新，实际 HTML:\n%s", html)
	}

	// 3. 即使文档本身没变，显式传入 FreezeBindings=true 也应穿透短路并固化绑定快照。
	if _, err := presSvc.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{
		ProjectID: project.ID, InstanceID: inst.ID, Document: []byte(overrideDoc), ConfirmDetach: true, FreezeBindings: true,
	}); err != nil {
		t.Fatalf("显式全量固化失败: %v", err)
	}
	stored, err := presentationmodel.NewModel(db).GetInstance(ctx, project.ID, inst.ID)
	if err != nil {
		t.Fatalf("查询实例失败: %v", err)
	}
	if strings.Contains(string(stored.OverrideDocument), `"bindings"`) {
		t.Fatalf("显式固化后不应保留 bindings，实际 %s", string(stored.OverrideDocument))
	}
	if _, err := contentSvc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: project.ID, ID: entity.ID,
		Data: map[string]any{"title": "再次改标题", "excerpt": "固化后不再跟随"},
	}); err != nil {
		t.Fatalf("二次更新文章失败: %v", err)
	}
	if _, err := presSvc.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: project.ID, SiteID: siteID, EntityID: entity.ID}); err != nil {
		t.Fatalf("二次重建失败: %v", err)
	}
	art2, _, err := pubStore.ActiveArtifact(store, "/override-bind")
	if err != nil || art2 == nil {
		t.Fatalf("读取固化后产物失败: %v", err)
	}
	html2 := string(art2.Entries["index.html"])
	bodyIdx := strings.Index(html2, "<body")
	body2 := html2
	if bodyIdx >= 0 {
		body2 = html2[bodyIdx:]
	}
	if !strings.Contains(body2, "全新摘要实时同步") || strings.Contains(body2, "固化后不再跟随") {
		t.Fatalf("固化后页面主体应保持静态快照值「全新摘要实时同步」，实际 body:\n%s", body2)
	}

	// 4. 一键恢复跟随云模板。
	reapplied, err := presSvc.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		ProjectID: project.ID, InstanceID: inst.ID,
	})
	if err != nil {
		t.Fatalf("ReapplyPreset 失败: %v", err)
	}
	if reapplied.RenderMode != presentationmodel.RenderModeTemplate {
		t.Fatalf("恢复后期望 template 模式，实际 %q", reapplied.RenderMode)
	}
}
