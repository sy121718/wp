package producthttp

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
)

const taxonomyDriverText = `pq: relation "product_attributes" does not exist (SQLSTATE 42P01)`

type taxonomyPage struct {
	name     string
	route    string
	path     string
	basePath string
	success  func() *productPageReaderStub
	empty    func() *productPageReaderStub
	rendered []string
}

var taxonomyPages = []taxonomyPage{
	{
		name:     "标签页",
		route:    "/admin/product-tags",
		path:     "/admin/product-tags?project=p1",
		basePath: "/admin/product-tags",
		success: func() *productPageReaderStub {
			return &productPageReaderStub{tags: []*productdto.TagResp{{ID: "t1", Name: "手工标签", Kind: "manual"}}}
		},
		empty: func() *productPageReaderStub {
			return &productPageReaderStub{}
		},
		rendered: []string{"手工标签"},
	},
	{
		name:     "分类页",
		route:    "/admin/product-categories",
		path:     "/admin/product-categories?project=p1",
		basePath: "/admin/product-categories",
		success: func() *productPageReaderStub {
			return &productPageReaderStub{categories: []*productdto.CategoryResp{{ID: "c1", ProjectID: "p1", Name: "男装"}}}
		},
		empty: func() *productPageReaderStub {
			return &productPageReaderStub{}
		},
		rendered: []string{"男装"},
	},
	{
		name:     "品牌页",
		route:    "/admin/product-brands",
		path:     "/admin/product-brands?project=p1",
		basePath: "/admin/product-brands",
		success: func() *productPageReaderStub {
			return &productPageReaderStub{brands: []*productdto.BrandResp{{ID: "b1", Name: "品牌一"}}}
		},
		empty: func() *productPageReaderStub {
			return &productPageReaderStub{}
		},
		rendered: []string{"品牌一"},
	},
}

func taxonomyHandle(stub *productPageReaderStub) *ProductHandle {
	return &ProductHandle{
		svc: stub,
	}
}

func failTaxonomyView(p taxonomyPage, err error) *productPageReaderStub {
	stub := p.success()
	switch {
	case stub.categories != nil:
		stub.categoryErr = err
	case stub.brands != nil:
		stub.brandErr = err
	default:
		stub.tagErr = err
	}
	return stub
}

func TestTaxonomyPagesLoadFailureRendersSamePage(t *testing.T) {
	for _, p := range taxonomyPages {
		t.Run(p.name, func(t *testing.T) {
			rec := productPageRequestFor(t, taxonomyHandle(failTaxonomyView(p, errors.New(taxonomyDriverText))), p.route, p.path)
			body := assertProductHTMLFailure(t, p.name+"主数据没读到", rec, http.StatusInternalServerError)
			for _, part := range []string{"42P01", `relation "`, "does not exist", "pq:"} {
				if strings.Contains(body, part) {
					t.Fatalf("%s：正文里出现了驱动原文 %q，body=%s", p.name, part, headOf(body))
				}
			}
		})
	}
}

func TestTaxonomyPagesUnknownProjectIsBadRequest(t *testing.T) {
	productPageErrWords(t)
	for _, p := range taxonomyPages {
		t.Run(p.name, func(t *testing.T) {
			rec := productPageRequestFor(t, taxonomyHandle(failTaxonomyView(p, productenums.Err(productenums.ErrInvalidParam))), p.route, p.basePath+"?project=does-not-exist")
			body := assertProductHTMLFailure(t, p.name+"未知工程", rec, http.StatusBadRequest)
			if !strings.Contains(body, "请求参数无效") {
				t.Fatalf("%s：错误文案缺少「请求参数无效」，body=%s", p.name, headOf(body))
			}
		})
	}
}

func TestTaxonomyPagesSuccessRendersPage(t *testing.T) {
	for _, p := range taxonomyPages {
		t.Run(p.name, func(t *testing.T) {
			rec := productPageRequestFor(t, taxonomyHandle(p.success()), p.route, p.path)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 成功档应 200，实际 %d，body=%s", p.name, rec.Code, headOf(rec.Body.String()))
			}
			if got := rec.Header().Get("Cache-Control"); got == "no-store" {
				t.Fatalf("%s 成功页不该标 no-store（那是失败页的档）", p.name)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "</html>") {
				t.Fatalf("%s 成功页页壳不完整，body=%s", p.name, headOf(body))
			}
			if strings.HasPrefix(strings.TrimSpace(body), "{") {
				t.Fatalf("%s 成功页输出了 JSON 报文，body=%s", p.name, headOf(body))
			}
			for _, want := range p.rendered {
				if !strings.Contains(body, want) {
					t.Fatalf("%s：数据行 %q 没被装出来（行装配被删掉也能绿？），body=%s", p.name, want, headOf(body))
				}
			}
		})
	}
}

func TestTaxonomyPagesForwardRequestParams(t *testing.T) {
	for _, p := range taxonomyPages {
		t.Run(p.name, func(t *testing.T) {
			stub := p.success()
			productPageRequestFor(t, taxonomyHandle(stub), p.route, p.basePath+"?project=p1&keyword=衬衫&page=3")

			var gotProject, gotKeyword string
			var gotPage int
			if len(stub.queryReqs) != 1 {
				t.Fatalf("查询次数=%d", len(stub.queryReqs))
			}
			gotProject, gotKeyword, gotPage = stub.queryReqs[0].ProjectID, stub.queryReqs[0].Keyword, stub.queryReqs[0].Page
			if gotProject != "p1" || gotKeyword != "衬衫" || gotPage != 3 {
				t.Fatalf("%s：三个参数应原样转发，实际 project=%q keyword=%q page=%d", p.name, gotProject, gotKeyword, gotPage)
			}
		})
	}
}

func TestTaxonomyPagesEmptyResultIsNotFailure(t *testing.T) {
	for _, p := range taxonomyPages {
		t.Run(p.name, func(t *testing.T) {
			rec := productPageRequestFor(t, taxonomyHandle(p.empty()), p.route, p.path)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 空数据是空态不是失败，应 200，实际 %d，body=%s", p.name, rec.Code, headOf(rec.Body.String()))
			}
			if got := rec.Header().Get("Cache-Control"); got == "no-store" {
				t.Fatalf("%s 空态不该标 no-store", p.name)
			}
			if strings.HasPrefix(strings.TrimSpace(rec.Body.String()), "{") {
				t.Fatalf("%s 空态输出了 JSON 报文，body=%s", p.name, headOf(rec.Body.String()))
			}
		})
	}
}

func TestTaxonomyPagesFailureIsNeverAPage(t *testing.T) {
	for _, p := range taxonomyPages {
		t.Run(p.name, func(t *testing.T) {
			rec := productPageRequestFor(t, taxonomyHandle(failTaxonomyView(p, errors.New(taxonomyDriverText))), p.route, p.path)
			body := assertProductHTMLFailure(t, p.name+"失败形态", rec, http.StatusInternalServerError)
			if strings.Contains(body, "empty-state") {
				t.Fatalf("%s：失败报文里出现了空态容器，body=%s", p.name, headOf(body))
			}
		})
	}
}

type taxonomyEditPageStub struct {
	*productPageReaderStub
}

func (s *taxonomyEditPageStub) GetBrand(_ context.Context, req *productdto.GetBrandReq) (*productdto.BrandResp, error) {
	for _, b := range s.brands {
		if b != nil && b.ID == req.ID {
			return b, nil
		}
	}
	return nil, errors.New("not found")
}

func TestTaxonomyPagesUseDrawerEntries(t *testing.T) {
	// 四个分类学页面统一「顶栏新建走右抽屉 + 行内精简为编辑/删除」：左侧常驻内联表单与冗余预览/双编辑入口均已移除。
	for _, p := range taxonomyPages {
		t.Run(p.name+"_抽屉入口", func(t *testing.T) {
			rec := taxonomyJSONWriteRequest(t, taxonomyHandle(p.success()), p.route, p.path, taxonomyAllButtons())
			body := rec.Body.String()
			assertContainsAll(t, body, []string{
				"data-drawer-open",
				`data-drawer-src="`,
			})
			for _, unwanted := range []string{"taxonomy-split", "预览前台", "完整编辑"} {
				if strings.Contains(body, unwanted) {
					t.Fatalf("列表页不该再包含 %q", unwanted)
				}
			}
		})
	}
	for _, route := range []string{"/admin/product-categories", "/admin/product-brands", "/admin/product-tags"} {
		rec := taxonomyJSONWriteRequest(t, taxonomyHandle(&productPageReaderStub{
			categories: []*productdto.CategoryResp{{ID: "c1", ProjectID: "p1", Name: "男装"}},
			brands:     []*productdto.BrandResp{{ID: "b1", ProjectID: "p1", Name: "品牌一"}},
			tags:       []*productdto.TagResp{{ID: "t1", ProjectID: "p1", Name: "手工标签", Kind: "manual"}},
		}), route, route+"?project=p1", taxonomyAllButtons())
		body := rec.Body.String()
		assertContainsAll(t, body, []string{"data-drawer-open", "编辑", "删除"})
		for _, unwanted := range []string{"预览前台", "完整编辑"} {
			if strings.Contains(body, unwanted) {
				t.Fatalf("%s 列表行操作列不该再包含 %q", route, unwanted)
			}
		}
	}
}

// 抽屉片段必须单根带 data-drawer-fragment，否则前端会把正常 HTML 判成「无效抽屉片段」。
func TestTaxonomyDrawerFragmentsHaveRoot(t *testing.T) {
	for _, name := range []string{
		"product_attribute_form.html", "product_category_form.html",
		"product_brand_form.html", "product_tag_form.html",
	} {
		raw, err := os.ReadFile("../../../../templates/admin/product/drawers/" + name)
		if err != nil {
			t.Fatalf("读抽屉模板 %s 失败: %v", name, err)
		}
		if !strings.Contains(string(raw), "data-drawer-fragment") {
			t.Fatalf("%s 根节点缺少 data-drawer-fragment", name)
		}
	}
}

// 编辑态抽屉：GET 带 drawer=1 时返回片段而非整页。
func TestTaxonomyEditDrawerReturnsFragment(t *testing.T) {
	h := &ProductHandle{svc: &taxonomyEditPageStub{
		productPageReaderStub: &productPageReaderStub{
			brands: []*productdto.BrandResp{{ID: "b1", ProjectID: "p1", Name: "品牌一", Slug: "brand-one"}},
		},
	}}
	rec := taxonomyJSONWriteRequest(t, h, "/admin/product-brands/edit", "/admin/product-brands/edit?project=p1&id=b1&drawer=1", taxonomyAllButtons())
	if rec.Code != http.StatusOK {
		t.Fatalf("品牌编辑抽屉 = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	assertContainsAll(t, body, []string{
		"data-drawer-fragment",
		`method="post" action="/api/product/brand/update"`,
		`data-write-target="result"`,
		`value="b1"`,
		`value="品牌一"`,
	})
	if strings.Contains(body, "</html>") {
		t.Fatal("抽屉片段不该渲染整页壳")
	}
}
