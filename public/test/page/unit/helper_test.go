package unit

import (
	"context"
	"sync"
	"testing"

	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	buildservice "go_wp/internal/module/build/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	navigationservice "go_wp/internal/module/navigation/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"

	"go_wp/public/test/support"

	"gorm.io/gorm"
)

const pageDocument = `{"settings":{"layout":{"mode":"full"}},"root":[]}`

const headingDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"你好"}}]}`

func newPageService(t *testing.T) (*gorm.DB, *pageservice.Service, *projectservice.Service, string) {
	t.Helper()
	return newPageServiceWithRouter(t, nil)
}

func newPageServiceWithRoutes(t *testing.T) (*gorm.DB, *pageservice.Service, pubcontract.PublicationService, string) {
	t.Helper()
	var routes pubcontract.PublicationService
	db, svc, _, projectID := newPageServiceWithRouter(t, func(r pubcontract.PublicationService) pubcontract.PublicationService {
		routes = r
		return r
	})
	if routes == nil {
		t.Fatal("页面服务装配未提供路由契约")
	}
	return db, svc, routes, projectID
}

func newPageServiceWithRouter(t *testing.T, wrap func(pubcontract.PublicationService) pubcontract.PublicationService) (*gorm.DB, *pageservice.Service, *projectservice.Service, string) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	recordDefaultSite(t, db, project.ID)

	if err := db.Exec(`DELETE FROM themes WHERE project_id = ?`, project.ID).Error; err != nil {
		t.Fatalf("清理默认主题失败: %v", err)
	}
	artifacts := artifactservice.NewService(db)
	artifacts.Link(artifactservice.ArtifactLinkDeps{
		ExternalContent: func(context.Context, []string) ([]string, error) { return nil, nil },
	})
	var routes pubcontract.PublicationService = pubservice.NewService(db)
	if wrap != nil {
		routes = wrap(routes)
	}
	blocks := blockservice.NewService(db, projects, nil)

	navSvc := navigationservice.NewService(db, projects)

	pages := pageservice.NewService(db, artifacts, routes, projects, blocks, nil, navSvc, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pages.Link(pageservice.PageLinkDeps{
		Sites:          projectservice.NewSiteService(db, nil),
		ArtifactOwners: func(context.Context) ([]string, error) { return nil, nil },
	})
	return db, pages, projects, project.ID
}

// newPageServiceWithTemplates 装配结构模板通道：页面写守卫（模板存在性复核）
// 与构建期结构槽位解析都接在真实 contenttemplate 服务上。
func newPageServiceWithTemplates(t *testing.T) (*gorm.DB, *pageservice.Service, *projectservice.Service, contenttemplatecontract.ContentTemplateService, string) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	recordDefaultSite(t, db, project.ID)
	if err := db.Exec(`DELETE FROM themes WHERE project_id = ?`, project.ID).Error; err != nil {
		t.Fatalf("清理默认主题失败: %v", err)
	}
	templates := contenttemplateservice.NewService(db, projects, nil)
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: templates})
	pages := pageservice.NewService(db,
		artifactservice.NewService(db),
		pubservice.NewService(db),
		projects,
		blockservice.NewService(db, projects, nil),
		nil,
		navigationservice.NewService(db, projects),
		nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pages.Link(pageservice.PageLinkDeps{TemplateExistence: templates, Sites: projectservice.NewSiteService(db, nil)})
	pages.Link(pageservice.PageLinkDeps{StructureTemplate: templates})
	return db, pages, projects, templates, project.ID
}

const emptyStructureDocument = `{"settings":{"layout":{"mode":"full"}},"root":[]}`

// createStructureTemplate 建一个真实结构模板：主题与页面文档引用它时，
// 写守卫与构建期解析都按真实数据工作，而不是拿假 id 试契约。
func createStructureTemplate(t *testing.T, svc contenttemplatecontract.ContentTemplateService, projectID, entityType, name, doc string) string {
	t.Helper()
	res, err := svc.Create(context.Background(), &contenttemplatedto.CreateReq{
		EntityType: entityType, Name: name, DraftDocument: []byte(doc), ProjectID: projectID,
	})
	if err != nil {
		t.Fatalf("创建结构模板(%s)失败: %v", name, err)
	}
	return res.ID
}

func createHeaderTemplate(t *testing.T, svc contenttemplatecontract.ContentTemplateService, projectID, name, doc string) string {
	t.Helper()
	return createStructureTemplate(t, svc, projectID, contenttemplatemodel.EntityTypeHeader, name, doc)
}

func createFooterTemplate(t *testing.T, svc contenttemplatecontract.ContentTemplateService, projectID, name, doc string) string {
	t.Helper()
	return createStructureTemplate(t, svc, projectID, contenttemplatemodel.EntityTypeFooter, name, doc)
}

func newPageServiceWithNavigationWrite(t *testing.T) (*gorm.DB, *pageservice.Service, *navigationservice.Service, *projectservice.Service, string) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	recordDefaultSite(t, db, project.ID)
	if err := db.Exec(`DELETE FROM themes WHERE project_id = ?`, project.ID).Error; err != nil {
		t.Fatalf("清理默认主题失败: %v", err)
	}
	routes := pubservice.NewService(db)
	blocks := blockservice.NewService(db, projects, nil)
	navSvc := navigationservice.NewService(db, projects)
	pages := pageservice.NewService(db,
		artifactservice.NewService(db),
		routes, projects, blocks, nil, navSvc, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pages.Link(pageservice.PageLinkDeps{Sites: projectservice.NewSiteService(db, nil)})

	instances := presentationservice.NewService(db, nil, nil, projects, blocks, routes)
	queue := buildservice.NewService(db)
	navSvc.Link(navigationservice.NavigationLinkDeps{WritePorts: navigationservice.NavigationWriteDeps{
		Pages:     pages,
		Instances: instances,
		Queue:     queue,
	}})
	return db, pages, navSvc, projects, project.ID
}

var projectDefaultSites sync.Map

func recordDefaultSite(t *testing.T, db *gorm.DB, projectID string) string {
	t.Helper()
	var siteID string
	if err := db.Raw(`SELECT id::text FROM sites WHERE project_id = ? AND is_default = true LIMIT 1`, projectID).Scan(&siteID).Error; err != nil {
		t.Fatalf("查询默认站点失败(%s): %v", projectID, err)
	}
	if siteID == "" {
		t.Fatalf("工程 %s 缺少默认站点", projectID)
	}
	projectDefaultSites.Store(projectID, siteID)
	return siteID
}

func defaultSiteIDOf(t *testing.T, projectID string) string {
	t.Helper()
	if v, ok := projectDefaultSites.Load(projectID); ok {
		return v.(string)
	}
	t.Fatalf("未登记工程 %s 的默认站点", projectID)
	return ""
}

func createPage(t *testing.T, svc *pageservice.Service, projectID, path, doc string) *pagedto.PageResp {
	t.Helper()
	created, err := svc.Create(context.Background(), &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: path, DraftDocument: []byte(doc),
	})
	if err != nil {
		t.Fatalf("创建 Page(%s) 失败: %v", path, err)
	}
	return created
}

func buildAndPublish(t *testing.T, svc *pageservice.Service, pageID string) string {
	t.Helper()
	ctx := context.Background()
	built, err := svc.Build(ctx, &pagedto.BuildReq{ID: pageID})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if _, err = svc.Publish(ctx, &pagedto.PublishReq{ID: pageID}); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	return built.StagedHash
}

func routeKind(t *testing.T, db *gorm.DB, projectID, path string) string {
	t.Helper()
	var kind string
	if err := db.Raw(`SELECT route_kind FROM page_routes WHERE project_id = ? AND path = ?`, projectID, path).Scan(&kind).Error; err != nil {
		t.Fatalf("查询路由失败: %v", err)
	}
	return kind
}
