package productlist

import (
	"html"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

func TestCatalogPagedDefaultsAndVisibility(t *testing.T) {
	for _, tc := range []struct {
		name          string
		props         map[string]any
		sections      int
		search, price bool
	}{
		{"商品中心", map[string]any{"layout": LayoutPagedGrid}, 4, true, true},
		{"只打开过价格", map[string]any{"layout": LayoutPagedGrid, "priceSlider": "on"}, 4, true, true},
		{"显式关闭", map[string]any{"layout": LayoutPagedGrid, "filters": "off", "toolbar": "off", "priceSlider": "off"}, 0, false, false},
		{"仅品牌及排序", map[string]any{"layout": LayoutPagedGrid, "filters": "brands", "toolbar": "sort", "priceSlider": "off"}, 1, false, false},
		{"首页普通网格", map[string]any{"layout": LayoutGrid}, 0, false, false},
		{"仅价格", map[string]any{"priceSlider": "on"}, 0, false, true},
		{"仅搜索", map[string]any{"toolbar": "search"}, 0, true, false},
		{"指定商品", map[string]any{"layout": LayoutPagedGrid, "pickedIds": pickA}, 0, false, false},
		{"手填卡片", map[string]any{"layout": LayoutPagedGrid, "dataMode": DataModeStatic}, 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.props["titleField"] = "item.name"
			view := buildViewOf(t, itemsColl(), tc.props, "")
			p := decodePropsOf(t, tc.props)
			if err := validateExtra(&p, "list"); err != nil {
				t.Fatal(err)
			}
			if len(view.FilterSections) != tc.sections || view.ShowSearch != tc.search || view.ShowPriceSlider != tc.price {
				t.Fatalf("分组 %d 搜索 %v 价格 %v", len(view.FilterSections), view.ShowSearch, view.ShowPriceSlider)
			}
			markup := renderProductList(t, view)
			_, classes := view.DeclareFeatures()
			for class, want := range map[string]bool{
				"btn":           tc.search || tc.sections > 0 || tc.price,
				"btn-primary":   tc.search || view.DataURL != "" && (tc.sections > 0 || tc.price),
				"btn-secondary": tc.sections > 0 || tc.price,
			} {
				if slices.Contains(classes, class) != want || strings.Contains(markup, class) != want {
					t.Errorf("公共按钮 %s 的声明和模板应同时为 %t，登记为 %v", class, want, classes)
				}
			}
			shown := tc.sections > 0 || tc.search || tc.price
			for token, want := range map[string]bool{"data-catalog-search-form": tc.search, "data-catalog-price-form": tc.price, "data-catalog-reset": shown, "sky-product-list-filter-toggle": tc.sections > 0 || tc.price} {
				if strings.Contains(markup, token) != want {
					t.Errorf("标记 %s，期望 %v", token, want)
				}
			}
			if css := listCSSFor(&p); strings.Contains(css, ".sky-product-list-price-range") != shown {
				t.Fatalf("目录样式与实际控件显隐不一致")
			}
		})
	}
	for _, p := range []*Props{{RatingOptions: "3,4"}, {PriceRanges: "100+", PriceSlider: "off"}, {FilterMinPrice: "200"}} {
		p.CollectionSource = collectionSourceProduct
		if !strings.Contains(listCSSFor(p), ".sky-product-list-filters") {
			t.Errorf("单独启用的条件缺少目录样式 %+v", p)
		}
	}
}

func TestCatalogFormsRetainScopeAndResetPage(t *testing.T) {
	v := buildViewOf(t, itemsColl(), map[string]any{"layout": LayoutPagedGrid, "filterCategoryId": pickA, "pageSize": 16, "toolbar": "search,sort,columns", "priceBounds": "0,500"}, "q=%E8%A1%AC%E8%A1%AB&page=3&brandId=demo&minPrice=40&maxPrice=200")
	raw := html.UnescapeString(renderProductList(t, v))
	for _, kind := range []string{"search", "price"} {
		_, part, ok := strings.Cut(raw, "data-catalog-"+kind+"-form>")
		if !ok {
			t.Fatalf("缺少 %s GET 表单", kind)
		}
		form, _, _ := strings.Cut(part, "</form>")
		for _, token := range []string{`name="categoryId" value="` + pickA + `"`, `name="brandId" value="demo"`, `name="pageSize" value="16"`, `value="衬衫"`} {
			if !strings.Contains(form, token) {
				t.Errorf("缺少预设 %s: %s", token, form)
			}
		}
		for _, key := range []string{"q", "minPrice", "maxPrice"} {
			if strings.Count(form, `name="`+key+`"`) != 1 {
				t.Errorf("%s 表单必须只提交一个 %s", kind, key)
			}
		}
		if strings.Contains(form, `name="page"`) || strings.Contains(form, `name="projectId"`) {
			t.Errorf("筛选应重置页码且不应携带工程信息")
		}
	}
	clear, err := url.Parse(v.SearchClearHref)
	if err != nil || clear.Query().Has("q") || clear.Query().Has("page") || clear.Query().Get("brandId") != "demo" || clear.Query().Get("categoryId") != pickA {
		t.Fatalf("清除搜索不应移除其他条件 %s", v.SearchClearHref)
	}
	if strings.Count(raw, `class="sky-product-list-toolbar"`) != 1 || !strings.Contains(raw, `maxlength="64"`) {
		t.Fatal("搜索框或工具栏未正确合并")
	}
}

func TestCatalogPagedGridCompile(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	src := itemsColl()
	for i := 0; i < 20; i++ {
		src.items = append(src.items, map[string]any{"name": "上架商品"})
	}
	node := nodeOf(t, map[string]any{"dataMode": "collection", "collectionSource": collectionSourceProduct, "layout": LayoutPagedGrid, "filterCategoryId": pickA, "priceSlider": "on", "pageSize": 16, "collectionLimit": 8, "titleField": "item.name"})
	page := &builder.Page{Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}}, Root: []*core.Node{node}}
	for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
		res, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithCollectionResolver(src), builder.WithUIStyle(templates.UICSS()))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := builder.RenderDocument(res)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{".btn-secondary", ".btn-primary", "--ui-icon-chevron:", "var(--sky-btn-radius,", "var(--sky-btn-bg,"} {
			if !strings.Contains(doc, token) {
				t.Errorf("预览或发布文档缺少按钮基座与主题样式 %s", token)
			}
		}
		if src.Filter[filterKeyCategoryID] != pickA {
			t.Fatal("发布或预览丢失分类范围")
		}
		for _, token := range []string{"data-catalog-search-form", "data-catalog-price-form", "一次性", "Alibarbar", "新品", "颜色", "data-catalog-reset"} {
			if !strings.Contains(res.HTML, token) {
				t.Errorf("产物缺少 %s", token)
			}
		}
		for _, token := range []string{".sky-product-list-price-range", ".sky-product-list-search", ".sky-product-list-filter-toggle", "@container", "input:checked"} {
			if !strings.Contains(string(res.CSS), token) {
				t.Errorf("样式缺少 %s", token)
			}
		}
		if count := strings.Count(res.HTML, ">上架商品</h3>"); count != 16 {
			t.Fatalf("首屏应与每页 16 条一致，实际 %d", count)
		}
	}
}

func TestCatalogNestedCategoryAndAttributeSelection(t *testing.T) {
	src := itemsColl()
	src.options.Categories = append(src.options.Categories,
		core.CollectionFilterChoice{ID: "cat-3", Name: "三级分类", ParentID: "cat-2"},
		core.CollectionFilterChoice{ID: "cat-4", Name: "<额外分类>"},
	)
	view := buildViewOf(t, src, map[string]any{
		"filters": "categories,attributes", "filterCategoryId": "cat-3", "filterOptions": "color:red,color:blue",
	}, "")
	markup := renderProductList(t, view)
	if strings.Count(markup, `<span class="sky-product-list-node-box" aria-hidden="true"></span>`) != 4 {
		t.Errorf("分类链接应由一个可交互元素和装饰标记组成：%s", markup)
	}
	if strings.Count(markup, `data-catalog-category=`) != 4 || strings.Count(markup, `class="sky-product-list-node-group" open`) != 2 ||
		!strings.Contains(markup, `data-catalog-category="cat-1,cat-2,cat-3"`) || !strings.Contains(markup, "三级分类") ||
		!strings.Contains(markup, "&lt;额外分类&gt;") {
		t.Fatalf("分类子树结构、标签转义或展开状态错误：%s", markup)
	}
	attr := view.FilterSections[1]
	if attr.Kind != "attributes" || len(attr.Options) != 2 || !attr.Options[0].Active || !attr.Options[1].Active {
		t.Fatalf("属性回显与取数不符 %+v", attr)
	}
}

func TestCatalogFilterDeclarations(t *testing.T) {
	ct, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	multi := false
	for _, ctl := range ct {
		switch ctl.Key {
		case "filterOptionKey", "filterOptionValue":
			t.Errorf("检查器不应再要求手输 %s", ctl.Key)
		case "filterOptions":
			multi = ctl.Kind == core.ControlMultiEntityRef && len(ctl.Options) == 1 && ctl.Options[0].Value == "attribute"
		}
	}
	if !multi {
		t.Fatal("属性必须支持按集合候选多选")
	}
	for _, p := range []*Props{{Filters: "off,categories"}, {Toolbar: "search,off"}, {Toolbar: "unknown"}} {
		p.TitleField = "item.name"
		if err := validateExtra(p, "list"); err == nil {
			t.Errorf("应拒绝冲突或未知的工具配置 %+v", p)
		}
	}
}

func TestCatalogCompactSortUsesPublishedLinks(t *testing.T) {
	for _, tc := range []struct {
		toolbar               string
		defaults, sort, panel bool
	}{
		{"", true, true, true},
		{"search", false, false, true},
		{"off", false, false, true},
		{"sort", false, true, true},
		{"sort,columns", false, true, false},
	} {
		props := map[string]any{"layout": LayoutPagedGrid, "toolbar": tc.toolbar, "orderBy": OrderPriceAsc}
		if !tc.panel {
			props["filters"] = "off"
			props["priceSlider"] = "off"
		}
		view := buildViewOf(t, itemsColl(), props, "")
		raw := renderProductList(t, view)
		if strings.Contains(raw, "data-catalog-default>") != tc.defaults || strings.Contains(raw, "data-catalog-sort-current") != tc.sort {
			t.Errorf("工具栏 %q 未正确区分默认排序与显式配置", tc.toolbar)
		}
		if !strings.Contains(raw, `data-panel-size="narrow"`) {
			t.Errorf("工具栏 %q 应有手机筛选入口", tc.toolbar)
		}
		if tc.sort {
			_, menu, found := strings.Cut(raw, "data-catalog-sort")
			menu, _, _ = strings.Cut(menu, "</details>")
			if !found || !strings.Contains(menu, "data-catalog-sort-current>价格从低到高</span>") || strings.Count(menu, "data-catalog-query=") != 6 || strings.Count(raw, `data-catalog-query="orderBy=priceAsc`) != 1 {
				t.Errorf("工具栏 %q 未保留当前排序或重复渲染排序链接 %s", tc.toolbar, menu)
			}
		}
	}
}
