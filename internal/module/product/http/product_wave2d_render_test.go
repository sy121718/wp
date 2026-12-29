package producthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type wave2dSiteReaderStub struct {
	projectcontract.SiteReader
	sites []projectcontract.SiteResp
}

func (s *wave2dSiteReaderStub) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return s.sites, nil
}

type wave2dTemplateStub struct {
	contenttemplatecontract.ContentTemplateService
}

func (s *wave2dTemplateStub) List(context.Context, *contenttemplatecontract.ListReq) ([]*contenttemplatecontract.TemplateResp, error) {
	return nil, nil
}

func (s *wave2dTemplateStub) ResolveTemplateByRoleScoped(context.Context, string, string, string) (*contenttemplatecontract.ResolvedTemplate, error) {
	return nil, nil
}

type wave2dInstanceStub struct {
	presentationcontract.PresentationService
}

func (s *wave2dInstanceStub) GetByEntity(_ context.Context, req *presentationcontract.GetByEntityReq) (*presentationcontract.InstanceResp, error) {
	if req.SiteID == "site-new" {
		return nil, nil
	}
	return &presentationcontract.InstanceResp{ID: "instance-" + req.SiteID, ProjectID: req.ProjectID}, nil
}

type wave2dAttemptReaderStub struct {
	*publicationReaderStub
	gotReq *productdto.PublishAttemptListReq
}

func (s *wave2dAttemptReaderStub) ProductPublishAttempts(_ context.Context, req *productdto.PublishAttemptListReq) (*productdto.PublishAttemptListResp, error) {
	s.gotReq = req
	return &productdto.PublishAttemptListResp{
		Ready:    true,
		Page:     1,
		Size:     10,
		HasMore:  true,
		NextPage: 2,
		Rows: []productdto.PublishAttemptRowResp{
			{ID: 1, Trigger: "manual", Outcome: "success"},
			{ID: 2, Trigger: "create", Outcome: "failed", Langs: []string{"zh-CN", "en-US"}},
		},
	}, nil
}

type wave2dTaxonomyStub struct {
	*productPageReaderStub
}

func (s *wave2dTaxonomyStub) GetCategory(context.Context, *productdto.GetCategoryReq) (*productdto.CategoryResp, error) {
	return s.categories[0], nil
}

func (s *wave2dTaxonomyStub) CategoryNodes(context.Context, string) ([]*productdto.CategoryResp, error) {
	return s.categories, nil
}

func (s *wave2dTaxonomyStub) GetBrand(context.Context, *productdto.GetBrandReq) (*productdto.BrandResp, error) {
	return s.brands[0], nil
}

func (s *wave2dTaxonomyStub) GetTag(context.Context, *productdto.GetTagReq) (*productdto.TagResp, error) {
	return s.tags[0], nil
}

func (s *wave2dTaxonomyStub) ListTagRuleTypes(context.Context) []*productdto.TagRuleTypeResp {
	return nil
}

func TestWave2DTaxonomyEditPagesIncludeSiteID(t *testing.T) {
	single := &wave2dSiteReaderStub{sites: []projectcontract.SiteResp{{ID: "site-1", Name: "主站"}}}
	multi := &wave2dSiteReaderStub{sites: []projectcontract.SiteResp{
		{ID: "site-1", Name: "站点一"},
		{ID: "site-2", Name: "站点二"},
		{ID: "site-new", Name: "无实例站点"},
	}}
	stub := &wave2dTaxonomyStub{productPageReaderStub: &productPageReaderStub{
		categories: []*productdto.CategoryResp{{ID: "c1", ProjectID: "p1", Name: "男装", Slug: "men"}},
		brands:     []*productdto.BrandResp{{ID: "b1", ProjectID: "p1", Name: "品牌甲", Slug: "brand-a"}},
		tags:       []*productdto.TagResp{{ID: "t1", ProjectID: "p1", Name: "精选", Slug: "featured", Kind: "manual"}},
	}}
	deps := productservice.DetailTemplateDeps{
		Templates: &wave2dTemplateStub{},
		Instances: &wave2dInstanceStub{},
	}

	cases := []struct {
		name   string
		path   string
		target string
		route  func(*ProductHandle) web.ResultHandler
		want   []string
	}{
		{
			name:   "category-single-site",
			path:   "/admin/product-categories/edit",
			target: "/admin/product-categories/edit?project=p1&id=c1",
			route:  func(h *ProductHandle) web.ResultHandler { return h.ProductCategoryEditPage },
			want:   []string{`siteId=site-1`, `name="siteId" value="site-1"`},
		},
		{
			name:   "brand-single-site",
			path:   "/admin/product-brands/edit",
			target: "/admin/product-brands/edit?project=p1&id=b1",
			route:  func(h *ProductHandle) web.ResultHandler { return h.ProductBrandEditPage },
			want:   []string{`siteId=site-1`, `name="siteId" value="site-1"`},
		},
		{
			name:   "tag-single-site",
			path:   "/admin/product-tags/edit",
			target: "/admin/product-tags/edit?project=p1&id=t1",
			route:  func(h *ProductHandle) web.ResultHandler { return h.ProductTagEditPage },
			want:   []string{`siteId=site-1`, `name="siteId" value="site-1"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newProductTestHandle(stub, ProductHandleDeps{Sites: single, DetailDeps: deps})
			engine := newProductPageEngine(t)
			pageview.SetAdminPort(pageview.AdminPort{
				CanAccess: func(*web.Ctx, string, string) bool { return true },
			})
			t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
			engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
			engine.Group("").Scene("product").Page().GET(tc.path, tc.route(h))
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 应返回 200，实际 %d：%s", tc.name, rec.Code, headOf(rec.Body.String()))
			}
			body := rec.Body.String()
			for _, w := range tc.want {
				if !strings.Contains(body, w) {
					t.Fatalf("%s 缺少 %q：%s", tc.name, w, headOf(body))
				}
			}
		})
	}

	t.Run("category-multi-site-selector", func(t *testing.T) {
		h := newProductTestHandle(stub, ProductHandleDeps{Sites: multi, DetailDeps: deps})
		engine := newProductPageEngine(t)
		pageview.SetAdminPort(pageview.AdminPort{
			CanAccess: func(*web.Ctx, string, string) bool { return true },
			Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
				if method != http.MethodPost || !strings.HasPrefix(path, "/admin/product-taxonomy/") {
					return nil
				}
				return &pageview.Resource{URL: path, Title: path}
			},
		})
		t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
		engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		engine.Group("").Scene("product").Page().GET("/admin/product-categories/edit", h.ProductCategoryEditPage)
		for _, id := range []string{"", "other", "site-new", "site-2"} {
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/product-categories/edit?project=p1&id=c1&siteId="+id, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("多站分类编辑页应 200，实际 %d", rec.Code)
			}
			body := rec.Body.String()
			for _, w := range []string{`id="tax-landing-site"`, `value="site-1"`, `value="site-2"`} {
				if !strings.Contains(body, w) {
					t.Fatalf("多站分类编辑页缺少站点选择器 %q", w)
				}
			}
			if id == "site-new" {
				if strings.Contains(body, "/admin/product-taxonomy/preview") || !strings.Contains(body, `action="/admin/product-taxonomy/publish"`) {
					t.Fatal("无实例站点不应展示预览，应保留发布入口")
				}
				continue
			}
			if id != "site-2" {
				if strings.Contains(body, "/admin/product-taxonomy/") {
					t.Fatalf("未选中站点时不应展示预览或操作入口 %q", id)
				}
				continue
			}
			for _, w := range []string{"siteId=site-2", `action="/admin/product-taxonomy/apply-template"`, `action="/admin/product-taxonomy/publish"`, `action="/admin/product-taxonomy/visual"`} {
				if !strings.Contains(body, w) {
					t.Fatalf("多站点操作缺少 %q", w)
				}
			}
			if strings.Count(body, `name="siteId" value="site-2"`) != 3 || strings.Contains(body, `name="siteId" value="site-1"`) {
				t.Fatal("三个操作表单应只提交当前选中站点")
			}
		}
	})
}

func TestWave2DProductEditUsesSelectablePrimaryCategory(t *testing.T) {
	p := productRowForRender()
	p.CategoryIDs = []string{"c1"}
	p.PrimaryCategoryID = "c1"
	s := &productPageReaderStub{
		product:    p,
		categories: []*productdto.CategoryResp{{ID: "c1", Name: "服装"}, {ID: "c2", Name: "鞋靴"}},
	}
	rec := editorRequest(t, newProductTestHandle(s), "/admin/products/edit?project=p1&product=prod-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("编辑页应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `<input type="hidden" name="primaryCategoryId"`) {
		t.Fatal("primaryCategoryId 不应再使用固定 hidden 输入框")
	}
	for _, want := range []string{`<select class="form-select" id="product-edit-primary-category" name="primaryCategoryId">`, `<option value=""`, `value="c1" selected`} {
		if !strings.Contains(body, want) {
			t.Fatalf("编辑页缺少主分类选择器片段 %q", want)
		}
	}
}

func TestWave2DAttributeDeleteFormIncludesProjectID(t *testing.T) {
	stub := &productPageReaderStub{
		scope:      &productcontract.CatalogScope{ProjectID: "proj-custom"},
		attributes: []*productdto.AttributeResp{{ID: "attr-1", Name: "颜色", Key: "color"}},
	}
	h := newProductTestHandle(stub)
	engine := newProductPageEngine(t)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(*web.Ctx, string, string) bool { return true },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Group("").Scene("product").GET("/admin/product-attributes", h.ProductAttributesPage)
	if err := engine.Group("/admin/product-attributes").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/product-attributes?project=proj-custom", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("属性列表页应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	idx := strings.Index(body, `id="attr-del-attr-1"`)
	if idx < 0 {
		t.Fatal("缺少行内删除表单 attr-del-attr-1")
	}
	segment := body[idx:]
	if end := strings.Index(segment, "</form>"); end > 0 {
		segment = segment[:end]
	}
	if !strings.Contains(segment, `name="projectId" value="proj-custom"`) {
		t.Fatalf("属性行内删除表单缺少 projectId 隐藏域：%s", segment)
	}
}

func TestWave2DPublishAttemptsNextPageUsesNormalizedPage(t *testing.T) {
	reader := &wave2dAttemptReaderStub{publicationReaderStub: &publicationReaderStub{}}
	h := newProductTestHandle(reader)
	engine := newProductPageEngine(t)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Group("").Scene("product").Fragment().GET("/api/product/publish-attempts", h.ProductPublishAttempts)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/product/publish-attempts?project=p1&productId=prod-1&drawer=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("发布历史抽屉应 200，实际 %d：%s", rec.Code, headOf(rec.Body.String()))
	}
	body := rec.Body.String()
	if !strings.Contains(body, "手动发布") || !strings.Contains(body, "首次发布") || !strings.Contains(body, "失败") || !strings.Contains(body, "zh-CN, en-US") || strings.Contains(body, "<template") {
		t.Fatalf("触发方式应输出实际文字，不能残留 template：%s", body)
	}
	if strings.Count(body, "data-drawer-fragment") != 1 || strings.Count(body, "data-row") != 2 {
		t.Fatalf("抽屉必须只输出一个根和一组发布记录：%s", body)
	}
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/product/publish-attempts?project=p1&productId=prod-1", nil))
	rows := strings.TrimSpace(rec.Body.String())
	content, opened := strings.CutPrefix(strings.TrimSpace(body), `<div data-drawer-fragment data-drawer-readonly class="ph-box">`)
	content, closed := strings.CutSuffix(content, "</div>")
	if rec.Code != http.StatusOK || !opened || !closed || strings.TrimSpace(content) != rows {
		t.Fatalf("独立行响应必须只包含同一组记录和翻页按钮：%d %s", rec.Code, rows)
	}
	if !strings.Contains(body, "project=p1&amp;productId=prod-1&amp;page=2&amp;size=10") {
		t.Fatalf("加载更多应保留工程、商品及业务层给出的页码和每页条数：%s", body)
	}
}
