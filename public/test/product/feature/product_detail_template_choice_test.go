package feature

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	producthttp "go_wp/internal/module/product/inbound/http"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"

	"github.com/google/uuid"
)

func detailDocWithMarker(marker string) string {
	return "{\"settings\":{\"layout\":{\"mode\":\"full\"}},\"root\":[" +
		"{\"id\":\"mark\",\"type\":\"core.heading\",\"props\":{\"text\":\"" + marker + "\",\"tag\":\"h2\"}}," +
		"{\"id\":\"pd\",\"type\":\"core.heading\",\"props\":{\"tag\":\"h1\"},\"bindings\":{\"text\":{\"field\":\"product.name\"}}}," +
		"{\"id\":\"pp\",\"type\":\"core.text\",\"props\":{\"mode\":\"plaintext\"},\"bindings\":{\"text\":{\"field\":\"product.priceRange\",\"before\":\"¥\"}}}]}"
}

func createNamedTemplate(t *testing.T, f *detailFixture, name, marker string) *contenttemplatedto.TemplateResp {
	t.Helper()
	res, err := f.templates.Create(context.Background(), &contenttemplatedto.CreateReq{
		EntityType: "product", Name: name, ProjectID: f.projectID,
		DraftDocument: json.RawMessage(detailDocWithMarker(marker)),
	})
	if err != nil {
		t.Fatalf("创建命名模板 %s 失败: %v", name, err)
	}
	return res
}

func (f *detailFixture) publishWithTemplate(t *testing.T, productID, urlPath, templateID string) *presentationdto.InstanceResp {
	t.Helper()
	inst, err := f.pres.CreateInstance(context.Background(), &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: productID,
		URLPath: urlPath, TemplateID: templateID,
	})
	if err != nil {
		t.Fatalf("按指定模板创建发布实例失败: %v", err)
	}
	return inst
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

func countRows(t *testing.T, db *gorm.DB, table, where string, args ...any) int {
	t.Helper()
	var n int64
	q := db.Table(table)
	if where != "" {
		q = q.Where(where, args...)
	}
	if err := q.Count(&n).Error; err != nil {
		t.Fatalf("统计 %s 失败: %v", table, err)
	}
	return int(n)
}

func activeFileExists(urlPath string) bool {
	_, err := os.Stat(filepath.Join(publish.ActiveRoot(), strings.TrimPrefix(urlPath, "/"), "index.html"))
	return err == nil
}

func activeSiteFileExists(t *testing.T, siteID, urlPath string) bool {
	t.Helper()
	spaceRoot, err := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatalf("计算站点 %s 产物空间失败: %v", siteID, err)
	}
	_, err = os.Stat(filepath.Join(spaceRoot, strings.TrimPrefix(urlPath, "/"), "index.html"))
	return err == nil
}

func activeSiteHTML(t *testing.T, siteID, urlPath string) string {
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

func instanceTemplateID(t *testing.T, f *detailFixture, instanceID string) string {
	t.Helper()
	var id string
	if err := f.db.Raw("SELECT template_id FROM presentation_instances WHERE id = ?", instanceID).Scan(&id).Error; err != nil {
		t.Fatalf("读取实例模板绑定失败: %v", err)
	}
	return id
}

func TestProductDetailMultiNamedTemplatesVersioned(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	activity := createNamedTemplate(t, f, "夏季活动详情页", "活动版式")
	minimal := createNamedTemplate(t, f, "极简详情页", "极简版式")

	list, err := f.templates.List(ctx, &contenttemplatedto.ListReq{EntityType: "product"})
	if err != nil {
		t.Fatalf("按类型列模板失败: %v", err)
	}
	if n := countDetailRole(list); n != 3 {
		t.Fatalf("同一商品类型下应有 3 套命名详情模板，实际 %d（列表 %d）", n, len(list))
	}
	names := map[string]bool{}
	for _, tpl := range list {
		names[tpl.Name] = true
	}
	for _, want := range []string{"商品详情页", "夏季活动详情页", "极简详情页"} {
		if !names[want] {
			t.Fatalf("模板清单应含 %q，实际 %v", want, names)
		}
	}

	if _, err = f.templates.Update(ctx, &contenttemplatedto.UpdateReq{
		ID: activity.ID, DraftDocument: json.RawMessage(detailDocWithMarker("活动版式 v2")),
	}); err != nil {
		t.Fatalf("更新命名模板失败: %v", err)
	}
	updated, err := f.templates.Get(ctx, &contenttemplatedto.GetReq{ID: activity.ID})
	if err != nil {
		t.Fatalf("读取命名模板失败: %v", err)
	}
	if updated.DraftVersion != 2 {
		t.Fatalf("被修改的模板应到 v2，实际 v%d", updated.DraftVersion)
	}
	untouched, err := f.templates.Get(ctx, &contenttemplatedto.GetReq{ID: minimal.ID})
	if err != nil {
		t.Fatalf("读取另一套模板失败: %v", err)
	}
	if untouched.DraftVersion != 1 {
		t.Fatalf("未被修改的模板应保持 v1，实际 v%d", untouched.DraftVersion)
	}

	got, err := f.templates.ResolveTemplateByIDScoped(ctx, f.projectID, minimal.ID)
	if err != nil {
		t.Fatalf("ResolveTemplateByID 失败: %v", err)
	}
	if got.TemplateID != minimal.ID || got.Version != 1 || got.TemplateName != "极简详情页" {
		t.Fatalf("按 ID 解析应得极简详情页 v1，实际 %+v", got)
	}
	if !strings.Contains(string(got.Document), "极简版式") {
		t.Fatalf("按 ID 解析应取该模板自己的文档: %s", got.Document)
	}

	if _, err = f.templates.ResolveTemplateByIDScoped(ctx, f.projectID, uuid.NewString()); err == nil {
		t.Fatalf("不存在的模板 ID 应报错")
	} else if !strings.Contains(err.Error(), contenttemplateenums.ErrNotFound) {
		t.Fatalf("错误应为未找到: %v", err)
	}
}

func TestProductPublishWithChosenTemplate(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	chosen := createNamedTemplate(t, f, "极简详情页", "极简版式")
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)

	inst := f.publishWithTemplate(t, productID, "/products/summer-shirt", chosen.ID)
	if inst.TemplateID != chosen.ID {
		t.Fatalf("实例应绑定指定模板 %s，实际 %s", chosen.ID, inst.TemplateID)
	}
	if got := instanceTemplateID(t, f, inst.ID); got != chosen.ID {
		t.Fatalf("落库的模板绑定应为指定模板，实际 %s", got)
	}
	html := activeSiteHTML(t, f.siteID, "/products/summer-shirt")
	if !strings.Contains(html, "极简版式") {
		t.Fatalf("产物应使用指定模板渲染: %s", html)
	}
	if !strings.Contains(html, "夏季衬衫") {
		t.Fatalf("产物仍应填入商品数据: %s", html)
	}
}

func TestProductPreviewBeforePublish(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	chosen := createNamedTemplate(t, f, "极简详情页", "极简版式")
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)

	res, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: f.projectID, EntityType: "product", EntityID: productID, TemplateID: chosen.ID,
	})
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if res.TemplateID != chosen.ID || res.TemplateVersion != 1 || res.TemplateName != "极简详情页" {
		t.Fatalf("预览响应应带上实际使用的模板与版本: %+v", res)
	}
	for _, want := range []string{"极简版式", "夏季衬衫", "¥99"} {
		if !strings.Contains(res.HTML, want) {
			t.Fatalf("预览 HTML 应含 %q: %s", want, res.HTML)
		}
	}

	if n := countRows(t, f.db, "presentation_instances", "entity_id = ?", productID); n != 0 {
		t.Fatalf("预览不应创建实例，实际 %d 条", n)
	}
	if n := countRows(t, f.db, "presentation_artifacts", ""); n != 0 {
		t.Fatalf("预览不应写产物行，实际 %d 条", n)
	}
	if n := countRows(t, f.db, "document_snapshots", ""); n != 0 {
		t.Fatalf("预览不应写快照，实际 %d 条", n)
	}
	if activeSiteFileExists(t, f.siteID, "/products/summer-shirt") {
		t.Fatalf("预览不应激活访问面产物")
	}

	f.publishWithTemplate(t, productID, "/products/summer-shirt", chosen.ID)
	published := activeSiteHTML(t, f.siteID, "/products/summer-shirt")
	if !strings.Contains(res.HTML, `name="site-preview-mode" content="readonly"`) || strings.Contains(published, `name="site-preview-mode"`) {
		t.Fatal("预览必须声明只读，正式产物不能携带模拟上下文")
	}
	if stripURLTags(support.ComparableSiteHTML(t, published)) != stripURLTags(support.ComparableSiteHTML(t, res.HTML)) {
		t.Fatalf("发布产物应与预览渲染（除 URL 相关 SEO 片段外）一致\n预览: %s\n产物: %s", res.HTML, published)
	}
	if got := canonicalOf(published); got != "/products/summer-shirt" {
		t.Fatalf("发布产物应带实例路径的 canonical，实际 %q", got)
	}
	if !strings.Contains(published, "<meta property=\"og:url\" content=\"/products/summer-shirt\">") {
		t.Fatal("发布产物应带 og:url")
	}
	if got := canonicalOf(res.HTML); got != "" {
		t.Fatalf("预览不应输出 canonical，实际 %q", got)
	}
	if !strings.Contains(res.HTML, "<script type=\"application/ld+json\">") {
		t.Fatal("预览仍应输出结构化数据（只是不含 URL）")
	}

	def, err := f.templates.ResolveTemplateScoped(ctx, f.projectID, "product")
	if err != nil {
		t.Fatalf("解析类型默认模板失败: %v", err)
	}
	fallback, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: f.projectID, EntityType: "product", EntityID: productID,
	})
	if err != nil {
		t.Fatalf("按默认模板预览失败: %v", err)
	}
	if fallback.TemplateID != def.TemplateID {
		t.Fatalf("未指定模板的预览应使用类型默认模板 %s，实际 %s", def.TemplateID, fallback.TemplateID)
	}
}

func TestProductPreviewRejectsForeignTemplateType(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	doc := json.RawMessage(detailDocWithMarker("文章版式"))
	now := time.Now().UTC()
	m := contenttemplatemodel.NewModel(f.db)
	tplID, verID := uuid.NewString(), uuid.NewString()
	if err := m.CreateWithVersion(ctx, &contenttemplatemodel.TemplateEntity{
		ID: tplID, ProjectID: f.projectID, Name: "文章模板", EntityType: "article",
		DraftDocument: doc, DraftVersion: 1, CurrentVersionID: &verID,
		Conditions: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
	}, &contenttemplatemodel.VersionEntity{
		ID: verID, TemplateID: tplID, Version: 1, Document: doc, SourceHash: "article-doc",
		CreatedBy: uuid.Nil.String(), CreatedAt: now,
	}); err != nil {
		t.Fatalf("直写文章模板失败: %v", err)
	}
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)

	_, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: f.projectID, EntityType: "product", EntityID: productID, TemplateID: tplID,
	})
	if err == nil {
		t.Fatalf("跨类型模板预览应被拒绝")
	}
	if !strings.Contains(err.Error(), presentationenums.ErrTemplateTypeMismatch) {
		t.Fatalf("错误应说明模板与内容类型不匹配: %v", err)
	}
	_, err = f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: productID,
		URLPath: "/products/summer-shirt", TemplateID: tplID,
	})
	if err == nil {
		t.Fatalf("跨类型模板发布应被拒绝")
	}
	if !strings.Contains(err.Error(), presentationenums.ErrTemplateTypeMismatch) {
		t.Fatalf("错误应说明模板与内容类型不匹配: %v", err)
	}
}

func TestProductSwitchTemplateChangesArtifact(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	first := createNamedTemplate(t, f, "活动版式详情页", "活动版式")
	second := createNamedTemplate(t, f, "极简详情页", "极简版式")
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)

	inst := f.publishWithTemplate(t, productID, "/products/summer-shirt", first.ID)
	if html := activeSiteHTML(t, f.siteID, "/products/summer-shirt"); !strings.Contains(html, "活动版式") {
		t.Fatalf("首个产物应使用第一套模板: %s", html)
	}

	switched, err := f.pres.Rebuild(ctx, &presentationdto.RebuildReq{EntityID: productID, TemplateID: second.ID})
	if err != nil {
		t.Fatalf("切换模板重新发布失败: %v", err)
	}
	if switched.TemplateID != second.ID {
		t.Fatalf("切换后实例应绑定第二套模板，实际 %s", switched.TemplateID)
	}
	if got := instanceTemplateID(t, f, inst.ID); got != second.ID {
		t.Fatalf("切换应落库到实例绑定，实际 %s", got)
	}
	html := activeSiteHTML(t, f.siteID, "/products/summer-shirt")
	if !strings.Contains(html, "极简版式") {
		t.Fatalf("切换后产物应使用第二套模板渲染: %s", html)
	}
	if strings.Contains(html, "活动版式") {
		t.Fatalf("切换后产物不应残留第一套模板的版式: %s", html)
	}

	if _, err = f.pres.Rebuild(ctx, &presentationdto.RebuildReq{EntityID: productID}); err != nil {
		t.Fatalf("内容更新重建失败: %v", err)
	}
	html = activeSiteHTML(t, f.siteID, "/products/summer-shirt")
	if !strings.Contains(html, "极简版式") || strings.Contains(html, "活动版式") {
		t.Fatalf("未显式切换模板的重建应沿用实例绑定模板: %s", html)
	}

	ids, err := f.pres.MarkStaleByDependency(ctx, publish.DepKindDirectContent, "product:"+productID)
	if err != nil {
		t.Fatalf("标记依赖失效失败: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("应命中 1 个实例，实际 %v", ids)
	}
	if err = f.pres.RebuildStale(ctx, ids); err != nil {
		t.Fatalf("自动重建失败: %v", err)
	}
	if got := instanceTemplateID(t, f, inst.ID); got != second.ID {
		t.Fatalf("自动重建后模板绑定应保持第二套，实际 %s", got)
	}
}

func TestProductPublishFallsBackToTypeDefault(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	seeded, err := f.templates.ResolveTemplateScoped(ctx, f.projectID, "product")
	if err != nil {
		t.Fatalf("解析类型默认模板失败: %v", err)
	}
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)

	inst, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: productID,
		URLPath: "/products/summer-shirt",
	})
	if err != nil {
		t.Fatalf("不指定模板发布失败: %v", err)
	}
	if inst.TemplateID != seeded.TemplateID {
		t.Fatalf("不指定模板应落到类型默认模板 %s，实际 %s", seeded.TemplateID, inst.TemplateID)
	}
	if !strings.Contains(activeSiteHTML(t, f.siteID, "/products/summer-shirt"), "夏季衬衫") {
		t.Fatalf("默认模板产物应含商品数据")
	}

	if now, rerr := f.templates.ResolveTemplateScoped(ctx, f.projectID, "product"); rerr != nil || now.TemplateID != seeded.TemplateID {
		t.Fatalf("未新增模板时默认解析应保持同一套: %v / %+v", rerr, now)
	}
}

func newDetailTemplatePageEngine(t *testing.T) (*web.Router, *detailFixture) {
	t.Helper()
	f := newDetailFixture(t)
	if f == nil {
		return nil, nil
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(attrTemplateRoot(), true))
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if _, ok := engine.LookupRoute(method, path); !ok {
				return nil
			}
			return &pageview.Resource{URL: path, Title: path}
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if route, ok := engine.LookupRoute(method, path); ok {
				if target, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); ok {
					path, method = target.Obj, target.Act
				}
			}
			if method != http.MethodPost {
				return false
			}
			switch path {
			case "/api/contenttemplate/create",
				"/api/product/detail-template/create",
				"/api/product/detail-template/publish",
				"/api/product/detail-template/apply",
				"/api/product/detail-template/update-url":
				return true
			}
			return false
		},
	})
	t.Cleanup(restoreDefaultProductAdminPort)
	// 写成功走共享成功出口（生产 assembly 同款接线）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	engine.Use(func(c *web.Ctx) {

	})
	handle := producthttp.NewProductHandle(producthttp.ProductHandleDeps{Service: f.products, Reader: f.products, Templates: f.templates, Instances: f.pres})

	api := producthttp.NewProductHandle(producthttp.ProductHandleDeps{Service: f.products, DetailDeps: productservice.DetailTemplateDeps{
		Templates: f.templates, Instances: f.pres, Products: f.products, Projects: f.projects,
	}})
	engine.Page().GET("/admin/products/templates/new", mw.PageAuthzAs("/api/product/detail-template/create", http.MethodPost), handle.ProductDetailTemplateNewPage).Name("admin.product.templatesNew")
	prev, strict := text.RoutePort()
	text.SetRoutePort(engine.URL, false)
	t.Cleanup(func() { text.SetRoutePort(prev, strict) })
	engine.Page().GET("/admin/products/template", handle.ProductDetailTemplatePageWithSites(projectservice.NewSiteService(f.db, nil)))
	if err := engine.Group("/admin/products/template").BindViews(); err != nil {
		t.Fatal(err)
	}
	engine.JSON().POST("/admin/products/template/preview", handle.ProductDetailTemplatePreview)
	engine.GET("/admin/products/preview-frame", web.NoStore, handle.ProductPreviewFrame)
	engine.Group("").Scene("product").POST("/api/product/detail-template/create", api.CreateDetailTemplate)
	engine.Group("").Scene("product").POST("/api/product/detail-template/publish", api.PublishDetailTemplate)
	engine.Group("").Scene("product").POST("/api/product/detail-template/apply", api.ApplyDetailTemplate)
	engine.Group("").Scene("product").POST("/api/product/detail-template/update-url", api.UpdateDetailTemplateURL)
	return engine, f
}

func TestProductDetailTemplatePageFlow(t *testing.T) {
	engine, f := newDetailTemplatePageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()
	first := createNamedTemplate(t, f, "活动版式详情页", "活动版式")
	second := createNamedTemplate(t, f, "极简详情页", "极简版式")
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/products/template?project="+f.projectID+"&product="+productID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("详情模板页应 200，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"商品详情页模板", "夏季衬衫",
		"活动版式详情页", "极简详情页", "商品详情页",
		"v1", "新建命名模板", `href="/admin/products/templates/new?`, "发布详情页",
		`name="siteId"`, f.siteID, `action="/api/product/detail-template/publish"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("详情模板页缺少 %q；body=%s", want, headOfBody(body))
		}
	}

	// 传入合法 ?siteId= 时应直接选中目标站点；传入不属于当前工程的 siteId 时不得回显或选中。
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/products/template?project="+f.projectID+"&product="+productID+"&siteId="+f.siteID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("带 siteId 的详情模板页应 200，实际 %d", rec.Code)
	}
	if b := rec.Body.String(); !strings.Contains(b, `value="`+f.siteID+`" selected`) {
		t.Fatalf("带合法 siteId 时下拉框应选中 %s", f.siteID)
	}

	foreignSiteID := "00000000-0000-0000-0000-000000000099"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/products/template?project="+f.projectID+"&product="+productID+"&siteId="+foreignSiteID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("带跨工程 siteId 的详情模板页应 200，实际 %d", rec.Code)
	}
	if b := rec.Body.String(); strings.Contains(b, `value="`+foreignSiteID+`"`) || strings.Contains(b, `value="`+f.siteID+`" selected`) || !strings.Contains(b, "请选择站点") {
		t.Fatalf("跨工程 siteId 不得被填入或预选进 siteId 表单域")
	}

	rec = postForm(engine, "/api/product/detail-template/create", url.Values{
		"projectId": {f.projectID}, "productId": {productID},
		"name": {"节庆详情页"}, "copyFrom": {first.ID},
	})
	assertHTMLSuccess(t, rec, "新建命名模板")
	list, err := f.templates.List(ctx, &contenttemplatedto.ListReq{EntityType: "product"})
	if err != nil {
		t.Fatalf("列模板失败: %v", err)
	}
	if n := countDetailRole(list); n != 4 {
		t.Fatalf("新建后应有 4 套命名详情模板，实际 %d（列表 %d）", n, len(list))
	}

	rec = postForm(engine, "/api/product/detail-template/publish", url.Values{"projectId": {f.projectID}, "siteId": {f.siteID}, "productId": {productID}, "templateId": {first.ID}})
	assertHTMLSuccess(t, rec, "首次发布")
	if !strings.Contains(activeSiteHTML(t, f.siteID, "/products/summer-shirt"), "活动版式") {
		t.Fatalf("页面发布应使用选中模板")
	}
	inst, err := f.pres.GetByEntity(ctx, &presentationdto.GetByEntityReq{EntityType: "product", EntityID: productID})
	if err != nil {
		t.Fatalf("读实例绑定失败: %v", err)
	}
	if inst.TemplateID != first.ID {
		t.Fatalf("实例应绑定第一套模板，实际 %s", inst.TemplateID)
	}

	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/products/template?project="+f.projectID+"&product="+productID+"&siteId="+f.siteID, nil))
	if body = rec.Body.String(); !strings.Contains(body, "切换模板并重新发布") || strings.Contains(body, "发布详情页") {
		t.Fatalf("实例已存在时应展示切换入口")
	}

	rec = postForm(engine, "/api/product/detail-template/apply", url.Values{"projectId": {f.projectID}, "siteId": {f.siteID}, "productId": {productID}, "templateId": {second.ID}})
	assertHTMLSuccess(t, rec, "切换模板")
	html := activeSiteHTML(t, f.siteID, "/products/summer-shirt")
	if !strings.Contains(html, "极简版式") || strings.Contains(html, "活动版式") {
		t.Fatalf("切换后产物应换成第二套模板: %s", html)
	}
}

type detailTemplateFailingPort struct {
	contenttemplatecontract.ContentTemplateService
	candidates int
	derived    int
}

type detailTemplateFailingPresPort struct {
	presentationcontract.PresentationService
	owner *detailTemplateFailingPort
}

func (p *detailTemplateFailingPort) List(context.Context, *contenttemplatecontract.ListReq) ([]*contenttemplatecontract.TemplateResp, error) {
	p.candidates++
	return nil, errors.New("template list unavailable")
}

func (p *detailTemplateFailingPort) ResolveTemplateScoped(context.Context, string, string) (*contenttemplatecontract.ResolvedTemplate, error) {
	p.derived++
	return nil, nil
}

func (p *detailTemplateFailingPresPort) GetByEntity(context.Context, *presentationcontract.GetByEntityReq) (*presentationcontract.InstanceResp, error) {
	p.owner.derived++
	return nil, nil
}

func TestProductDetailTemplatePageTemplateListFailureStopsDerivedQueries(t *testing.T) {
	engine, f := newDetailTemplatePageEngine(t)
	if engine == nil {
		return
	}
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)
	port := &detailTemplateFailingPort{}
	f.products.Link(productservice.ProductLinkDeps{
		Templates:     port,
		Presentations: &detailTemplateFailingPresPort{owner: port},
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/products/template?project="+f.projectID+"&product="+productID, nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("模板清单读不到应 500，实际 %d，body=%s", rec.Code, headOfBody(rec.Body.String()))
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("页面失败出口必须是 HTML，Content-Type=%q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "内部错误") {
		t.Fatalf("报文应给归口文案，body=%s", headOfBody(body))
	}
	if strings.Contains(body, "template list unavailable") {
		t.Fatal("报文不得直出内部错误原文")
	}
	if port.candidates != 1 {
		t.Fatalf("模板清单应被读一次，实际 %d", port.candidates)
	}
	if port.derived != 0 {
		t.Fatalf("清单失败后不该再发派生取数（默认模板 / 绑定实例），实际 %d 次", port.derived)
	}
}

func TestProductDetailTemplatePageEmptyFactsStillRenderPage(t *testing.T) {
	engine, f := newDetailTemplatePageEngine(t)
	if engine == nil {
		return
	}
	productID := f.createProduct(t, "夏季衬衫", "summer-shirt", "纯棉", 99, 99)
	f.products.Link(productservice.ProductLinkDeps{
		Templates:     &detailTemplateEmptyPort{},
		Presentations: &detailTemplateEmptyPresPort{},
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/products/template?project="+f.projectID+"&product="+productID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("空事实时页面应 200，实际 %d，body=%s", rec.Code, headOfBody(rec.Body.String()))
	}
	body := rec.Body.String()
	if !strings.Contains(body, "夏季衬衫") {
		t.Fatalf("页面主体（商品）仍应渲染，body=%s", headOfBody(body))
	}
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		t.Fatal("空事实仍应是页面，不是 JSON 报文")
	}

	if !strings.Contains(body, "未建实例") {
		t.Fatalf("没有实例时应提示未发布，body=%s", headOfBody(body))
	}
}

type detailTemplateEmptyPort struct {
	contenttemplatecontract.ContentTemplateService
}

func (p *detailTemplateEmptyPort) List(context.Context, *contenttemplatecontract.ListReq) ([]*contenttemplatecontract.TemplateResp, error) {
	return []*contenttemplatecontract.TemplateResp{}, nil
}

func (p *detailTemplateEmptyPort) ResolveTemplateScoped(context.Context, string, string) (*contenttemplatecontract.ResolvedTemplate, error) {
	return nil, nil
}

type detailTemplateEmptyPresPort struct {
	presentationcontract.PresentationService
}

func (p *detailTemplateEmptyPresPort) GetByEntity(context.Context, *presentationcontract.GetByEntityReq) (*presentationcontract.InstanceResp, error) {
	return nil, nil
}

func headOfBody(s string) string {
	if len(s) > 600 {
		return s[:600]
	}
	return s
}

func countDetailRole(list []*contenttemplatedto.TemplateResp) int {
	n := 0
	for _, tpl := range list {
		if tpl != nil && tpl.TemplateRole == contenttemplatecontract.TemplateRoleDetail {
			n++
		}
	}
	return n
}

// 两站共用工程和商品，只有站点能区分两份实例。
func TestProductDetailTemplateSameProductTwoSites(t *testing.T) {
	engine, f := newDetailTemplatePageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()
	other, err := projectservice.NewSiteService(f.db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID: f.projectID, Code: "second", Name: "第二站点", PrimaryDomain: "second.example.test", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pid := f.createProduct(t, "双站商品", "dual-site", "纯棉", 99, 99)
	first := createNamedTemplate(t, f, "常规版", "常规标记")
	second := createNamedTemplate(t, f, "活动版", "活动标记")
	get := func(site string) string {
		t.Helper()
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/products/template?project="+f.projectID+"&product="+pid+"&siteId="+site, nil))
		if w.Code != 200 {
			t.Fatalf("站点 %q 页面 HTTP %d %s", site, w.Code, headOfBody(w.Body.String()))
		}
		return w.Body.String()
	}
	write := func(action, site, path, tpl string) *httptest.ResponseRecorder {
		v := url.Values{"projectId": {f.projectID}, "productId": {pid}}
		if site != "" {
			v.Set("siteId", site)
		}
		if action == "update-url" {
			v.Set("newPath", path)
		} else {
			v.Set("templateId", tpl)
		}
		if action == "publish" {
			v.Set("urlPath", path)
		}
		return postForm(engine, "/api/product/detail-template/"+action, v)
	}
	foreign, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "外部工程"})
	if err != nil {
		t.Fatal(err)
	}
	remote, err := projectservice.NewSiteService(f.db, nil).GetDefaultSite(ctx, foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if w := write("publish", remote.ID, "/wrong", first.ID); w.Code < 400 || w.Code >= 500 {
		t.Fatalf("跨工程首次发布应被拒绝，实际 %d", w.Code)
	}
	if activeSiteFileExists(t, remote.ID, "/wrong") {
		t.Fatal("跨工程请求生成了产物")
	}
	assertHTMLSuccess(t, write("publish", f.siteID, "/first-only", first.ID), "首站发布")
	if b := get(other.ID); strings.Contains(b, "/first-only") || !strings.Contains(b, `action="/api/product/detail-template/publish"`) {
		t.Fatal("未发布的第二站误用了首站实例或缺少发布表单")
	}
	assertHTMLSuccess(t, write("publish", other.ID, "/second-only", first.ID), "次站发布")
	for _, site := range []string{"", remote.ID, "invalid-site"} {
		b := get(site)
		if strings.Contains(b, "/first-only") || strings.Contains(b, "/second-only") || strings.Contains(b, `action="/api/product/detail-template/`) || !strings.Contains(b, "请选择站点") {
			t.Errorf("不确定站点 %q 时不得展示某站发布状态或动作", site)
		}
		for _, action := range []string{"apply", "update-url"} {
			if w := write(action, site, "/wrong", second.ID); w.Code < 400 || w.Code >= 500 {
				t.Errorf("无效站点 %q %s 应被拒绝，实际 %d", site, action, w.Code)
			}
		}
	}
	_, err = f.pres.GetByEntity(ctx, &presentationdto.GetByEntityReq{ProjectID: f.projectID, EntityType: "product", EntityID: pid})
	if code, _ := facing.StatusOf(err); code != 409 {
		t.Fatalf("未指定站点的歧义读取应返回冲突 %v", err)
	}
	_, err = f.pres.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: f.projectID, EntityID: pid, TemplateID: second.ID})
	if code, _ := facing.StatusOf(err); code != 409 {
		t.Fatalf("未指定站点的歧义重建应返回冲突 %v", err)
	}
	_, err = f.pres.UpdateURL(ctx, &presentationdto.UpdateURLReq{ProjectID: f.projectID, EntityType: "product", EntityID: pid, NewPath: "/wrong"})
	if code, _ := facing.StatusOf(err); code != 409 {
		t.Fatalf("未指定站点的歧义改址应返回冲突 %v", err)
	}
	before := activeSiteHTML(t, f.siteID, "/first-only")
	if b := get(other.ID); !strings.Contains(b, "/second-only") || strings.Contains(b, "/first-only") {
		t.Fatal("第二站未显示本地实例")
	}
	assertHTMLSuccess(t, write("apply", other.ID, "", second.ID), "次站切换模板")
	assertHTMLSuccess(t, write("update-url", other.ID, "/second-new", ""), "次站改址")
	for _, c := range []struct{ site, path, template string }{{f.siteID, "/first-only", first.ID}, {other.ID, "/second-new", second.ID}} {
		inst, err := f.pres.GetByEntity(ctx, &presentationdto.GetByEntityReq{ProjectID: f.projectID, SiteID: c.site, EntityType: "product", EntityID: pid})
		if err != nil || inst.SiteID != c.site || inst.URLPath != c.path || inst.TemplateID != c.template {
			t.Fatalf("发布结果错误 %+v %v", inst, err)
		}
	}
	if activeSiteHTML(t, f.siteID, "/first-only") != before || !strings.Contains(activeSiteHTML(t, other.ID, "/second-new"), "活动标记") {
		t.Fatal("两站静态产物发生串写")
	}
}
