package templates

import (
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"golang.org/x/net/html"
	"net/url"
	"strings"
	"testing"
	"time"
)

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
		if !peClass(n, "work-area") {
			return false
		}
		return len(peAll(n, func(m *html.Node) bool {
			return peEl(m, "header") && peClass(m, "page-head")
		})) == 1
	})
	if len(stacks) != 1 {
		t.Fatalf("应能唯一定位到本页的 .work-area 根容器，实际 %d 个", len(stacks))
	}
	return stacks[0]
}

func formsByPostAction(root *html.Node, api string) []*html.Node {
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

	form := formsByPostAction(root, "/api/product/update")[0]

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
	if peUp(btn, func(n *html.Node) bool { return peClass(n, "work-actions") }) == nil ||
		peUp(btn, func(n *html.Node) bool { return peEl(n, "aside") }) == nil ||
		peAttr(form, "id") != peAttr(btn, "form") {
		t.Fatal("商品资料保存按钮应在右侧操作卡内，并仅关联商品资料表单")
	}
	if peUp(btn, func(n *html.Node) bool { return peClass(n, "form-actions") }) == nil {
		t.Fatal("保存按钮应在 .form-actions 操作条里")
	}
	if got := len(peAll(form, func(n *html.Node) bool {
		owner := peAttr(n, "form")
		return peEl(n, "button") && strings.EqualFold(peAttr(n, "type"), "submit") &&
			(owner == "" || owner == peAttr(form, "id"))
	})); got != 0 {
		t.Fatalf("主表单内不应再有重复保存入口，实际 %d 个", got)
	}
	head := peUp(btn, func(n *html.Node) bool { return peEl(n, "header") && peClass(n, "page-head") })
	if head != nil {
		t.Fatal("保存按钮不该再放页头")
	}
}

func TestProductEditCanvasActions(t *testing.T) {
	for _, scenario := range []string{"rich", "visual", "read", "locked", "no-block", "no-rebuild", "unpublished"} {
		t.Run(scenario, func(t *testing.T) {
			data := productCatalogData(nil)
			p := groupDProductRow()
			if scenario == "visual" || scenario == "locked" {
				p.DescriptionMode, p.DescriptionBlockID = "visual", "desc1"
			}
			data["Product"] = p
			data["L10n"] = l10nEditorFacts(scenario == "locked")
			data["canAccess"] = func(path string, methods ...string) bool {
				return !(scenario == "no-block" && path == "/api/block/create" || scenario == "no-rebuild" && path == "/api/presentation/rebuild")
			}
			canvas := productservice.ProductCanvas{SiteID: "s1", InstanceID: "inst1", TemplateID: "tpl1", Sites: []projectcontract.SiteResp{
				{ID: "s1", Name: "主站", Code: "main"}, {ID: "s2", Name: "分站", Code: "second"},
			}}
			if scenario == "unpublished" {
				canvas.InstanceID, canvas.TemplateID = "", ""
			}
			data["Canvas"] = canvas
			page := "product_edit"
			if scenario == "read" {
				page = "product_detail"
			}
			out, err := render(t, groupDSet(t), "admin/product/"+page, data, groupDRenderScope())
			if err != nil {
				t.Fatal(err)
			}
			root, err := html.Parse(strings.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"visual", "rich"} {
				want := mode == "visual" && (scenario == "rich" || scenario == "no-rebuild" || scenario == "unpublished") || mode == "rich" && scenario == "visual"
				forms := formsByPostAction(root, "/admin/products/"+mode+"-description")
				if (len(forms) == 1) != want || len(forms) > 1 {
					t.Fatalf("切换 %s 的表单数 %d", mode, len(forms))
				}
				if !want {
					continue
				}
				if mode == "visual" {
					selected := peAll(forms[0], func(n *html.Node) bool {
						return peEl(n, "input") && peAttr(n, "name") == "siteId" && peAttr(n, "value") == "s1"
					})
					if len(selected) != 1 {
						t.Fatal("打开描述画布必须保留所选站点")
					}
				}
				buttons := peAll(root, func(n *html.Node) bool { return peEl(n, "button") && peAttr(n, "form") == peAttr(forms[0], "id") })
				if peAttr(forms[0], "data-save-before") != "product-edit-main" || len(buttons) != 1 || peUp(forms[0], func(n *html.Node) bool { return peEl(n, "form") }) != nil {
					t.Fatalf("%s 模式切换必须使用独立表单并先保存商品", mode)
				}
			}
			if strings.Contains(out, `data-save-before=""`) || (scenario == "locked" || scenario == "read") && strings.Contains(out, "data-save-before=") {
				t.Fatal("只读、翻译锁定或未指定主表时不能挂载先保存动作")
			}
			if scenario == "visual" {
				links := peAll(root, func(n *html.Node) bool { return peEl(n, "a") && strings.Contains(peAttr(n, "href"), "block=desc1") })
				if len(links) != 1 {
					t.Fatal("画布模式应直接打开关联区块")
				}
				canvasURL, err := url.Parse(peAttr(links[0], "href"))
				if err != nil {
					t.Fatal(err)
				}
				back, err := url.Parse(canvasURL.Query().Get("returnUrl"))
				if err != nil || back.Query().Get("siteId") != "s1" || back.Fragment != "pd-desc" {
					t.Fatalf("描述画布返回链接未定位到同站商品描述 %v %v", back, err)
				}
			}
			if scenario == "visual" && strings.Contains(out, `name="descriptionHtml"`) {
				t.Fatal("画布模式应保留原文并直接编辑原画布")
			}
			links := peAll(root, func(n *html.Node) bool { return peEl(n, "a") && strings.Contains(peAttr(n, "href"), "instance=inst1") })
			wantLink := scenario != "locked" && scenario != "no-rebuild" && scenario != "unpublished"
			if len(links) > 1 || (len(links) == 1) != wantLink {
				t.Fatalf("整页画布链接数 %d", len(links))
			}
			if !wantLink {
				return
			}
			u, err := url.Parse(peAttr(links[0], "href"))
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if u.Path != "/workbench" || q.Get("entityId") != p.ID || q.Get("projectId") != p.ProjectID || q.Get("siteId") != "s1" || !strings.Contains(q.Get("returnUrl"), "#pd-layout") || scenario != "read" && peAttr(links[0], "data-save-before") != "product-edit-main" {
				t.Fatalf("整页入口缺少工程、站点或返回地址 %v", u)
			}
		})
	}
}

func TestProductEditKeepsVariantAndProductSavesSeparate(t *testing.T) {
	root, _ := productEditRender(t)
	for _, tc := range []struct {
		path, id, field string
	}{
		{"/api/product/update", "product-edit-main", "attributeIds"},
		{"/api/product/variant/save", "product-variants-form", ""},
	} {
		forms := formsByPostAction(root, tc.path)
		if len(forms) != 1 || peAttr(forms[0], "id") != tc.id || peAttr(forms[0], "data-work-save") == "" {
			t.Fatalf("%s 应有自己的保存范围与快捷键", tc.path)
		}
		inputs := peAll(forms[0], func(n *html.Node) bool {
			if !peEl(n, "input") {
				return false
			}
			if tc.field != "" {
				return peAttr(n, "name") == tc.field
			}
			return peAttr(n, "value") == "SZ_TEE_001" && peAttr(n, "name") == ""
		})
		if len(inputs) != 1 {
			t.Fatalf("%s 的属性组或变体 SKU 归属不正确", tc.path)
		}
		buttons := peAll(root, func(n *html.Node) bool {
			return peEl(n, "button") && peAttr(n, "form") == tc.id && peAttr(n, "type") == "submit"
		})
		if len(buttons) != 1 {
			t.Fatalf("%s 应仅有一个保存按钮", tc.path)
		}
	}
}

func TestProductEditLocalizedModeCannotSubmitMainFormFromSidebar(t *testing.T) {
	data := productEditPageData()
	locale := l10nEditorFacts(true)
	locale.EntityType, locale.EntityID = "product", "p1"
	data["L10n"] = locale
	out, err := render(t, groupDSet(t), "admin/product/product_edit", data, groupDRenderScope())
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(out, `id="product-edit-main"`)
	if start < 0 || !strings.Contains(out[start:indexOfOr(out, ">", start)+1], "inert") {
		t.Fatal("译文模式必须锁定商品资料表单")
	}
	if !strings.Contains(out, `id="l10n-slots"`) || !strings.Contains(out, "Summer picks") ||
		strings.Contains(out, `form="product-edit-main"`) {
		t.Fatal("译文模式保留翻译槽位，不应使用外置按钮提交已锁定的商品资料")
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
