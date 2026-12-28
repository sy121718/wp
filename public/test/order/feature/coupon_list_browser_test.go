package feature

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
)

func TestCouponListBatchBrowser(t *testing.T) {
	if os.Getenv("GOWP_ORDER_BROWSER") != "1" {
		t.Skip("设置 GOWP_ORDER_BROWSER=1 运行隔离 PG 与 Chromium 验收")
	}
	f := newOrderFixture(t)
	for _, code := range []string{"ONE-COUPON", "TWO-COUPON", "KEEP-COUPON"} {
		f.addCoupon(t, &orderdto.CouponSaveReq{Code: code, Name: code, DiscountType: "fixed", DiscountValue: 1085, Status: 1})
	}
	count := couponTotal(t, f)
	server := couponBrowserServer(t, f)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c", couponListBrowserFlow, server.URL, f.projectID)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("优惠码批量浏览器验收失败 %v\n%s", err, out)
	}
	if got := couponTotal(t, f); got != count-2 {
		t.Fatalf("删除后应仅减少两张券，实际 %d → %d", count, got)
	}
	result, err := f.orders.ListCoupons(t.Context(), &orderdto.CouponListReq{ProjectID: f.projectID, Keyword: "KEEP-COUPON", Limit: 20})
	if err != nil || len(result.List) != 1 || result.List[0].Status != 1 {
		t.Fatalf("未选中的券被修改 %v %v", result, err)
	}
}

const couponListBrowserFlow = `
import sys
from urllib.parse import parse_qs
from playwright.sync_api import sync_playwright, expect
base,project=sys.argv[1:]
with sync_playwright() as pw:
    browser=pw.chromium.launch()
    for width,code in [(1440,'ONE-COUPON'),(375,'TWO-COUPON')]:
        page=browser.new_page(viewport={'width':width,'height':940})
        errors=[]
        page.on('pageerror',lambda err:errors.append(str(err)))
        page.set_default_timeout(5000)
        url=base+'/admin/coupons?project='+project+'&keyword=COUPON'
        assert page.goto(url).ok
        row=page.locator('table.coupons-page-table tbody tr').filter(has_text=code)
        box=row.locator('[data-check-item]')
        bar=page.locator('[data-bulk-bar]')
        status=bar.locator('select[name=status]')
        def submit(action,expected=200):
            form='cp-bulk-toggle-form' if action=='update' else 'cp-bulk-delete-form'
            bar.locator('button[form="'+form+'"]').click()
            with page.expect_response(lambda r:r.url.endswith('/api/order/coupon/'+action) and r.request.method=='POST') as response:
                page.locator('dialog .wb-confirm-ok').click()
            r=response.value
            assert r.status==expected,(r.status,r.text())
            fields=parse_qs(r.request.post_data)
            assert len(fields['ids'])==1 and fields['projectId']==[project] and len(fields['csrf_token'])==1,fields
            assert ('status' in fields)==(action=='update'),fields
        box.check()
        expect(bar).to_be_visible()
        # 非法状态交由真实服务拒绝，保留勾选和筛选后就地重试。
        status.evaluate("s=>{s.add(new Option('invalid','invalid'));s.value='invalid'}")
        submit('update',400)
        expect(page.locator('.coupons-page > [data-write-status][role=alert]')).to_be_visible()
        expect(box).to_be_checked()
        expect(bar).to_be_visible()
        for value,next_value in [('0','1'),('1','0')]:
            if not box.is_checked():box.check()
            status.select_option(value)
            submit('update')
            expect(row.locator('button[name=status]')).to_have_attribute('value',next_value)
            expect(box).not_to_be_checked()
            assert page.url==url,page.url
        box.check()
        submit('delete')
        expect(row).to_have_count(0)
        expect(page.locator('table.coupons-page-table tbody tr').filter(has_text='KEEP-COUPON')).to_have_count(1)
        assert page.url==url and not errors,(page.url,errors)
        page.close()
    browser.close()
`
