package viewtest

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/pipeline"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/view"
)

func TestSharedCheckboxHosts(t *testing.T) {
	t.Run("库存新建抽屉", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, engine := gin.CreateTestContext(rec)
		engine.HTMLRender = templates.NewJetHTMLRender("", false)
		c.Request = httptest.NewRequest(http.MethodGet, "/admin/inventory/skus", nil)
		c.Set(view.ButtonsKey, map[string]bool{"inventory.stock_create": true})
		view.AttachScope(c)
		view.RenderPage(c, inventoryhttp.InventoryStockSKUsPageTemplate, &inventorydto.StockSKUListPageResp{})
		if rec.Code != http.StatusOK || len(c.Errors) != 0 {
			t.Fatalf("库存页面渲染失败：%d %v", rec.Code, c.Errors)
		}
		assertCheckboxDOM(t, rec.Body.String(), "trackQuantity", "按数量跟踪（不勾 = 无限库存）", "/admin/inventory/stock/create", true)
	})
	t.Run("静态账号组件", func(t *testing.T) {
		pipeline.RegisterBusinessViews()
		set, err := templates.NewEmbeddedComponentSet()
		if err != nil {
			t.Fatal(err)
		}
		page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"account","type":"core.userForms","props":{"mode":"login"}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		opts := append(pipeline.ClientAssetOptions(), builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish))
		compiled, err := builder.Compile(page, opts...)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := builder.RenderDocument(compiled)
		if err != nil {
			t.Fatal(err)
		}
		assertCheckboxDOM(t, doc, "remember", "记住我（7 天）", "/api/site/user/ui/login", false)
		for name, label := range map[string]string{"emailNotify": "接收邮件通知", "smsNotify": "接收短信通知", "showOnline": "公开我的在线状态"} {
			assertCheckboxDOM(t, doc, name, label, "/api/site/user/ui/account/preference", false)
		}
	})
}

// assertCheckboxDOM 同名隐藏域也计入重复项；未勾选时必须能原生省略整个字段。
func assertCheckboxDOM(t *testing.T, markup, name, label, action string, stock bool) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	has := func(n *html.Node, key, value string) bool {
		return slices.Contains(n.Attr, html.Attribute{Key: key, Val: value})
	}
	present := func(n *html.Node, key string) bool {
		return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
	}
	count := 0
	for n := range doc.Descendants() {
		if n.DataAtom != atom.Input || !has(n, "name", name) {
			continue
		}
		count++
		if !has(n, "type", "checkbox") || !has(n, "value", "1") || present(n, "checked") != stock || present(n, "disabled") {
			t.Errorf("%s 的提交值或默认勾选态错误：%v", name, n.Attr)
		}
		caption := n.Parent
		class := "sky-user-check"
		if stock {
			class = "var-value"
		}
		if caption.DataAtom != atom.Label || present(caption, "for") || !has(caption, "class", class) || caption.LastChild.Type != html.TextNode || strings.TrimSpace(caption.LastChild.Data) != label {
			t.Errorf("%s 的包裹标签或文案错误：%v", name, caption)
		}
		var owner, protected, drawer bool
		for parent := range n.Ancestors() {
			switch parent.DataAtom {
			case atom.Form:
				for _, attr := range parent.Attr {
					if attr.Key == "action" {
						path, _, _ := strings.Cut(attr.Val, "?")
						owner = path == action && has(parent, "method", "post")
					}
				}
			case atom.Fieldset:
				protected = present(parent, "disabled") && present(parent, "data-user-fields")
			case atom.Template:
				drawer = has(parent, "id", "tpl-stock-sku-create")
			}
		}
		if !owner || drawer != stock || protected == stock || present(n, "form") {
			t.Errorf("%s 脱离了提交宿主或禁用边界：owner=%t drawer=%t protected=%t", name, owner, drawer, protected)
		}
	}
	if count != 1 {
		t.Errorf("%s 应只对应一个具名输入，实际 %d", name, count)
	}
}
