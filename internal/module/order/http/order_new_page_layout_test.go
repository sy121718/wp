package orderhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// orderNewRender 渲染真实的代客建单页（单工程、无候选目录），返回 HTML。
func orderNewRender(t *testing.T, query string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	renderer := &orderPaginationRender{delegate: templates.NewJetHTMLRender("../../../templates", true)}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(renderer)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.Page().GET("/admin/orders/new", NewHandle(nil, OrderPagePorts{Projects: orderPaginationProjects{}}).OrderCreatePage)
	if err := r.Group("/admin/orders/new").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders/new"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if renderer.name != "admin/order/order_new.html" {
		t.Fatalf("template = %q", renderer.name)
	}
	return rec.Body.String()
}

// 建单页的双栏、动态明细行、元运费与账单折叠都是本批的可感知改动，
// 逐条断言，避免下次改版把它们各自退回旧形状（整页 GET 选品 / 分单位运费 / 常态展开账单块）。
func TestOrderCreatePageTwoColumnWithDynamicLines(t *testing.T) {
	body := orderNewRender(t, "?project=p-1")

	// 建单的目录、主栏和提交卡共用同一张表单。
	for _, want := range []string{
		`class="work-area work-wide"`, `data-work-main`, `id="order-new-form"`,
		`class="work-nav"`, `class="work-body stack"`, `class="work-side stack"`,
		`class="work-actions card card-body"`, `data-work-save=`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}

	for _, id := range []string{"customer", "items", "ship", "bill", "amount", "payment", "account", "submit"} {
		if !strings.Contains(body, `href="#ord-sec-`+id+`"`) || !strings.Contains(body, `id="ord-sec-`+id+`"`) {
			t.Fatalf("建单目录无法跳转到 %s", id)
		}
	}
	if strings.Index(body, `id="ord-sec-submit"`) > strings.Index(body, `id="ord-sec-amount"`) {
		t.Fatal("建单提交卡应位于右栏金额区之前")
	}

	// 明细行：数据行容器 + 克隆模板 + 增行/删行按钮（不再有 GET 检索表单与 rowAdd 链接）。
	for _, want := range []string{
		"data-order-lines",
		"data-order-line-template",
		"data-order-line-add",
		"data-order-line-remove",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(body, `action="/admin/orders/new" class="filter-fields"`) {
		t.Fatal("选品仍在用整页 GET 检索表单")
	}
	if strings.Contains(body, "rows=") && strings.Contains(body, "添加明细行</a>") {
		t.Fatal("增行仍是链接整页重载")
	}

	// 运费按「元」：标签与提示都要说清单位，输入框不再是 number 分。
	if !strings.Contains(body, "运费（元）") {
		t.Fatal("运费标签未改为元")
	}
	if !strings.Contains(body, `name="shippingTotal"`) || !strings.Contains(body, `inputmode="decimal"`) {
		t.Fatal("运费输入框未按十进制元填写")
	}

	// 账单地址：默认同收货（勾选）+ 折叠块按 sameBilling 求值。
	if !strings.Contains(body, `name="sameBilling"`) {
		t.Fatal("sameBilling 缺失")
	}
	if !strings.Contains(body, `data-show-if-field="sameBilling" data-show-if-value=""`) {
		t.Fatal("账单地址块未声明条件显示")
	}
	if !strings.Contains(body, `data-show-if-field="sameBilling" data-show-if-value="" hidden`) {
		t.Fatal("账单地址块默认未折叠")
	}
}

// 幂等键必须逐字带进表单，否则失败后重放会落两单。
func TestOrderCreatePageKeepsRequestID(t *testing.T) {
	body := orderNewRender(t, "?project=p-1")
	if !strings.Contains(body, `name="requestId"`) {
		t.Fatal("requestId 未随表单提交")
	}
}
