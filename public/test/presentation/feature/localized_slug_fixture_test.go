package feature

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"go_wp/internal/builder/publish"
	buildservice "go_wp/internal/module/build/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	l10nservice "go_wp/internal/module/l10n/service"
	navigationservice "go_wp/internal/module/navigation/service"
	pageservice "go_wp/internal/module/page/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

// newLocalizedSlugFixture 装配一条带 l10n 的展示实例链路：
// 工程启用 zh-CN/en-US，实例按 /menu-fence 发布，slug 槽位归 l10n 服务。
func newLocalizedSlugFixture(t *testing.T) *localizedSlugFixture {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db, err := support.NewPGTestDB(t)
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用：%v", err)
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "本地化 slug 工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	if err := db.Exec(
		"INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) "+
			"VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now()) "+
			"ON CONFLICT (project_id, lang) DO UPDATE SET enabled = true",
		project.ID, project.ID,
	).Error; err != nil {
		t.Fatalf("启用工程语言失败: %v", err)
	}

	contentSvc := contentservice.NewService(db, nil, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contentSvc.RegisterEntityTypes(registry); err != nil {
		t.Fatalf("注册实体类型失败: %v", err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	pubSvc := pubservice.NewService(db)
	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil, pubSvc)

	l10nRegistry := l10n.NewRegistry()
	l10nSvc := l10nservice.New(l10nservice.Deps{
		DB: db, Registry: l10nRegistry,
		SlugPolicy: func(ctx context.Context, projectID string) (publish.SlugPolicy, error) {
			langs, lerr := projects.EnabledLangs(ctx, projectID)
			if lerr != nil {
				return publish.SlugPolicy{}, lerr
			}
			defaultLang, lerr := projects.DefaultLocale(ctx, projectID)
			if lerr != nil {
				return publish.SlugPolicy{}, lerr
			}
			rule := pipeline.LangURLRuleForProjectWithDefault(ctx, projects, projectID, defaultLang)
			return publish.SlugPolicy{Rule: rule, Langs: langs}, nil
		},
	})

	navSvc := navigationservice.NewService(db, projects)
	presSvc.Link(presentationservice.PresentationLinkDeps{
		Navigation: navSvc,
		L10n:       l10nSvc,
	})
	if err := l10nRegistry.RegisterProvider(presSvc.L10nProvider()); err != nil {
		t.Fatalf("注册展示实例 Provider 失败: %v", err)
	}

	if _, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Name: "本地化 slug 模板",
		DraftDocument: []byte(localizedSlugDoc("模板标题")),
	}); err != nil {
		t.Fatalf("创建模板失败: %v", err)
	}
	entity, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Slug: "menu-fence",
		Data: map[string]any{"title": "栅栏实体"},
	})
	if err != nil {
		t.Fatalf("创建实体失败: %v", err)
	}
	siteID := defaultSiteIDForProject(t, db, project.ID)
	inst, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: project.ID, SiteID: siteID, EntityType: "article", EntityID: entity.ID, URLPath: "/menu-fence",
	})
	if err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}
	_ = buildservice.NewService
	_ = uuid.NewString
	_ = pageservice.NewService
	return &localizedSlugFixture{db: db, pres: presSvc, l10n: l10nSvc, projectID: project.ID, siteID: siteID, instance: inst.ID}
}
