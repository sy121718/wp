package producthttp

import (
	"context"
	productservice "go_wp/internal/module/product/service"
	"go_wp/public/test/support/htmltest"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// taxonomyDrawerStub 只实现抽屉渲染用到的读口；内嵌接口让其余方法保留 nil，被误调用即 panic。
type taxonomyDrawerStub struct {
	*productservice.Service

	attribute *productdto.AttributeResp
	category  *productdto.CategoryResp
	brand     *productdto.BrandResp
	tag       *productdto.TagResp
}

func (s *taxonomyDrawerStub) ResolveCatalogScope(_ context.Context, _ string) (*productcontract.CatalogScope, error) {
	return &productcontract.CatalogScope{ProjectID: "p1"}, nil
}

func (s *taxonomyDrawerStub) CategoryNodes(context.Context, string) ([]*productdto.CategoryResp, error) {
	return []*productdto.CategoryResp{}, nil
}

func (s *taxonomyDrawerStub) ListTagRuleTypes(context.Context) []*productdto.TagRuleTypeResp {
	return []*productdto.TagRuleTypeResp{
		{Type: "new_arrival", ParamKeys: []string{"days"}},
		{Type: "price_range", ParamKeys: []string{"minPrice", "maxPrice"}},
	}
}

func (s *taxonomyDrawerStub) GetAttribute(context.Context, *productdto.GetAttributeReq) (*productdto.AttributeResp, error) {
	return s.attribute, nil
}

func (s *taxonomyDrawerStub) GetCategory(context.Context, *productdto.GetCategoryReq) (*productdto.CategoryResp, error) {
	return s.category, nil
}

func (s *taxonomyDrawerStub) GetBrand(context.Context, *productdto.GetBrandReq) (*productdto.BrandResp, error) {
	return s.brand, nil
}

func (s *taxonomyDrawerStub) GetTag(context.Context, *productdto.GetTagReq) (*productdto.TagResp, error) {
	return s.tag, nil
}

// drawerRenderProbe 记录本次渲染选中的模板与首次 Jet 渲染错误，再交给真实渲染器。
// 只留第一次错误：失败出口会用同一渲染器再渲错误模板，覆盖掉真正的原因。
type drawerRenderProbe struct {
	delegate web.Renderer
	template string
	err      error
}

func (p *drawerRenderProbe) View(w http.ResponseWriter, req *http.Request, status int, template string, data any) error {
	p.template = template
	err := p.delegate.View(w, req, status, template, data)
	if err != nil && p.err == nil {
		p.err = err
	}
	return err
}

// taxonomyDrawerEngine 将抽屉入口挂到同一页面组并注入请求上下文。
func taxonomyDrawerEngine(t *testing.T, stub *taxonomyDrawerStub) (*web.Router, *drawerRenderProbe) {
	t.Helper()
	h := newProductTestHandle(stub)
	engine := web.New(nil)
	probe := &drawerRenderProbe{delegate: templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true)}
	engine.SetRenderer(probe)
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			switch method + " " + path {
			case "POST /api/product/attribute/create", "POST /api/product/attribute/update",
				"POST /api/product/category/create", "POST /api/product/category/update",
				"POST /api/product/tag/create", "POST /api/product/tag/update":
				return true
			}
			return false
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Set("button_set", map[string]bool{
			"product.attribute_create": true, "product.attribute_update": true,
			"product.category_create": true, "product.category_update": true,
			"product.tag_create": true, "product.tag_update": true,
		})
		c.Next()
	})
	admin := engine.Group("/admin").Scene("product").Page()
	admin.GET("/product-attributes/new", h.ProductAttributeNewPage)
	admin.GET("/product-attributes/edit", h.ProductAttributeEditPage)
	admin.GET("/product-categories/new", h.ProductCategoryNewPage)
	admin.GET("/product-categories/edit", h.ProductCategoryEditPage)
	admin.GET("/product-brands/new", h.ProductBrandNewPage)
	admin.GET("/product-brands/edit", h.ProductBrandEditPage)
	admin.GET("/product-tags/new", h.ProductTagNewPage)
	admin.GET("/product-tags/edit", h.ProductTagEditPage)
	return engine, probe
}

// taxonomyDrawerBody 跑一次真实请求，失败时把响应体一起打出来（Jet 报错在体里最可读）。
func taxonomyDrawerBody(t *testing.T, stub *taxonomyDrawerStub, target string) (string, *drawerRenderProbe) {
	t.Helper()
	engine, probe := taxonomyDrawerEngine(t, stub)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK || probe.err != nil {
		t.Fatalf("%s 状态码 = %d，渲染错误 = %v，响应体 = %s", target, rec.Code, probe.err, rec.Body.String())
	}
	return rec.Body.String(), probe
}

// assertTaxonomyDrawerFragment 断言片段根、表单与保存按钮文案都在。
func assertTaxonomyDrawerFragment(t *testing.T, body, saveLabel string) {
	t.Helper()
	if strings.Count(body, "data-drawer-fragment") != 1 || strings.Count(body, "<form") != 1 {
		t.Fatalf("抽屉根和表单必须各出现一次：%s", body)
	}
	for _, want := range []string{`name="projectId" value="p1"`, "data-write-close", saveLabel} {
		if !strings.Contains(body, want) {
			t.Fatalf("抽屉片段缺少 %q，完整响应 = %s", want, body)
		}
	}
}

// 同一份表单用空实体表示新建，避免误发更新请求。
func TestProductTaxonomyDrawersNewShape(t *testing.T) {
	cases := []struct {
		name   string
		target string
		tpl    string
		save   string
	}{
		{"attribute", "/admin/product-attributes/new?project=p1&drawer=1", ProductAttributeFormDrawerTemplate, "新建属性组"},
		{"category", "/admin/product-categories/new?project=p1&drawer=1", ProductCategoryFormDrawer, "新建分类"},
		{"brand", "/admin/product-brands/new?project=p1&drawer=1", ProductBrandFormDrawer, "保存"},
		{"tag", "/admin/product-tags/new?project=p1&drawer=1", ProductTagFormDrawer, "新建标签"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, probe := taxonomyDrawerBody(t, &taxonomyDrawerStub{}, tc.target)
			if probe.template != tc.tpl {
				t.Fatalf("模板 = %q，期望 %q", probe.template, tc.tpl)
			}
			assertTaxonomyDrawerFragment(t, body, tc.save)
			if tc.name == "tag" && (!strings.Contains(body, "new_arrival") || !strings.Contains(body, "新品") || strings.Contains(body, "<template")) {
				t.Fatalf("规则候选应输出实际选项文字，不能残留 template：%s", body)
			}
			if !strings.Contains(body, `action="/api/product/`+tc.name+`/create"`) || strings.Contains(body, `name="id"`) {
				t.Fatalf("新建抽屉必须提交到创建接口且不含 id 字段：%s", body)
			}
		})
	}
}

// 编辑形状：handler 传实体，抽屉要用实体回填字段并走 update 端点。
func TestProductTaxonomyDrawersEditShape(t *testing.T) {
	cases := []struct {
		name   string
		target string
		tpl    string
		save   string
		entity string
		action string
		stub   *taxonomyDrawerStub
	}{
		{
			name: "attribute", target: "/admin/product-attributes/edit?project=p1&id=a1&drawer=1",
			tpl: ProductAttributeFormDrawerTemplate, save: "保存属性组", entity: "颜色组合",
			action: "/api/product/attribute/update",
			stub: &taxonomyDrawerStub{attribute: &productdto.AttributeResp{
				ID: "a1", ProjectID: "p1", Key: "color", Name: "颜色组合", Sort: 2, IsVariation: true}},
		},
		{
			name: "category", target: "/admin/product-categories/edit?project=p1&id=c1&drawer=1",
			tpl: ProductCategoryFormDrawer, save: "保存分类", entity: "服装分类",
			action: "/api/product/category/update",
			stub: &taxonomyDrawerStub{category: &productdto.CategoryResp{
				ID: "c1", ProjectID: "p1", Name: "服装分类", Slug: "cloth", Sort: 1}},
		},
		{
			name: "brand", target: "/admin/product-brands/edit?project=p1&id=b1&drawer=1",
			tpl: ProductBrandFormDrawer, save: "保存", entity: "山野品牌",
			action: "/api/product/brand/update",
			stub:   &taxonomyDrawerStub{brand: &productdto.BrandResp{ID: "b1", ProjectID: "p1", Name: "山野品牌"}},
		},
		{
			name: "tag", target: "/admin/product-tags/edit?project=p1&id=t1&drawer=1",
			tpl: ProductTagFormDrawer, save: "保存标签", entity: "秋季新品",
			action: "/api/product/tag/update",
			stub: &taxonomyDrawerStub{tag: &productdto.TagResp{
				ID: "t1", ProjectID: "p1", Name: "秋季新品", Slug: "autumn", Kind: "rule",
				RuleType: "new_arrival", RuleValues: productdto.RuleValuesResp{Days: 7, HasDays: true}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, probe := taxonomyDrawerBody(t, tc.stub, tc.target)
			if probe.template != tc.tpl {
				t.Fatalf("模板 = %q，期望 %q", probe.template, tc.tpl)
			}
			assertTaxonomyDrawerFragment(t, body, tc.save)
			for _, want := range []string{tc.entity, `name="id"`, tc.action} {
				if !strings.Contains(body, want) {
					t.Fatalf("编辑抽屉缺少 %q，完整响应 = %s", want, body)
				}
			}
		})
	}
}

// 手工标签：规则字段不能被服务端裁掉，只能收起来（hidden + showif 声明）。
func TestProductTagDrawerManualKeepsRuleFields(t *testing.T) {
	stub := &taxonomyDrawerStub{tag: &productdto.TagResp{
		ID: "t2", ProjectID: "p1", Name: "手工精选", Slug: "picked", Kind: "manual"}}
	body, _ := taxonomyDrawerBody(t, stub, "/admin/product-tags/edit?project=p1&id=t2&drawer=1")

	const ruleBox = `<div class="form-grid tag-rule-fields" data-show-if-field="kind" data-show-if-value="rule" hidden>`
	if !strings.Contains(body, ruleBox) {
		t.Fatalf("手工标签的规则字段未渲染成「默认隐藏」，完整响应 = %s", body)
	}
	for _, want := range []string{`name="ruleType"`, `name="days"`, `name="minPrice"`, `name="maxPrice"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("规则输入 %q 被服务端裁掉了", want)
		}
	}
}

// 自动标签：同一份 DOM 不能带隐藏标记，切到「自动」时规则字段立刻可用。
func TestProductTagDrawerRuleShapeShowsRuleFields(t *testing.T) {
	stub := &taxonomyDrawerStub{tag: &productdto.TagResp{
		ID: "t3", ProjectID: "p1", Name: "价格带", Slug: "band", Kind: "rule",
		RuleType: "price_range",
		RuleValues: productdto.RuleValuesResp{
			MinPrice: 10, HasMinPrice: true, MaxPrice: 99, HasMaxPrice: true}}}
	body, _ := taxonomyDrawerBody(t, stub, "/admin/product-tags/edit?project=p1&id=t3&drawer=1")

	const ruleBoxOpen = `<div class="form-grid tag-rule-fields" data-show-if-field="kind" data-show-if-value="rule">`
	if !strings.Contains(body, ruleBoxOpen) {
		t.Fatalf("自动标签的规则字段未展开，完整响应 = %s", body)
	}
	if strings.Contains(body, ruleBoxOpen[:len(ruleBoxOpen)-1]+` hidden>`) {
		t.Fatal("自动标签的规则字段仍带 hidden")
	}
	// 规则候选来自 handler 的 RuleTypes，缺了它下拉只剩空项。
	for _, want := range []string{`value="new_arrival"`, `value="price_range"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("规则下拉缺少候选 %q", want)
		}
	}
}

func TestTaxonomyFormPageAndDrawerPermissions(t *testing.T) {
	for _, kind := range []string{"attribute", "category", "tag"} {
		t.Run(kind, func(t *testing.T) {
			engine, _ := taxonomyDrawerEngine(t, &taxonomyDrawerStub{
				tag:       &productdto.TagResp{ID: "id1", Name: "标签", Kind: "manual"},
				category:  &productdto.CategoryResp{ID: "id1", Name: "分类"},
				attribute: &productdto.AttributeResp{ID: "id1", Name: "属性"},
			})
			collection := map[string]string{"tag": "tags", "attribute": "attributes", "category": "categories"}[kind]
			for _, canList := range []bool{true, false} {
				pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
					if method == http.MethodGet {
						return canList && path == "/admin/product-"+collection
					}
					return method == http.MethodPost && path == "/api/product/"+kind+"/create"
				}})
				for _, action := range []string{"new", "edit"} {
					for _, drawer := range []bool{false, true} {
						target := "/admin/product-" + collection + "/" + action + "?project=p1"
						if action == "edit" {
							target += "&id=id1"
						}
						if drawer {
							target += "&drawer=1"
						}
						rec := httptest.NewRecorder()
						engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
						body := rec.Body.String()
						endpoint := "/api/product/" + kind + "/create"
						if action == "edit" {
							endpoint = "/api/product/" + kind + "/update"
						}
						if rec.Code != http.StatusOK || strings.Contains(body, "data-drawer-fragment") != drawer {
							t.Fatalf("%s 应只含一个目标表单并匹配抽屉模式：状态码 %d，%s", target, rec.Code, headOf(body))
						}
						form := htmltest.PostForm(t, body, endpoint)
						if !strings.Contains(form, "data-write") {
							t.Fatalf("%s 缺少原生写入声明", endpoint)
						}
						if strings.Contains(form, `type="submit"`) != (action == "new") || strings.Contains(form, "data-write-close") != drawer || strings.Contains(form, "取消") != (!drawer && canList) {
							t.Fatalf("%s 列表权限 %v 时保存、关闭或取消链接不符合预期：%s", target, canList, form)
						}
					}
				}
			}
		})
	}
}
