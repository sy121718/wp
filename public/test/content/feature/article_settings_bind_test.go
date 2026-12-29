package feature

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	blockservice "go_wp/internal/module/block/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"go_wp/public/test/support"
)

// articleBindFixture 是文章设置页绑定所需的真实链路：内容服务 + 云模板 + 发布服务。
type articleBindFixture struct {
	contents  *contentservice.Service
	templates contenttemplatecontract.ContentTemplateService
	pres      *presentationservice.Service
	projectID string
	siteID    string
}

func newArticleBindFixture(t *testing.T) *articleBindFixture {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "文章绑定测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	defaultSite, err := projectservice.NewSiteService(db, nil).GetDefaultSite(ctx, project.ID)
	if err != nil || defaultSite == nil || defaultSite.ID == "" {
		t.Fatalf("获取测试工程默认站点失败: site=%+v err=%v", defaultSite, err)
	}

	registry := core.NewEntitySourceRegistry()
	contents := contentservice.NewService(db, nil, nil)
	contents.Link(contentservice.ContentLinkDeps{Projects: projects})
	if rerr := contents.RegisterEntityTypes(registry); rerr != nil {
		t.Fatalf("注册文章实体源失败: %v", rerr)
	}
	collections, cerr := contentservice.NewCollectionRegistry(contents)
	if cerr != nil {
		t.Fatalf("构造集合注册表失败: %v", cerr)
	}
	templates := contenttemplateservice.NewService(db, projects, registry)
	blocks := blockservice.NewService(db, projects, nil)
	pres := presentationservice.NewService(db, templates, registry, projects, blocks,
		pubservice.NewService(db), presentationservice.WithPerformanceAudit(support.MobileAudit))
	pres.Link(presentationservice.PresentationLinkDeps{Sites: projectservice.NewSiteService(db, nil), Collections: collections})
	return &articleBindFixture{
		contents: contents, templates: templates, pres: pres,
		projectID: project.ID, siteID: defaultSite.ID,
	}
}

func articleBindDoc(marker string) string {
	return "{\"settings\":{\"layout\":{\"mode\":\"full\"}},\"root\":[" +
		"{\"id\":\"mark\",\"type\":\"core.heading\",\"props\":{\"text\":\"" + marker + "\",\"tag\":\"h2\"}}," +
		"{\"id\":\"title\",\"type\":\"core.heading\",\"props\":{\"tag\":\"h1\"},\"bindings\":{\"text\":{\"field\":\"article.title\"}}}]}"
}

func (f *articleBindFixture) createArticle(t *testing.T, slug, title string) string {
	t.Helper()
	res, err := f.contents.Create(context.Background(), &contentdto.CreateReq{
		ProjectID:  f.projectID,
		EntityType: "article",
		Slug:       slug,
		Data:       map[string]any{"title": title, "body": "<p>" + title + "正文</p>", "excerpt": title + "摘要"},
	})
	if err != nil {
		t.Fatalf("创建文章失败: %v", err)
	}
	return res.ID
}

// 文章设置页勾选默认详情模板 → 新建实例按新默认发布；已有实例单条切换后重发布换排版。
func TestArticleSettingsTemplateBindRepublishesDetail(t *testing.T) {
	f := newArticleBindFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	before, err := f.templates.Create(ctx, &contenttemplatedto.CreateReq{
		EntityType: "article", Name: "绑定前文章模板", ProjectID: f.projectID,
		DraftDocument: json.RawMessage(articleBindDoc("ART-BEFORE")),
	})
	if err != nil {
		t.Fatalf("创建绑定前模板失败: %v", err)
	}
	after, err := f.templates.Create(ctx, &contenttemplatedto.CreateReq{
		EntityType: "article", Name: "绑定后文章模板", ProjectID: f.projectID,
		DraftDocument: json.RawMessage(articleBindDoc("ART-AFTER")),
	})
	if err != nil {
		t.Fatalf("创建绑定后模板失败: %v", err)
	}

	if _, err := f.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: before.ID}); err != nil {
		t.Fatalf("设为默认文章详情模板失败: %v", err)
	}
	first := f.createArticle(t, "bind-before", "绑定前文章")
	inst, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: first, URLPath: "/a/bind-before",
	})
	if err != nil {
		t.Fatalf("创建文章发布实例失败: %v", err)
	}
	if html := articleActiveHTML(t, f.siteID, "/a/bind-before"); !strings.Contains(html, "ART-BEFORE") {
		t.Fatalf("首次发布应使用绑定前的默认模板，实际: %s", html)
	}

	activation := &contenttemplatedto.ActivateReq{ID: after.ID, Scope: &contenttemplatedto.ActivationScope{ProjectID: f.projectID, EntityType: "product", TemplateRole: "detail"}}
	if _, err := f.templates.Activate(ctx, activation); err == nil {
		t.Fatal("商品设置不能激活文章模板")
	}
	got, err := f.templates.ResolveTemplateScoped(ctx, f.projectID, "article")
	if err != nil || got.TemplateID != before.ID {
		t.Fatalf("实体类型错配后默认模板被改变 %v %v", got, err)
	}
	activation.Scope.EntityType = "article"
	if _, err := f.templates.Activate(ctx, activation); err != nil {
		t.Fatalf("切换默认文章详情模板失败: %v", err)
	}
	// 工程级解析：库里有多个工程时（defaults.sql 会补默认站点），无工程上下文的
	// ResolveTemplate 无法判定归属，必然报 ErrProjRequired。
	resolved, err := f.templates.ResolveTemplateScoped(ctx, f.projectID, "article")
	if err != nil {
		t.Fatalf("解析默认文章详情模板失败: %v", err)
	}
	if resolved.TemplateID != after.ID {
		t.Fatalf("默认模板应切到绑定后的模板，实际 %q", resolved.TemplateID)
	}

	second := f.createArticle(t, "bind-after", "绑定后文章")
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: second, URLPath: "/a/bind-after",
	}); err != nil {
		t.Fatalf("创建第二个文章发布实例失败: %v", err)
	}
	if html := articleActiveHTML(t, f.siteID, "/a/bind-after"); !strings.Contains(html, "ART-AFTER") {
		t.Fatalf("默认模板切换后新实例应使用新模板，实际: %s", html)
	}

	if _, err := f.pres.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: f.projectID, TemplateID: after.ID,
	}); err != nil {
		t.Fatalf("单条切换模板后重发布失败: %v", err)
	}
	html := articleActiveHTML(t, f.siteID, "/a/bind-before")
	if !strings.Contains(html, "ART-AFTER") || strings.Contains(html, "ART-BEFORE") {
		t.Fatalf("单条切换后产物应换成新模板排版，实际: %s", html)
	}
}

func articleActiveHTML(t *testing.T, siteID, urlPath string) string {
	t.Helper()
	spaceRoot, err := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatalf("计算站点 %s 产物空间失败: %v", siteID, err)
	}
	rel := strings.TrimPrefix(urlPath, "/")
	b, err := os.ReadFile(filepath.Join(spaceRoot, rel, "index.html"))
	if err != nil {
		t.Fatalf("读取激活产物 %s (site=%s) 失败: %v", urlPath, siteID, err)
	}
	return string(b)
}
