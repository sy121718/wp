package feature

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
)

// TestWorkbenchAftersaleBrowser 验证实库订单可以在抽屉里搜索、选中并发起售后。
func TestWorkbenchAftersaleBrowser(t *testing.T) {
	if os.Getenv("GOWP_ORDER_BROWSER") != "1" {
		t.Skip("设置 GOWP_ORDER_BROWSER=1，使用本机 Chromium 运行")
	}
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "浏览器售后商品", 50, 10)
	order := f.workbenchOrder(t, variant, true)
	f.finishWorkbenchOrder(t, order.ID)
	user := int64(1)
	pageview.SetAdminPort(pageview.AdminPort{CSRFToken: workbenchBrowserCSRF{}.Get})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine := workbenchEngine(t, f, &user, builtin.CSRFMiddlewareWith(workbenchBrowserCSRF{}))
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	engine.StaticFS("/static", assets)
	server := httptest.NewServer(engine)
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c", workbenchAftersaleBrowserFlow,
		server.URL+"/admin/returns?project="+f.projectID, order.OrderNo, strconv.FormatInt(stableAttachmentID(t, f), 10))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("售后抽屉浏览器验收失败：%v\n%s", err, out)
	}
	entries, err := f.orderModel.SumPostAdjustmentsByKind(t.Context(), f.projectID, order.ID)
	if err != nil || entries["refund"] != 200 {
		t.Fatalf("浏览器提交未记账：%+v %v", entries, err)
	}
}

type workbenchBrowserCSRF struct{}

func (workbenchBrowserCSRF) Get(*gin.Context) string         { return "workbench-browser-csrf" }
func (workbenchBrowserCSRF) Save(*gin.Context, string) error { return nil }

const workbenchAftersaleBrowserFlow = `
import sys
from playwright.sync_api import sync_playwright, expect

url, order_no, attachment = sys.argv[1:]
with sync_playwright() as pw:
    browser = pw.chromium.launch()
    for width in (1440, 768, 375):
        page = browser.new_page(viewport={"width": width, "height": 860}, has_touch=(width == 375))
        page.goto(url)
        open_drawer = page.locator('button[hx-get^="/admin/returns/new"]').first
        if width == 375:
            open_drawer.tap()
        else:
            open_drawer.click()
        drawer = page.locator('#admin-drawer-body')
        search = drawer.get_by_role('searchbox')
        search.fill(order_no)
        result = drawer.locator('#as-lookup-results button').first
        expect(result).to_contain_text(order_no)
        expect(search).to_be_focused()
        result.focus()
        result.press('Enter')
        expect(drawer.locator('h2')).to_contain_text(order_no)
        expect(drawer.locator('input[name="adjustDay"]')).to_be_visible()
        assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), width
        if width != 1440:
            page.close()
            continue
        drawer.locator('#as-type').select_option('refund_only')
        drawer.locator('#as-refund').fill('200')
        drawer.locator('#as-reason').fill('浏览器退差价')
        submit = drawer.locator('button[type="submit"]')
        submit.click()
        expect(drawer.locator('[data-write-status]')).to_be_visible()
        expect(drawer.locator('#as-reason')).to_have_value('浏览器退差价')
        drawer.locator('[data-attach-values]').evaluate('''(node, id) => {
            const input = document.createElement('input');
            input.type = 'hidden'; input.name = 'attachmentIds'; input.value = id;
            node.append(input);
        }''', attachment)
        with page.expect_response(lambda r: r.request.method == 'POST' and r.url.endswith('/admin/returns/create')) as saved:
            submit.click()
        assert saved.value.ok, saved.value.status
        expect(drawer).not_to_be_visible()
        expect(page.get_by_role('row').filter(has_text=order_no)).to_have_count(1)
        page.close()
    browser.close()
`
