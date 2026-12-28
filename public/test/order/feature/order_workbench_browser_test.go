package feature

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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
	installAftersaleViewPort(t, f)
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

func (workbenchBrowserCSRF) Get(*web.Ctx) string         { return "workbench-browser-csrf" }
func (workbenchBrowserCSRF) Save(*web.Ctx, string) error { return nil }

const workbenchAftersaleBrowserFlow = `
import sys
from urllib.parse import urlsplit, parse_qs
from playwright.sync_api import sync_playwright, expect

url, order_no, attachment = sys.argv[1:]
with sync_playwright() as pw:
    browser = pw.chromium.launch()
    for width in (1440, 768, 375):
        page = browser.new_page(viewport={"width": width, "height": 860}, has_touch=(width == 375))
        requests = []
        page.on("request", lambda request: requests.append(request))
        assert page.goto(url).ok
        open_drawer = page.locator('button[data-drawer-src^="/admin/returns/new"]').first
        expect(open_drawer).to_have_count(1)
        if width == 375:
            open_drawer.tap()
        else:
            open_drawer.click()
        drawer = page.locator('#admin-drawer-body')
        search = drawer.get_by_role('searchbox')
        initial = page.url
        assert parse_qs(urlsplit(initial).query)['drawer-url'] == [open_drawer.get_attribute('data-drawer-src')]
        search.fill(order_no)
        result = drawer.locator('#as-lookup-results button').first
        expect(result).to_contain_text(order_no)
        expect(search).to_be_focused()
        result.focus()
        result.press('Enter')
        expect(drawer.locator('h2')).to_contain_text(order_no)
        expect(drawer.locator('input[name="adjustDay"]')).to_be_visible()
        assert page.url == initial
        loads = [req for req in requests if urlsplit(req.url).path == '/admin/returns/new'
                 and 'q' not in parse_qs(urlsplit(req.url).query)]
        assert len(loads) == 2, len(loads)
        assert all(req.method == 'GET' and 'hx-request' not in req.headers and 'x-csrf-token' not in req.headers for req in loads)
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
        posts = [req for req in requests if req.method == 'POST' and req.url.endswith('/admin/returns/create')]
        assert len(posts) == 2, len(posts)
        assert all('hx-request' not in req.headers and 'x-csrf-token' in req.headers for req in posts)
        expect(page.get_by_role('row').filter(has_text=order_no)).to_have_count(1)
        page.close()
    browser.close()
`

func installAftersaleViewPort(t *testing.T, f *orderFixture) {
	t.Helper()
	// x-drawer-trigger 同时需要真实路由权限和已启用的资源，缺一时应隐藏入口。
	var resources []struct{ APIPath, APIMethod, Title, TitleKey, Icon string }
	if err := f.db.Table("sys_resource").Select("api_path,api_method,title,title_key,icon").
		Where("status = 1 AND api_path LIKE ?", "/admin/returns/%").Find(&resources).Error; err != nil {
		t.Fatal(err)
	}
	pageview.SetAdminPort(pageview.AdminPort{
		CSRFToken: workbenchBrowserCSRF{}.Get,
		CanAccess: func(c *web.Ctx, path, method string) bool {
			ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
			return err == nil && ok
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			for _, r := range resources {
				if r.APIPath == path && r.APIMethod == method {
					return &pageview.Resource{Title: r.Title, TitleKey: r.TitleKey, Icon: r.Icon}
				}
			}
			return nil
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
}
