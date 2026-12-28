package templates

import (
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func productP2Render(t *testing.T, name string, data map[string]any) *html.Node {
	t.Helper()
	out := assertGroupDPage(t, name, data, "</html>")
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func productP2Table(t *testing.T, root *html.Node) (*html.Node, []*html.Node, []*html.Node) {
	t.Helper()
	tables := peAll(root, func(n *html.Node) bool { return peEl(n, "table") && peClass(n, "data-table") })
	if len(tables) != 1 {
		t.Fatalf("应有唯一数据表，实际 %d", len(tables))
	}
	headers := peAll(tables[0], func(n *html.Node) bool { return peEl(n, "th") })
	body := peAll(tables[0], func(n *html.Node) bool { return peEl(n, "tbody") })[0]
	cells := peAll(body, func(n *html.Node) bool { return peEl(n, "td") })
	return tables[0], headers, cells
}

func productP2Text(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var text string
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		text += productP2Text(child)
	}
	return strings.TrimSpace(text)
}

func TestProductP2ListStatusAndMetrics(t *testing.T) {
	row := groupDProductRow()
	row.Status = "published"
	row.Rating.Rating = 4.5
	row.Rating.RatingCount = 12
	root := productP2Render(t, "products", productCatalogData(map[string]any{
		"SelectedProject": "pr1", "Projects": groupDProjects(), "Err": "",
		"WarehouseOptions": []map[string]any{}, "Products": []*productdto.ProductResp{row},
	}))
	_, headers, cells := productP2Table(t, root)
	if len(cells) != len(headers) {
		t.Fatalf("商品表头 %d 列、数据行 %d 列", len(headers), len(cells))
	}
	if productP2Text(cells[2]) != "已上架" || len(peAll(cells[2], func(n *html.Node) bool { return peClass(n, "badge") })) != 1 {
		t.Fatalf("商品状态须显示本地化徽章，实际 %q", productP2Text(cells[2]))
	}
	if productP2Text(cells[len(cells)-4]) != "4.5" || productP2Text(cells[len(cells)-3]) != "12" {
		t.Fatalf("评分平均值与条数须分列，实际 %q / %q", productP2Text(cells[len(cells)-4]), productP2Text(cells[len(cells)-3]))
	}
	row.Rating.HasRating = false
	row.Rating.RatingCount = 0
	root = productP2Render(t, "products", productCatalogData(map[string]any{
		"SelectedProject": "pr1", "Projects": groupDProjects(), "Err": "",
		"WarehouseOptions": []map[string]any{}, "Products": []*productdto.ProductResp{row},
	}))
	_, _, cells = productP2Table(t, root)
	if productP2Text(cells[len(cells)-4]) != "—" || productP2Text(cells[len(cells)-3]) != "0" {
		t.Fatal("无评分与零分须区分，条数仍显示 0")
	}
	root = productP2Render(t, "products", productCatalogData(map[string]any{
		"SelectedProject": "pr1", "Projects": groupDProjects(), "Err": "",
		"WarehouseOptions": []map[string]any{}, "Products": []*productdto.ProductResp{},
	}))
	_, headers, cells = productP2Table(t, root)
	if peAttr(cells[0], "colspan") != "14" || len(headers) != 14 {
		t.Fatalf("空态必须对齐 14 列，表头 %d、colspan %s", len(headers), peAttr(cells[0], "colspan"))
	}
}

func TestProductP2AttributeValueCountIsNumber(t *testing.T) {
	data := taxonomyAttributes(&productdto.AttributeResp{ID: "a1", Name: "颜色", Key: "color", IsVariation: true, ValueCount: 4, Values: []productdto.AttributeValueResp{{Label: "红"}, {Label: "蓝"}, {Label: "绿"}, {Label: "黄"}}})
	data["canAccess"] = func(string, ...string) bool { return true }
	root := productP2Render(t, "product_attributes", data)
	_, _, cells := productP2Table(t, root)
	if got := productP2Text(cells[4]); got != "4" {
		t.Fatalf("属性值列须为纯数值，实际 %q", got)
	}
}

func TestProductP2SEOFieldsHaveCounters(t *testing.T) {
	cases := []struct {
		name     string
		data     map[string]any
		want     int
		counters bool
	}{

		// 编辑页从 P2 起直接维护 SEO 元信息（brief M4-A 2.4）：字段存在，但走 maxlength 而非字数建议计数器。
		{"product_edit", productEditPageData(), 2, false},
		{"product_brands", taxonomyBrands(&productdto.BrandResp{ID: "b1", Name: "山野", Slug: "outdoor", Sort: 1, SEOTitle: "标题", SEODescription: "描述"}), 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := productP2Render(t, tc.name, tc.data)
			fields := peAll(root, func(n *html.Node) bool {
				return (peEl(n, "input") || peEl(n, "textarea")) &&
					(peAttr(n, "name") == "seoTitle" || peAttr(n, "name") == "seoDescription")
			})
			if len(fields) != tc.want {
				t.Fatalf("SEO 字段应有 %d 个，实际 %d", tc.want, len(fields))
			}
			if !tc.counters {
				return
			}
			for _, field := range fields {
				id, limit := peAttr(field, "id"), "60"
				if peAttr(field, "name") == "seoDescription" {
					limit = "155"
					if !peEl(field, "textarea") {
						t.Error("SEO 描述须为多行输入")
					}
				}
				if id == "" || peAttr(field, "data-counter") != limit {
					t.Errorf("%s 缺少字数建议 %s", peAttr(field, "name"), limit)
				}
				outs := peAll(root, func(n *html.Node) bool { return peAttr(n, "data-counter-out") == id })
				if len(outs) != 1 || peAttr(outs[0], "data-counter-template") == "" {
					t.Errorf("%s 缺少对应计数输出", id)
				}
			}
		})
	}
}

func TestProductP2DetailTemplateKeepsActionIDsWithoutDisplayingThem(t *testing.T) {
	data := detailTemplatePageData(true)
	pub := data["Publication"].(*productcontract.DetailPublication)
	pub.Templates = pub.Templates[:1]
	out := assertGroupDPage(t, "product_detail_template", data, "活动版式详情页", "类型默认")
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	text := productP2Text(root)
	if strings.Contains(text, "tpl1") || strings.Contains(text, "默认模板 id") {
		t.Fatal("内部模板 ID 不应出现在可见文字中")
	}
	if len(peAll(root, func(n *html.Node) bool { return peEl(n, "option") && peAttr(n, "value") == "tpl1" })) == 0 {
		t.Fatal("模板下拉须保留操作用 ID")
	}
	if len(peAll(root, func(n *html.Node) bool {
		return peEl(n, "a") && strings.Contains(peAttr(n, "href"), "/admin/products/templates/new")
	})) == 0 {
		t.Fatal("命名模板新建须指向独立页，而不是页面内抽屉")
	}
}

func TestProductSEORequiresSiteWhenSeveralMatch(t *testing.T) {
	data := productCatalogData(map[string]any{"Sites": []map[string]string{
		{"ID": "a", "Name": "甲站", "Code": "A"}, {"ID": "b", "Name": "乙站", "Code": "B"},
	}})
	root := productP2Render(t, "product_seo", data)
	forms := peAll(root, func(n *html.Node) bool { return peEl(n, "form") && peAttr(n, "action") == "/api/product/seo-score" })
	if len(forms) != 1 {
		t.Fatalf("评分表单数量 %d", len(forms))
	}
	for _, a := range forms[0].Attr {
		if a.Key == "data-write-auto" {
			t.Fatal("未选择站点时不得自动评分")
		}
	}
	selectors := peAll(forms[0], func(n *html.Node) bool { return peEl(n, "select") && peAttr(n, "name") == "siteId" })
	if len(selectors) != 1 {
		t.Fatal("缺少站点选择")
	}
	options := peAll(selectors[0], func(n *html.Node) bool { return peEl(n, "option") })
	if len(options) != 3 || peAttr(options[0], "value") != "" || peAttr(options[1], "value") != "a" || peAttr(options[2], "value") != "b" {
		t.Fatalf("选项不匹配 %d", len(options))
	}
}
