package unit

import (
	"context"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"

	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/builder/core"
	"go_wp/public/test/support"

	masterdataservice "go_wp/internal/module/masterdata/service"

	"gorm.io/gorm"
)

func seoDoc(seoFields string) string {
	settings := "{\"layout\":{\"mode\":\"full\"}"
	if seoFields != "" {
		settings += ",\"seo\":" + seoFields
	}
	settings += "}"
	return "{\"settings\":" + settings + ",\"root\":[{\"id\":\"body\",\"type\":\"core.heading\",\"props\":{\"text\":\"正文标记\",\"tag\":\"h2\"}}]}"
}

func createSEOArticle(t *testing.T, f *presFixture, slug string, data map[string]any) string {
	t.Helper()
	e, err := f.content.Create(context.Background(), &contentdto.CreateReq{
		ProjectID: f.projectID, EntityType: "article", Slug: slug, Data: data,
	})
	if err != nil {
		t.Fatalf("创建文章实体失败: %v", err)
	}
	return e.ID
}

func createSEOTemplate(t *testing.T, templates contenttemplatecontract.ContentTemplateService,
	projectID, entityType, doc string) string {
	t.Helper()
	res, err := templates.Create(context.Background(), &contenttemplatedto.CreateReq{
		ProjectID: projectID, EntityType: entityType, Name: "SEO 测试模板",
		DraftDocument: []byte(doc),
	})
	if err != nil {
		t.Fatalf("创建模板失败: %v", err)
	}
	return res.ID
}

func containsAll(t *testing.T, html string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(html, w) {
			t.Fatalf("产物缺少 %q\n产物: %s", w, html)
		}
	}
}

func canonicalOf(html string) string {
	const prefix = "<link rel=\"canonical\" href=\""
	i := strings.Index(html, prefix)
	if i < 0 {
		return ""
	}
	rest := html[i+len(prefix):]
	j := strings.Index(rest, "\">")
	if j < 0 {
		return ""
	}
	return rest[:j]
}

var urlSEOFragments = []string{
	"<link rel=\"canonical\"",
	"<meta property=\"og:url\"",
	"<script type=\"application/ld+json\">",
}

func stripURLTags(html string) string {
	lines := strings.Split(html, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		skip := false
		for _, frag := range urlSEOFragments {
			if strings.HasPrefix(trimmed, frag) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func TestPresentationSEOArticleUsesEntityFields(t *testing.T) {
	f := newPresFixture(t)
	if f == nil {
		return
	}
	enableLangs(t, f, "zh-CN", "en-US")
	ctx := context.Background()
	tplID := createSEOTemplate(t, f.templates, f.projectID, "article", seoDoc(""))
	entityID := createSEOArticle(t, f, "seo-entity-fields", map[string]any{
		"title": "夏季衬衫", "excerpt": "轻薄透气",
		"author": "  编辑部 & 设计组  ", "authorBio": "不应进入结构化数据",
		"publishedAt": "2025-05-02", "updatedAt": "2025-05-03T12:30:00+08:00",
		"seoTitle": "夏季衬衫｜官方商城", "seoDescription": "轻薄透气，四季可穿",
	})
	const urlPath = "/articles/summer-shirt"
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: entityID,
		URLPath: urlPath, TemplateID: tplID,
	}); err != nil {
		t.Fatalf("创建文章发布实例失败: %v", err)
	}

	published := activeHTML(t, urlPath)
	containsAll(t, published,
		"<link rel=\"canonical\" href=\""+urlPath+"\">",
		"\"url\":\""+urlPath+"\"",
		`"mainEntityOfPage":{"@id":"`+urlPath+`","@type":"WebPage"}`,
	)
	english := activeHTML(t, "/en"+urlPath)
	containsAll(t, english,
		`<link rel="canonical" href="/en`+urlPath+`">`,
		`"mainEntityOfPage":{"@id":"/en`+urlPath+`","@type":"WebPage"}`,
	)

	preview, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: f.projectID, EntityType: "article", EntityID: entityID, TemplateID: tplID,
	})
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if got := canonicalOf(preview.HTML); got != "" || strings.Contains(preview.HTML, `"mainEntityOfPage"`) {
		t.Fatalf("预览不应输出 canonical，实际 %q", got)
	}
	for _, html := range []string{published, english, preview.HTML} {
		containsAll(t, html,
			`<title>夏季衬衫｜官方商城</title>`,
			`<meta name="description" content="轻薄透气，四季可穿">`,
			`<meta property="og:type" content="article">`,
			`<meta property="og:title" content="夏季衬衫｜官方商城">`,
			`<meta name="twitter:title" content="夏季衬衫｜官方商城">`,
			`<meta property="og:description" content="轻薄透气，四季可穿">`,
			`<meta name="twitter:description" content="轻薄透气，四季可穿">`,
			`<script type="application/ld+json">`,
			`"@type":"Article"`,
			`"author":{"name":"编辑部 \u0026 设计组"}`,
			`"datePublished":"2025-05-02"`,
			`"dateModified":"2025-05-03T12:30:00+08:00"`,
			`"name":"夏季衬衫｜官方商城"`,
			`"headline":"夏季衬衫｜官方商城"`,
			`"description":"轻薄透气，四季可穿"`,
		)
		if strings.Contains(html, "不应进入结构化数据") {
			t.Fatal("作者简介被带入无作者组件的模板")
		}
		for _, fallback := range []string{`<title>夏季衬衫</title>`, `content="夏季衬衫"`, `content="轻薄透气"`, `"name":"夏季衬衫"`, `"description":"轻薄透气"`} {
			if strings.Contains(html, fallback) {
				t.Fatalf("已设置文章 SEO，产物不应同时输出回退字段 %q\n产物: %s", fallback, html)
			}
		}
	}

	again, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: f.projectID, EntityType: "article", EntityID: entityID, TemplateID: tplID,
	})
	if err != nil {
		t.Fatalf("二次预览失败: %v", err)
	}
	if again.HTML != preview.HTML {
		t.Fatal("同一输入的两次预览字节不一致（构建不确定）")
	}
}

func TestPresentationSEOArticleFallsBackToMainFields(t *testing.T) {
	f := newPresFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	tplID := createSEOTemplate(t, f.templates, f.projectID, "article", seoDoc(""))
	entityID := createSEOArticle(t, f, "seo-fallback", map[string]any{
		"title": "夏季衬衫", "excerpt": "夏季摘要",
	})
	const urlPath = "/articles/fallback"
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: entityID,
		URLPath: urlPath, TemplateID: tplID,
	}); err != nil {
		t.Fatalf("创建文章发布实例失败: %v", err)
	}
	published := activeHTML(t, urlPath)
	containsAll(t, published,
		"<meta property=\"og:title\" content=\"夏季衬衫\">",
		"<meta property=\"og:description\" content=\"夏季摘要\">",
	)
	assertNoArticleMetadata(t, published)
	resolver, err := f.content.ResolverFor(core.WithBuildProjectID(ctx, f.projectID), "article", entityID)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"article.publishedAt", "article.updatedAt"} {
		if v, err := resolver.ResolveString(field); err != nil || v == "" {
			t.Fatalf("正文原有的时间展示回退丢失，%s=%q, err=%v", field, v, err)
		}
	}
}

func assertNoArticleMetadata(t *testing.T, html string) {
	t.Helper()
	for _, key := range []string{`"author":`, `"datePublished":`, `"dateModified":`} {
		if strings.Contains(html, key) {
			t.Fatalf("不应推断文章元数据 %s，产物 %s", key, html)
		}
	}
}

func TestPresentationSEOArticleInvalidMetadata(t *testing.T) {
	f := newPresFixture(t)
	if f == nil {
		return
	}
	tplID := createSEOTemplate(t, f.templates, f.projectID, "article", seoDoc(""))
	entityID := createSEOArticle(t, f, "invalid-metadata", map[string]any{
		"title": "错误元数据", "author": []any{"不可作为署名"},
		"publishedAt": "2025-02-29", "updatedAt": "2025-05-02T12:00:00",
	})
	const urlPath = "/articles/invalid-metadata"
	if _, err := f.pres.CreateInstance(context.Background(), &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: entityID,
		URLPath: urlPath, TemplateID: tplID,
	}); err != nil {
		t.Fatal(err)
	}
	published := activeHTML(t, urlPath)
	containsAll(t, published, `"@type":"Article"`, `"headline":"错误元数据"`)
	assertNoArticleMetadata(t, published)
}

func TestPresentationSEOArticleKeepsTemplateValuesWhenEntityEmpty(t *testing.T) {
	f := newPresFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	tplID := createSEOTemplate(t, f.templates, f.projectID, "article",
		seoDoc("{\"title\":\"模板标题\",\"description\":\"模板描述\",\"canonical\":\"/static-from-template\"}"))

	entityID := createSEOArticle(t, f, "seo-keep-template", map[string]any{"focusKeyword": "衬衫"})
	const urlPath = "/articles/instance-path"
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: entityID,
		URLPath: urlPath, TemplateID: tplID,
	}); err != nil {
		t.Fatalf("创建文章发布实例失败: %v", err)
	}
	published := activeHTML(t, urlPath)
	containsAll(t, published,
		"<meta property=\"og:title\" content=\"模板标题\">",
		"<meta property=\"og:description\" content=\"模板描述\">",
	)
	if got := canonicalOf(published); got != urlPath {
		t.Fatalf("canonical 应为实例线上路径 %q，实际 %q", urlPath, got)
	}
	if strings.Contains(published, "/static-from-template") {
		t.Fatalf("模板里手填的 canonical 不应出现在自动发布产物中\n产物: %s", published)
	}

	const otherPath = "/articles/other-path"
	entity2 := createSEOArticle(t, f, "seo-second", map[string]any{"title": "第二篇"})
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: entity2,
		URLPath: otherPath, TemplateID: tplID,
	}); err != nil {
		t.Fatalf("创建第二个发布实例失败: %v", err)
	}
	if got := canonicalOf(activeHTML(t, otherPath)); got != otherPath {
		t.Fatalf("canonical 应随实例路径变化，实际 %q", got)
	}
}

type seoProductFixture struct {
	db        *gorm.DB
	products  *productservice.Service
	templates contenttemplatecontract.ContentTemplateService
	pres      *presentationservice.Service
	projectID string
	siteID    string
}

func newSEOProductFixture(t *testing.T) *seoProductFixture {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "商品 SEO 测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	registry := core.NewEntitySourceRegistry()
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), l10nservice.New(l10nservice.Deps{DB: db}))
	if err := products.RegisterEntityTypes(registry); err != nil {
		t.Fatalf("注册商品实体类型失败: %v", err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil,
		pubservice.NewService(db), presentationservice.WithPerformanceAudit(support.MobileAudit))
	siteSvc := projectservice.NewSiteService(db, nil)
	presSvc.Link(presentationservice.PresentationLinkDeps{Sites: siteSvc})
	site, err := siteSvc.GetDefaultSite(ctx, project.ID)
	if err != nil || site == nil || site.ID == "" {
		t.Fatalf("获取测试工程默认站点失败: %v", err)
	}
	return &seoProductFixture{
		db: db, products: products, templates: tplSvc, pres: presSvc, projectID: project.ID, siteID: site.ID,
	}
}

func (f *seoProductFixture) createSEOProduct(t *testing.T, slug string) string {
	t.Helper()
	desc, err := json.Marshal(map[string]string{"html": "<p>纯棉   透气</p><p>四季可穿</p>"})
	if err != nil {
		t.Fatalf("描述编码失败: %v", err)
	}
	price := 99.0
	res, err := f.products.Create(context.Background(), &productdto.CreateReq{
		ProjectID: f.projectID, Name: "夏季衬衫", Slug: slug,
		Description: desc, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("创建商品失败: %v", err)
	}
	return res.ID
}

func TestPresentationSEOProductUsesEntityFields(t *testing.T) {
	f := newSEOProductFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	tplID := createSEOTemplate(t, f.templates, f.projectID, "product", seoDoc(""))
	productID := f.createSEOProduct(t, "summer-shirt")
	const urlPath = "/products/summer-shirt"
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: productID,
		URLPath: urlPath, TemplateID: tplID,
	}); err != nil {
		t.Fatalf("创建商品发布实例失败: %v", err)
	}
	published := activeHTML(t, urlPath)
	containsAll(t, published,
		"<link rel=\"canonical\" href=\""+urlPath+"\">",
		"<meta property=\"og:type\" content=\"product\">",
		"<meta property=\"og:title\" content=\"夏季衬衫\">",

		"<meta property=\"og:description\" content=\"纯棉 透气 四季可穿\">",
		"<script type=\"application/ld+json\">",
		"\"@type\":\"Product\"",
	)
	if strings.Contains(published, "&lt;p&gt;") {
		t.Fatalf("meta 描述不应带 HTML 标签转义产物\n产物: %s", published)
	}

	preview, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: f.projectID, EntityType: "product", EntityID: productID, TemplateID: tplID,
	})
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if got := canonicalOf(preview.HTML); got != "" {
		t.Fatalf("预览不应输出 canonical，实际 %q", got)
	}
	containsAll(t, preview.HTML, "<meta property=\"og:type\" content=\"product\">")
}

func TestPresentationSEOProductJSONLDContainsOffers(t *testing.T) {
	f := newSEOProductFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	tplID := createSEOTemplate(t, f.templates, f.projectID, "product", seoDoc(""))
	productID := f.createSEOProduct(t, "offer-shirt")
	const urlPath = "/products/offer-shirt"
	if _, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: productID,
		URLPath: urlPath, TemplateID: tplID,
	}); err != nil {
		t.Fatalf("创建商品发布实例失败: %v", err)
	}
	published := activeHTML(t, urlPath)
	containsAll(t, published,
		"<script type=\"application/ld+json\">",
		"\"@type\":\"Product\"",
		"\"offers\":",
		"\"@type\":\"Offer\"",
		"\"price\":\"99\"",
		"\"priceCurrency\":\"CNY\"",
		"\"url\":\""+urlPath+"\"",
	)
	if strings.Contains(published, `"availability":`) {
		t.Fatal("只有展示规格的商品不能断言本站有货或缺货")
	}
}
