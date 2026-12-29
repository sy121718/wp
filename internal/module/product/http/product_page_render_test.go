package producthttp

import (
	"context"
	"errors"
	l10ncontract "go_wp/internal/module/l10n/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func productPageLayoutData(base map[string]any) map[string]any {
	lang := "zh-CN"
	base["csrf_token"] = "test-token"

	base["lang"] = lang
	base["t"] = templates.TranslateFunc(lang)
	base["langs"] = templates.LanguageOptions(lang)
	base["lang_redirect"] = "/admin/products"
	return base
}

func renderAdminTemplate(t *testing.T, name string, data any) string {
	t.Helper()
	engine := web.New(nil)

	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) {
		t.Errorf("%s 模板执行失败：%v", name, err)
	}))
	engine.Group("").Scene("product").Page().GET("/page", func(c *web.Ctx) { c.HTML(http.StatusOK, name, data) })
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s 渲染失败，状态 %d，body=%s", name, rec.Code, headOf(rec.Body.String()))
	}
	return rec.Body.String()
}

type productPageProjectsStub struct {
	projectcontract.ProjectWithSettings
	rows []projectdto.ProjectResp
	err  error
}

func (s productPageProjectsStub) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.rows, s.err
}

type productPageReaderStub struct {
	*productservice.Service
	checkedStock    bool
	scope           *productcontract.CatalogScope
	scopeErr        error
	product         *productdto.ProductResp
	detailErr       error
	result          *productdto.ProductListResp
	listErr         error
	listReqs        []*productdto.ListReq
	attributes      []*productdto.AttributeResp
	attributesErr   error
	categories      []*productdto.CategoryResp
	categoryErr     error
	brands          []*productdto.BrandResp
	brandErr        error
	tags            []*productdto.TagResp
	tagErr          error
	attributeResult *productdto.TaxonomyListResp[*productdto.AttributeResp]
	categoryResult  *productdto.CategorySearchResp
	brandResult     *productdto.TaxonomyListResp[*productdto.BrandResp]
	tagResult       *productdto.TaxonomyListResp[*productdto.TagResp]
	queryReqs       []*productdto.CatalogTaxonomyReq
}

func (s *productPageReaderStub) ResolveCatalogScope(_ context.Context, id string) (*productcontract.CatalogScope, error) {
	if s.scopeErr != nil {
		return nil, s.scopeErr
	}
	if s.scope != nil {
		return s.scope, nil
	}
	if id != "" && id != "p1" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	return &productcontract.CatalogScope{ProjectID: "p1", Projects: []projectdto.ProjectResp{{ID: "p1", Name: "工程一"}}}, nil
}

// BelowCostWarning 测试桩：详情页渲染会询问低于成本的变体，默认没有命中。
func (s *productPageReaderStub) BelowCostWarning(context.Context, string, []*productdto.VariantResp) []string {
	return nil
}

func (s *productPageReaderStub) QueryProducts(_ context.Context, req *productdto.ListReq) (*productdto.ProductListResp, error) {
	s.listReqs = append(s.listReqs, req)
	if s.listErr != nil {
		return nil, s.listErr
	}
	if s.result != nil {
		return s.result, nil
	}
	return &productdto.ProductListResp{Items: []*productdto.ProductResp{}, Page: 1, Size: 20}, nil
}

// ProductPriceAdjustments 桩给空历史：详情页要能渲染出空的「调价历史」Tab。
func (s *productPageReaderStub) ProductPriceAdjustments(_ context.Context, _, _ string, _ int) ([]*productdto.ProductPriceAdjustmentRowResp, error) {
	return nil, nil
}

// ProductStatusCounts 桩只给「全部」一个总数：模板只要有 counts 就能渲染状态 Tab。
func (s *productPageReaderStub) ProductStatusCounts(_ context.Context, _ *productdto.ListReq) (map[string]int64, error) {
	var total int64
	if s.result != nil {
		total = s.result.Total
	}
	return map[string]int64{"": total}, nil
}

func (s *productPageReaderStub) Get(_ context.Context, req *productdto.GetReq) (*productdto.ProductResp, error) {
	if s.detailErr != nil {
		return nil, s.detailErr
	}
	if req.ID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if s.product != nil {
		return s.product, nil
	}
	return productRowForRender(), nil
}
func (s *productPageReaderStub) ListAttributes(context.Context, *productdto.ListAttributeReq) ([]*productdto.AttributeResp, error) {
	return s.attributes, s.attributesErr
}
func (s *productPageReaderStub) CategoryNodes(context.Context, string) ([]*productdto.CategoryResp, error) {
	return s.categories, s.categoryErr
}
func (s *productPageReaderStub) ListBrands(context.Context, *productdto.ListBrandReq) ([]*productdto.BrandResp, error) {
	return s.brands, s.brandErr
}
func (s *productPageReaderStub) ListTags(context.Context, *productdto.ListTagReq) ([]*productdto.TagResp, error) {
	return s.tags, s.tagErr
}
func (s *productPageReaderStub) CatalogBrands(context.Context, string) ([]*productdto.BrandResp, error) {
	return s.brands, s.brandErr
}
func (s *productPageReaderStub) CatalogTags(context.Context, string) ([]*productdto.TagResp, error) {
	return s.tags, s.tagErr
}
func (s *productPageReaderStub) CatalogAttributes(context.Context, string) ([]*productdto.AttributeResp, error) {
	return s.attributes, s.attributesErr
}
func (s *productPageReaderStub) ListTagRuleTypes(context.Context) []*productdto.TagRuleTypeResp {
	return []*productdto.TagRuleTypeResp{}
}
func (s *productPageReaderStub) CatalogWarehouses(context.Context, string) ([]productdto.WarehouseOptionResp, error) {
	return []productdto.WarehouseOptionResp{}, nil
}
func (s *productPageReaderStub) CatalogWarehouseSKUs(context.Context, string, []productdto.WarehouseOptionResp) ([]productdto.WarehouseSKUGroupResp, error) {
	return []productdto.WarehouseSKUGroupResp{}, nil
}
func (s *productPageReaderStub) GetProductSettings(context.Context, string) (*productdto.ProductSettingsResp, error) {
	return &productdto.ProductSettingsResp{DefaultProductStatus: "draft"}, nil
}

func (s *productPageReaderStub) CatalogEntityTemplates(context.Context, string) (*productdto.EntityTemplateCatalogResp, error) {
	return &productdto.EntityTemplateCatalogResp{}, nil
}
func (s *productPageReaderStub) ListPricingRuleTypes(context.Context) []*productdto.PricingRuleTypeResp {
	return []*productdto.PricingRuleTypeResp{}
}
func (s *productPageReaderStub) ListPricingRoundingOptions(context.Context) []*productdto.PricingRoundingOptionResp {
	return []*productdto.PricingRoundingOptionResp{}
}
func (s *productPageReaderStub) QueryDetailTemplates(context.Context, string) ([]productcontract.DetailTemplateCandidateView, error) {
	return nil, nil
}
func (s *productPageReaderStub) QueryDefaultDetailTemplate(context.Context, string) (string, error) {
	return "", nil
}
func (s *productPageReaderStub) QueryDetailTemplatePicker(_ context.Context, projectID string) ([]productcontract.DetailTemplateCandidateView, string, error) {
	candidates, err := s.QueryDetailTemplates(context.Background(), projectID)
	if err != nil {
		return nil, "", err
	}
	defaultID, err := s.QueryDefaultDetailTemplate(context.Background(), projectID)
	if err != nil {
		return nil, "", err
	}
	return candidates, defaultID, nil
}
func (s *productPageReaderStub) ProductDetailPath(context.Context, string, *productdto.ProductResp) string {
	return ""
}
func (s *productPageReaderStub) QueryDetailTemplatePanel(context.Context, string, string, string) (productcontract.DetailTemplatePanelFacts, error) {
	return productcontract.DetailTemplatePanelFacts{}, nil
}
func (s *productPageReaderStub) QueryAttributes(_ context.Context, q *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.AttributeResp], error) {
	s.queryReqs = append(s.queryReqs, q)
	if s.attributesErr != nil {
		return nil, s.attributesErr
	}
	if s.attributeResult != nil {
		return s.attributeResult, nil
	}
	return &productdto.TaxonomyListResp[*productdto.AttributeResp]{Items: s.attributes, Page: 1, Size: 20}, nil
}
func (s *productPageReaderStub) QueryCategories(_ context.Context, q *productdto.CatalogTaxonomyReq) (*productdto.CategorySearchResp, error) {
	s.queryReqs = append(s.queryReqs, q)
	if s.categoryErr != nil {
		return nil, s.categoryErr
	}
	if s.categoryResult != nil {
		return s.categoryResult, nil
	}
	return &productdto.CategorySearchResp{Items: s.categories, Page: 1, Size: 20}, nil
}
func (s *productPageReaderStub) QueryBrands(_ context.Context, q *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.BrandResp], error) {
	s.queryReqs = append(s.queryReqs, q)
	if s.brandErr != nil {
		return nil, s.brandErr
	}
	if s.brandResult != nil {
		return s.brandResult, nil
	}
	return &productdto.TaxonomyListResp[*productdto.BrandResp]{Items: s.brands, Page: 1, Size: 20}, nil
}
func (s *productPageReaderStub) QueryTags(_ context.Context, q *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.TagResp], error) {
	s.queryReqs = append(s.queryReqs, q)
	if s.tagErr != nil {
		return nil, s.tagErr
	}
	if s.tagResult != nil {
		return s.tagResult, nil
	}
	return &productdto.TaxonomyListResp[*productdto.TagResp]{Items: s.tags, Page: 1, Size: 20}, nil
}

// stubPage 供测试引擎注册命名路由桩：模板能用 route(name) 取到与生产一致的路径。
func stubPage(c *web.Ctx) (web.Result, error) { return web.OK(nil), nil }

// registerNamedStubs 把 name → 相对路径注册成页面桩路由（用于只需要取址的页面测试）。
func registerNamedStubs(engine *web.Router, prefix string, routes map[string]string) {
	grp := engine.Group(prefix).Scene("product").Page()
	for name, path := range routes {
		grp.GET(path, stubPage).Name(name)
	}
}

// newProductPageEngine 按生产装配建一个页面引擎：渲染器 + 共享成功/失败出口。
func newProductPageEngine(t *testing.T) *web.Router {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	return engine
}

func productPageRequest(t *testing.T, h *ProductHandle, target string) *httptest.ResponseRecorder {
	t.Helper()
	engine := newProductPageEngine(t)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			switch method + " " + path {
			case "POST /api/product/create", "POST /api/product/update",
				"POST /api/product/delete", "POST /api/product/bulk-delete",
				"POST /api/product/seo-score":
				return true
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
		for _, entry := range c.Errors() {
			if _, ok := templates.AsTemplateRenderError(entry); ok {
				t.Errorf("商品页面模板执行失败：%v", entry)
			}
		}
	})
	engine.Group("").Scene("product").GET("/admin/products", h.ProductsPage)
	engine.Group("").Scene("product").GET("/admin/products/new", h.ProductNewPage)
	engine.Group("").Scene("product").GET("/admin/products/detail", h.ProductDetailPage)
	engine.Group("").Scene("product").GET("/admin/products/edit", h.ProductEditPage)
	if err := engine.Group("/admin/products").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func productPageRequestWith(t *testing.T, h *ProductHandle, target string, mw ...web.Middleware) *httptest.ResponseRecorder {
	t.Helper()
	engine := newProductPageEngine(t)
	for _, m := range mw {
		engine.Use(m)
	}
	engine.Group("").Scene("product").GET("/admin/products", h.ProductsPage)
	if err := engine.Group("/admin/products").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func productPageRequestFor(t *testing.T, h *ProductHandle, route, target string) *httptest.ResponseRecorder {
	t.Helper()
	engine := newProductPageEngine(t)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			switch method + " " + path {
			case "POST /api/product/create", "POST /api/product/update",
				"POST /api/product/delete", "POST /api/product/bulk-delete",
				"POST /api/product/seo-score":
				return true
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	switch route {
	case "/admin/product-attributes":
		engine.GET(route, h.ProductAttributesPage)
	case "/admin/product-categories":
		engine.GET(route, h.ProductCategoriesPage)
	case "/admin/product-brands":
		engine.GET(route, h.ProductBrandsPage)
	case "/admin/product-tags":
		engine.GET(route, h.ProductTagsPage)
	default:
		t.Fatalf("productPageRequestFor 不认识这条路由 %q", route)
	}
	if err := engine.Group(route).BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

// assertProductHTMLFailure 断言页面/片段失败走 Jet 错误模板：真实状态码、HTML 失败片段、
// 且不泄露驱动/内部原文（AGENTS 响应协议：界面请求失败给真实状态码 + 错误模板）。
func assertProductHTMLFailure(t *testing.T, step string, rec *httptest.ResponseRecorder, wantStatus int) string {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != wantStatus {
		t.Fatalf("%s：状态码应为 %d，实际 %d，body=%s", step, wantStatus, rec.Code, headOf(body))
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("%s：失败出口必须是 HTML 错误模板，Content-Type=%q", step, ct)
	}
	if !strings.Contains(body, "data-ui-error") && !strings.Contains(body, "data-error") {
		t.Fatalf("%s：失败片段缺少错误区标记，body=%s", step, headOf(body))
	}
	for _, bad := range []string{"pq:", "SQLSTATE", "does not exist", "password=", "private project", "private history"} {
		if strings.Contains(body, bad) {
			t.Fatalf("%s：正文泄露内部原文 %q：%s", step, bad, headOf(body))
		}
	}
	return body
}

func assertProductJSONFailure(t *testing.T, step string, rec *httptest.ResponseRecorder, wantStatus int, wantText string) string {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != wantStatus {
		t.Fatalf("%s：状态码应为 %d，实际 %d，body=%s", step, wantStatus, rec.Code, headOf(body))
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("%s：失败出口必须是 JSON，Content-Type=%q", step, ct)
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("%s：body 不是 {code,message,data}：%v，body=%s", step, err, headOf(body))
	}
	if !strings.Contains(resp.Message, wantText) {
		t.Fatalf("%s：message 应含 %q，实际 %q", step, wantText, resp.Message)
	}
	if strings.Contains(body, "<html") {
		t.Fatalf("%s：失败出口不该是页面，body=%s", step, headOf(body))
	}
	for _, bad := range []string{"pq:", "SQLSTATE", "does not exist", "duplicate key", "constraint", "relation ", "LoadError", "LoadFailed"} {
		if strings.Contains(body, bad) {
			t.Fatalf("%s：报文里出现了不该出现的内容 %q，body=%s", step, bad, headOf(body))
		}
	}
	return body
}

func headOf(body string) string {
	const n = 400
	if len(body) > n {
		return body[:n] + "…"
	}
	return body
}

// productPageErrWords 注入页面失败出口要用的真实词条：声明不再带中文，
// 出口只认词库，断言必须是词库那句（"内部错误"这类片段来自 InternalFallback）。
func productPageErrWords(t *testing.T) {
	t.Helper()
	i18n.InjectForTest(map[string]map[string]string{
		productenums.ErrNotFound:     {"zh-CN": "商品或变体不存在"},
		productenums.ErrInvalidParam: {"zh-CN": "请求参数无效"},
		response.InternalKey:         {"zh-CN": response.InternalFallback},
	}, nil)
}

// TestProductPageQueriesRenderHTMLErrorOnFailure 断言后台页面读取失败走 Jet 错误模板
// （AGENTS 响应协议：界面请求失败给真实状态码 + 错误模板，不是 JSON 信封）。
func TestProductPageQueriesRenderHTMLErrorOnFailure(t *testing.T) {
	productPageErrWords(t)
	for _, target := range []string{"/admin/products", "/admin/products/new", "/admin/products/detail?product=prod-1"} {
		t.Run(target, func(t *testing.T) {
			h := newProductTestHandle(&productPageReaderStub{scopeErr: errors.New("pq: scope unavailable")})
			rec := productPageRequest(t, h, target)
			assertProductHTMLFailure(t, "工程读取失败", rec, http.StatusInternalServerError)
		})
	}
	for _, tc := range []struct {
		err    error
		status int
	}{
		{productenums.Err(productenums.ErrNotFound), 404},
		{productenums.Err(productenums.ErrInvalidParam), 400},
		{errors.New("pq: product query failed"), 500},
	} {
		h := newProductTestHandle(&productPageReaderStub{detailErr: tc.err})
		assertProductHTMLFailure(t, "商品读取失败", productPageRequest(t, h, "/admin/products/detail?product=prod-1"), tc.status)
	}
}

func TestProductPagesRenderOriginalObjects(t *testing.T) {
	p := productRowForRender()
	s := &productPageReaderStub{product: p, result: &productdto.ProductListResp{Items: []*productdto.ProductResp{p}, Total: 1, Page: 1, Size: 20}, attributes: p.Attributes}
	h := newProductTestHandle(s)
	for _, target := range []string{"/admin/products?project=p1", "/admin/products/new?project=p1", "/admin/products/detail?project=p1&product=prod-1"} {
		rec := productPageRequest(t, h, target)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "</html>") {
			t.Fatalf("%s 渲染不完整: %d %s", target, rec.Code, headOf(rec.Body.String()))
		}
	}
	body := productPageRequest(t, h, "/admin/products?project=p1").Body.String()
	for _, want := range []string{"测试商品", "method=\"post\" action=\"/api/product/delete\"", "method=\"post\" action=\"/api/product/bulk-delete\""} {
		if !strings.Contains(body, want) {
			t.Fatalf("列表缺少 %q", want)
		}
	}
}

// ProductEditPageResp 是编辑页聚合取数的 stub：按既有 stub 字段组装，保持渲染测试不依赖真实聚合。
func (s *productPageReaderStub) ProductEditPageResp(_ context.Context, projectID, productID string, checkStock bool) (*productdto.EditPageResp, error) {
	product, err := s.Get(context.Background(), &productdto.GetReq{ProjectID: projectID, ID: productID})
	if err != nil {
		return nil, err
	}
	s.checkedStock = checkStock
	facts := &productdto.EditPageResp{Product: product}
	if checkStock {
		facts.ActiveSKUCodes = map[string]bool{"A": true}
	}
	if facts.Categories, err = s.CategoryNodes(context.Background(), projectID); err != nil {
		return nil, err
	}
	if facts.Brands, err = s.CatalogBrands(context.Background(), projectID); err != nil {
		return nil, err
	}
	if facts.Tags, err = s.CatalogTags(context.Background(), projectID); err != nil {
		return nil, err
	}
	if facts.Attributes, err = s.CatalogAttributes(context.Background(), projectID); err != nil {
		return nil, err
	}
	return facts, nil
}

type failedProductEditReader struct{}

func (failedProductEditReader) EditFacts(context.Context, string, string, string, string) (l10ncontract.EditFacts, error) {
	return l10ncontract.EditFacts{}, errors.New("pq: locales unavailable")
}

func TestProductEditCannotFallBackToDefaultLanguageOnFailure(t *testing.T) {
	productPageErrWords(t)
	for _, reader := range []l10ncontract.EditReader{nil, failedProductEditReader{}} {
		s := &productPageReaderStub{product: productRowForRender()}
		rec := productPageRequest(t, newProductTestHandle(s, ProductHandleDeps{L10n: reader}), "/admin/products/edit?project=p1&product=prod-1&lang=en")
		assertProductHTMLFailure(t, "语种读取失败", rec, http.StatusInternalServerError)
		if strings.Contains(rec.Body.String(), "product-edit-main") {
			t.Fatal("读取语种失败不能返回可编辑的主表单")
		}
	}
}

func TestProductEditDrawerRouteGuards(t *testing.T) {
	r := web.New(nil)
	registerProductListPages(r.Group("/admin").Page(), &ProductHandle{})
	registered := make(map[string]web.RouteInfo)
	for _, route := range r.Routes() {
		if route.Method == http.MethodGet {
			registered[route.Path] = route
		}
	}
	for _, suffix := range []string{"edit", "bind", "import"} {
		path := "/admin/products/variants/" + suffix
		route, ok := registered[path]
		if !ok || route.Protocol != web.ProtocolHTMLFragment {
			t.Errorf("%s 应为 HTML 片段，实际 %+v", path, route)
		}
		want := mw.AuthzTarget{Obj: "/api/product/update", Act: http.MethodPost}
		if target, ok := r.RouteMeta(http.MethodGet, path, mw.RouteAuthzMetaKey); !ok || target != want {
			t.Errorf("%s 授权目标 %+v，应是 %+v", path, target, want)
		}
	}
}

type testProductService interface {
	productservice.ProductReadPort
	catalogProductQueries
	catalogTaxonomyQueries
	ResolveCatalogScope(ctx context.Context, projectID string) (*productcontract.CatalogScope, error)
	productWrites
	taxonomyActions
	pricingActions
	editorActions
	publicationActions
}

func newProductTestHandle(svc testProductService, deps ...ProductHandleDeps) *ProductHandle {
	var d ProductHandleDeps
	if len(deps) > 0 {
		d = deps[0]
	}
	d.Service = &productservice.Service{}
	h := NewProductHandle(d)
	h.writes = svc
	h.taxonomy = svc
	h.pricing = svc
	h.editor = svc
	h.publication = svc
	h.read = svc
	h.catalog = svc
	h.terms = svc
	h.resolveScope = svc.ResolveCatalogScope
	return h
}
