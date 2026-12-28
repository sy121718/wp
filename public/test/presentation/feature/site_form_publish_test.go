package feature

import (
	"context"
	"go_wp/pkg/pagination"
	"strings"
	"testing"

	buildservice "go_wp/internal/module/build/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationservice "go_wp/internal/module/navigation/service"
	pageservice "go_wp/internal/module/page/service"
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
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

func newPresentationFormFixture(t *testing.T) *menuFenceFixtureWithSite {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db, err := support.NewPGTestDB(t)
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用：%v", err)
		return nil
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "表单发布测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	defaultSite, err := projectservice.NewSiteService(db, nil).GetDefaultSite(ctx, project.ID)
	if err != nil || defaultSite == nil || strings.TrimSpace(defaultSite.ID) == "" {
		t.Fatalf("获取默认站点失败: site=%+v err=%v", defaultSite, err)
	}
	contentSvc := contentservice.NewService(db, nil, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contentSvc.RegisterEntityTypes(registry); err != nil {
		t.Fatalf("注册实体类型失败: %v", err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	pubSvc := pubservice.NewService(db)
	var routes pubcontract.PublicationService = pubSvc
	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil, routes)

	navSvc := navigationservice.NewService(db, projects)
	presSvc.Link(presentationservice.PresentationLinkDeps{Navigation: navSvc})
	navSvc.Link(navigationservice.NavigationLinkDeps{WritePorts: navigationservice.NavigationWriteDeps{
		Pages:     pageservice.NewService(db, nil, nil, projects, nil, nil, nil, nil),
		Instances: presSvc,
		Queue:     buildservice.NewService(db),
	}})

	if _, err := navSvc.Create(ctx, &navigationdto.CreateReq{
		ProjectID: project.ID, SiteID: defaultSite.ID, Title: "表单测试菜单", Path: "/form-menu", Kind: "header",
	}); err != nil {
		t.Fatalf("创建导航项失败: %v", err)
	}
	if _, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Name: "表单测试模板", DraftDocument: []byte(menuFenceDoc),
	}); err != nil {
		t.Fatalf("创建模板失败: %v", err)
	}
	entity, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Slug: "form-publish", Data: map[string]any{"title": "表单实体"},
	})
	if err != nil {
		t.Fatalf("创建实体失败: %v", err)
	}
	inst, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: project.ID, SiteID: defaultSite.ID, EntityType: "article", EntityID: entity.ID, URLPath: "/form-publish",
	})
	if err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}
	return &menuFenceFixtureWithSite{
		menuFenceFixture: menuFenceFixture{
			db: db, model: presentationmodel.NewModel(db), pres: presSvc,
			projectID: project.ID, instance: inst.ID, entity: entity.ID,
		},
		siteID: defaultSite.ID,
	}
}

type menuFenceFixtureWithSite struct {
	menuFenceFixture
	siteID string
}

func TestPresentationFormFollowsPublishedLanguageAndRollback(t *testing.T) {
	f := newPresentationFormFixture(t)
	ctx := context.Background()
	if err := f.db.Exec("INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now()) ON CONFLICT (project_id,lang) DO NOTHING", f.projectID, f.projectID).Error; err != nil {
		t.Fatal(err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"contact","type":"core.form","props":{"fields":[{"type":"text","label":"留言","name":"note","required":true}]}}]}`
	publishDoc := func(d string) *presentationdto.InstanceResp {
		t.Helper()
		res, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(d), ConfirmDetach: true})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	spaceRoot, err := publish.SpaceRoot(publish.ActiveRoot(), f.siteID)
	if err != nil {
		t.Fatalf("计算站点发布空间失败: %v", err)
	}
	publication := &publish.LocalPublicationStore{ActiveRoot: spaceRoot}
	entry := func(inst *presentationdto.InstanceResp, lang string) (string, string, string) {
		t.Helper()
		for _, p := range inst.Publications {
			if p.Lang != lang {
				continue
			}
			a, _, err := publication.ActiveArtifact(store, p.ActivePath)
			if err != nil || a == nil {
				t.Fatalf("读取激活产物 %s: %v", p.ActivePath, err)
			}
			if a.Hash != p.ArtifactHash || a.Manifest.SourceType != publish.SourceTypePresentation || a.Manifest.SourceID != f.instance || a.Manifest.References.ProjectID != f.projectID || a.Manifest.Lang != lang || a.CanonicalPath != p.ActivePath {
				t.Fatalf("产物归属与实际语言入口不一致: %+v", p)
			}
			for k, decl := range a.Manifest.Forms {
				if decl.Instance == "contact" && strings.Contains(string(a.Entries["index.html"]), `name="_form" value="`+k+`"`) {
					return p.ActivePath, k, a.Hash
				}
			}
		}
		t.Fatalf("未找到 %s 的渲染表单", lang)
		return "", "", ""
	}
	submitWithSite := func(siteID, path, key, field string, stale bool) {
		t.Helper()
		e := f.pres.SubmitSiteForm(ctx, &presentationdto.SiteFormSubmitReq{
			ProjectID: f.projectID, SourceSiteID: siteID, PagePath: path, Contract: key,
			Fields: map[string]string{field: "Hello"}, IPHash: "instance-test",
		}, nil)
		if !stale && e != nil {
			t.Fatal(e)
		}
		if stale {
			if status, _ := facing.StatusOf(e); status != 409 || !strings.Contains(e.Error(), presentationenums.ErrSiteFormStale) {
				t.Fatalf("期望旧版本/不可信站点冲突: %v", e)
			}
		}
	}
	submit := func(path, key, field string, stale bool) {
		t.Helper()
		submitWithSite(f.siteID, path, key, field, stale)
	}
	first := publishDoc(doc)
	en, old, hash := entry(first, "en-US")
	zh, zhOld, _ := entry(first, "zh-CN")
	if en == zh || old == zhOld {
		t.Fatal("两种语言不能共用 URL 或契约")
	}
	// 缺少可信 SourceSiteID 的提交必须 fail-closed（409）且不落库。
	submitWithSite("", en, old, "note", true)
	submit(en, old, "note", false)
	submit(zh, old, "note", true)
	// 编辑预览可以展示未提交的覆盖内容，但不能得到线上版本或影响当前收件。
	changed := strings.ReplaceAll(doc, `"name":"note"`, `"name":"email"`)
	preview, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{ProjectID: f.projectID, InstanceID: f.instance, DraftDocument: []byte(changed)})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(preview.HTML, old) || !strings.Contains(preview.HTML, `name="email"`) {
		t.Fatal("预览没有显示草稿，或签发了线上契约")
	}
	submit(en, old, "note", false)
	next := publishDoc(changed)
	_, newer, _ := entry(next, "en-US")
	_, zhNewer, _ := entry(next, "zh-CN")
	submit(en, old, "note", true)
	submit(en, newer, "email", false)
	restored, err := f.pres.RollbackArtifact(ctx, &presentationdto.RollbackArtifactReq{ProjectID: f.projectID, InstanceID: f.instance, TargetHash: hash})
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := entry(restored, "en-US")
	_, other, _ := entry(restored, "zh-CN")
	if after != old || other != zhNewer || restored.ArtifactID != next.ArtifactID {
		t.Fatal("回滚未恢复目标入口或改动了默认语言")
	}
	submit(en, newer, "email", true)
	submit(en, old, "note", false)
	src := presentationmodel.FormSubmissionSource{ProjectID: f.projectID, SourceType: publish.SourceTypePresentation, SourceID: f.instance, Locale: "en-US"}
	rows, receiptCount, err := presentationmodel.NewModel(f.db).ListFormSubmissions(ctx, presentationmodel.FormSubmissionFilter{Source: src, Instance: "contact"}, pagination.ByPage(1, 10))
	if err != nil || receiptCount != 4 {
		t.Fatalf("收件数错误：%d %v", receiptCount, err)
	}
	for _, row := range rows {
		if row.FormNodeID != "contact" || row.Locale != "en-US" || row.ProjectID != f.projectID {
			t.Fatalf("来源记录错误: %+v", row)
		}
		if row.SourceSiteID == nil || *row.SourceSiteID != f.siteID {
			t.Fatalf("来源站点归属错误: %+v", row)
		}
	}
}
