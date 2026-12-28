package feature

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestTaxAndCouponBatchAdminBrowser(t *testing.T) {
	if os.Getenv("GOWP_ORDER_BROWSER") != "1" {
		t.Skip("设置GOWP_ORDER_BROWSER=1运行隔离PG与Chromium验收")
	}
	f := newOrderFixture(t)
	f.addCoupon(t, &orderdto.CouponSaveReq{Code: "BATCH-TEMPLATE", Name: "浏览器区域券模板", DiscountType: "fixed", DiscountValue: 101, CouponEligibility: orderdto.CouponEligibility{Countries: []string{"CN"}, Provinces: []string{"CN:广东"}}})
	server := couponBrowserServer(t, f)
	dir := os.Getenv("GOWP_COMMERCE_SCREENSHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c", taxCouponBrowserFlow, server.URL, f.projectID, filepath.Join(dir, "commerce-tax-rules.png"), filepath.Join(dir, "commerce-coupon-batch.png"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("税区与批量券Chrome失败:%v\n%s", err, out)
	}
	rules, err := f.orders.TaxRules(t.Context(), &orderdto.TaxScopeReq{ProjectID: f.projectID})
	if err != nil || len(rules.Rules) != 1 || rules.Rules[0].Name != "浏览器已改税" || rules.Rules[0].Rate != "7.125" || !rules.Rules[0].PricesIncludeTax {
		t.Fatalf("税UI保存/回读不一致:%+v %v", rules, err)
	}
	batches, err := f.orders.ListCouponBatches(t.Context(), &orderdto.CouponBatchQueryReq{ProjectID: f.projectID})
	if err != nil || len(batches.Batches) != 1 || batches.Batches[0].Count != 2 {
		t.Fatalf("券UI批次落库不符:%+v %v", batches, err)
	}
	detail, err := f.orders.GetCouponBatch(t.Context(), &orderdto.CouponBatchQueryReq{ProjectID: f.projectID, ID: batches.Batches[0].ID})
	if err != nil || len(detail.Items) != 2 {
		t.Fatalf("批次明细不符:%+v %v", detail, err)
	}
}

const taxCouponBrowserFlow = `
import sys
from playwright.sync_api import sync_playwright, expect
base, project, tax_png, coupons_png=sys.argv[1:]
with sync_playwright() as pw:
    browser=pw.chromium.launch()
    page=browser.new_page(viewport={"width":1440,"height":1000})
    failures=[]
    page.on('pageerror', lambda e: failures.append(str(e)))
    assert page.goto(base+'/admin/order-taxes?projectId='+project).ok
    form=page.locator('form[action="/admin/order-taxes/save"]').first
    form.locator('[name="name"]').fill('浏览器省份税')
    form.locator('[name="country"]').fill('CN')
    form.locator('[name="province"]').fill('广东')
    form.locator('[name="rate"]').fill('7.125')
    form.locator('[name="pricesIncludeTax"]').check()
    form.locator('[name="taxShipping"]').check()
    with page.expect_response(lambda r: r.url.endswith('/admin/order-taxes/save') and r.request.method=='POST') as saved:
        form.locator('button[type="submit"]').click()
    assert saved.value.status==200, saved.value.status
    expect(page.get_by_role('row').filter(has_text='浏览器省份税')).to_have_count(1)
    row=page.get_by_role('row').filter(has_text='浏览器省份税')
    expect(page.locator('form[action="/admin/order-taxes/save"]')).to_have_count(1)
    row.locator('[data-drawer-src*="/admin/order-taxes/edit"]').click(timeout=10000)
    edit=page.locator('#tax-edit')
    expect(edit.locator('[name="name"]')).to_have_value('浏览器省份税')
    expect(edit.locator('[name="rate"]')).to_have_value('7.125')
    expect(edit.locator('[name="pricesIncludeTax"]')).to_be_checked()
    edit.locator('[name="name"]').fill('浏览器已改税')
    with page.expect_response(lambda r: r.url.endswith('/admin/order-taxes/save') and r.request.method=='POST') as saved:
        edit.locator('button[type="submit"]').first.click(timeout=5000)
    assert saved.value.status==200, saved.value.status
    expect(page.get_by_role('row').filter(has_text='浏览器已改税')).to_have_count(1)
    page.screenshot(path=tax_png,full_page=True)
    assert page.goto(base+'/admin/coupons/batches?projectId='+project).ok
    form=page.locator('#coupon-batch-form')
    form.locator('[name="count"]').fill('2')
    form.locator('[name="prefix"]').fill('BROWSER-')
    form.locator('[name="recipientEmails"]').fill('first@example.invalid\nsecond@example.invalid')
    with page.expect_response(lambda r: r.url.endswith('/admin/coupons/batches/create') and r.request.method=='POST') as created:
        form.locator('button[type="submit"]').first.click()
    assert created.value.status==200, str(created.value.status)+' '+created.value.text()
    result=page.locator('#coupon-batch-result')
    expect(result.locator('tbody tr')).to_have_count(2)
    expect(result).to_contain_text('first@example.invalid')
    with page.expect_download() as download:
        result.locator('a[href*="/export"]').click()
    path=download.value.path()
    assert open(path).read().count('BROWSER-')==2
    page.screenshot(path=coupons_png,full_page=True)
    assert not failures, failures
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
    browser.close()
`

func TestTaxCouponBatchEmptyAdminPages(t *testing.T) {
	f := newOrderFixture(t)
	user := int64(1)
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(c *web.Ctx, path, method string) bool {
		ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
		return err == nil && ok
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine := workbenchEngine(t, f, &user)
	for _, path := range []string{"/admin/order-taxes", "/admin/coupons/batches"} {
		workbenchGet(t, engine, path+"?projectId="+f.projectID, 200)
	}
}

func couponBrowserServer(t *testing.T, f *orderFixture) *httptest.Server {
	t.Helper()
	var resourceRows []struct{ APIPath, APIMethod, Title, TitleKey, Icon string }
	if err := f.db.Table("sys_resource").Select("api_path,api_method,title,title_key,icon").Find(&resourceRows).Error; err != nil {
		t.Fatal(err)
	}
	user := int64(1)
	engine := workbenchEngine(t, f, &user, builtin.CSRFMiddlewareWith(workbenchBrowserCSRF{}))
	pageview.SetAdminPort(pageview.AdminPort{CSRFToken: workbenchBrowserCSRF{}.Get, CanAccess: func(c *web.Ctx, path, method string) bool {
		// 与正式视图一致，抽屉共享已有读写策略，不能按 GET 地址直查 Casbin。
		if route, found := engine.LookupRoute(method, path); found {
			if raw := route.Meta(mw.AdditionalAuthzKey); raw != nil {
				targets, ok := raw.(*[]mw.AuthzTarget)
				if !ok || targets == nil {
					return false
				}
				for _, guard := range *targets {
					if ok, err := mw.EnforceForUser(mw.GetUserID(c), guard.Obj, guard.Act); err != nil || !ok {
						return false
					}
				}
			}
			if guard, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); ok && guard.Obj != "" {
				path, method = guard.Obj, guard.Act
			}
		}
		ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
		return err == nil && ok
	}, Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
		if route, found := engine.LookupRoute(method, path); found && route.Meta(mw.AdditionalAuthzKey) != nil {
			target, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget)
			if !ok {
				return nil
			}
			path, method = target.Obj, target.Act
		}
		for _, r := range resourceRows {
			if r.APIPath == path && r.APIMethod == method {
				return &pageview.Resource{Title: r.Title, TitleKey: r.TitleKey, Icon: r.Icon}
			}
		}
		return nil
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	engine.StaticFS("/static", assets)
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	return server
}
