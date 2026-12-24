package templates

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

var productEditProtocolFields = []string{

	"projectId", "id",
	"name", "subtitle", "slug", "sku", "status", "defaultPrice", "unit", "weight",

	"images", "imageAlts",
	"attributeIds", "categoryIds", "primaryCategoryId", "brandId", "tagIds",
}

func productEditPageData() map[string]any {
	return productCatalogData(map[string]any{
		"SelectedProject": "pr1", "Err": "", "Done": "",
		"canAccess": func(string, ...string) bool { return true },
		"Projects":  groupDProjects(),
		"ProductID": "p1", "HasProduct": true, "Product": groupDProductRow(),
		"BackURL":          "/admin/products?project=pr1",
		"WarehouseOptions": []map[string]any{{"ID": "w1", "Name": "苏州仓", "Code": "SZ", "IsDefault": true}},
		"AttributeChecks":  []map[string]any{{"ID": "a1", "Label": "颜色（color）", "IsVariation": true, "Checked": true}},
		"ImagesInput":      "https://cdn.example.com/1.jpg",
		"ImageAltsInput":   "图一",
		"WeightInput":      "0.5", "DefaultPriceInput": "10.00",

		"TplPanel": map[string]any{
			"Available": true, "Bound": map[string]any{"InstanceID": "inst1", "TemplateID": "tpl1", "Status": "published", "RenderMode": "document", "SourceTemplateVersionID": "v1"}, "CurrentTemplateVersionID": "v2",
			"HasAffectedTemplateCount": true, "AffectedTemplateCount": 3,
			"Snapshots": []map[string]any{{"ID": "s1", "CreatedAt": time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)}},
		},
	})
}

func productEditRender(t *testing.T) (*html.Node, string) {
	t.Helper()
	out, err := render(t, groupDSet(t), "admin/product/product_edit", productEditPageData(), groupDRenderScope())
	if err != nil {
		t.Fatalf("商品编辑页渲染失败: %v", err)
	}
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("商品编辑页输出无法解析为 HTML: %v", err)
	}
	return root, out
}

func productEditStack(t *testing.T, root *html.Node) *html.Node {
	t.Helper()
	stacks := peAll(root, func(n *html.Node) bool {
		if !peClass(n, "stack") {
			return false
		}
		return len(peAll(n, func(m *html.Node) bool {
			return peEl(m, "header") && peClass(m, "page-head")
		})) == 1
	})
	if len(stacks) != 1 {
		t.Fatalf("应能唯一定位到本页的 .stack 根容器，实际 %d 个", len(stacks))
	}
	return stacks[0]
}

func productEditFormByWriteAPI(root *html.Node, api string) []*html.Node {
	return peAll(root, func(n *html.Node) bool {
		return peEl(n, "form") && peAttr(n, "method") == "post" && peAttr(n, "action") == api
	})
}

func TestProductEditListCardTitlesUseCardTitle(t *testing.T) {
	root, _ := productEditRender(t)
	stack := productEditStack(t, root)

	toolbars := peAll(stack, func(n *html.Node) bool {
		return peEl(n, "div") && peClass(n, "list-toolbar")
	})
	if len(toolbars) != 1 {
		t.Fatalf("变体应有一个 .list-toolbar，实际 %d 个", len(toolbars))
	}
	wantTitles := []string{"属性与变体"}
	for i, tb := range toolbars {
		var titles []*html.Node
		for _, kid := range peKids(tb) {
			if peClass(kid, "card-title") {
				titles = append(titles, kid)
			}
		}
		if len(titles) != 1 {
			t.Fatalf("第 %d 个列表卡标题行应有且只有一个直接子 .card-title，实际 %d 个", i+1, len(titles))
		}
		got := strings.TrimSpace(peText(titles[0]))
		if got != wantTitles[i] {
			t.Fatalf("第 %d 个列表卡标题应为 %q，实际 %q", i+1, wantTitles[i], got)
		}
		if strongs := peAll(tb, func(n *html.Node) bool { return peEl(n, "strong") }); len(strongs) != 0 {
			t.Fatalf("列表卡标题行不该再用裸 <strong>（.card-title 才是列表卡标题的形态），实际 %d 个", len(strongs))
		}

		if btns := peAll(tb, func(n *html.Node) bool { return peEl(n, "button") }); len(btns) == 0 {
			t.Fatalf("第 %d 个列表卡标题行丢了动作按钮", i+1)
		}
	}
}

func TestProductEditSaveButtonLivesInFormActions(t *testing.T) {
	root, _ := productEditRender(t)
	stack := productEditStack(t, root)

	form := productEditFormByWriteAPI(root, "/api/product/update")[0]

	btns := peAll(stack, func(n *html.Node) bool {
		return peEl(n, "button") && peAttr(n, "form") == "product-edit-main"
	})
	if len(btns) != 1 {
		t.Fatalf("保存按钮应恰好一个，实际 %d 个", len(btns))
	}
	btn := btns[0]
	if got := strings.ToLower(peAttr(btn, "type")); got != "submit" {
		t.Fatalf("保存按钮 type 应为 submit，实际 %q", got)
	}
	if peUp(btn, func(n *html.Node) bool { return n == form }) == nil {
		t.Fatal("保存按钮应在自己的表单内（底部操作条）")
	}
	if peUp(btn, func(n *html.Node) bool { return peClass(n, "form-actions") }) == nil {
		t.Fatal("保存按钮应在 .form-actions 操作条里")
	}
	if got := len(peAll(form, func(n *html.Node) bool {
		return peEl(n, "button") && strings.EqualFold(peAttr(n, "type"), "submit")
	})); got != 1 {
		t.Fatalf("主表单里应只有保存这一个 submit 按钮，实际 %d 个", got)
	}
	head := peUp(btn, func(n *html.Node) bool { return peEl(n, "header") && peClass(n, "page-head") })
	if head != nil {
		t.Fatal("保存按钮不该再放页头")
	}
}

func TestProductEditEveryContentCardHasTitle(t *testing.T) {
	root, _ := productEditRender(t)
	stack := productEditStack(t, root)

	titles := peAll(stack, func(n *html.Node) bool { return peClass(n, "card-title") })
	if len(titles) < 5 {
		t.Fatalf("编辑页至少应有 5 个非空 .card-title（基本信息 / 媒体 / 属性引用 / 分类与品牌 / 标签），实际 %d 个", len(titles))
	}
	seen := map[string]bool{}
	for i, title := range titles {
		text := strings.TrimSpace(peText(title))
		if text == "" {
			t.Fatalf("第 %d 个 .card-title 是空的", i+1)
		}
		if seen[text] {
			t.Fatalf(".card-title %q 重复出现", text)
		}
		seen[text] = true
	}

	var cards []*html.Node
	var collectCards func(n *html.Node)
	collectCards = func(n *html.Node) {
		for _, kid := range peKids(n) {
			if peClass(kid, "card") {
				cards = append(cards, kid)
				continue
			}
			collectCards(kid)
		}
	}
	collectCards(stack)
	for i, card := range cards {
		if len(peAll(card, func(n *html.Node) bool { return peClass(n, "card-title") })) == 0 {
			t.Fatalf("第 %d 张内容卡没有标题", i+1)
		}
	}
}

func peIsFormControl(n *html.Node) bool {
	return peEl(n, "input") || peEl(n, "select") || peEl(n, "textarea")
}

func peEl(n *html.Node, tag string) bool {
	return n.Type == html.ElementNode && n.Data == tag
}

func peHasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func peAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func peClass(n *html.Node, cls string) bool {
	for _, c := range strings.Fields(peAttr(n, "class")) {
		if c == cls {
			return true
		}
	}
	return false
}

func peKids(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			out = append(out, c)
		}
	}
	return out
}

func peAll(root *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if pred(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func peUp(n *html.Node, pred func(*html.Node) bool) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if pred(p) {
			return p
		}
	}
	return nil
}

func peText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
