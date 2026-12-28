"""已激活的订单组件，真实登录、轨迹及再次购买。"""
import json
import os
import sys
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright, expect

cfg = json.load(sys.stdin)
origin = cfg['origin']
tools = '/api/site/orders/ui/tools'
buy = '/api/site/cart/ui/reorder'
errors, requests = [], []
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox'])
    context = browser.new_context(ignore_https_errors=True,viewport={'width': 390, 'height': 850})
    page = context.new_page()
    page.on('pageerror', lambda e: errors.append(str(e)))
    page.on('response', lambda r: requests.append((urlsplit(r.url).path, r.status)))
    try:
        assert page.goto(origin+'/order-tools').ok
        form = page.locator('form[data-user-flow="login"]')
        form.locator('[name="account"]').fill('tools-buyer')
        form.locator('[name="password"]').fill('Reorder-Password-42')
        form.get_by_role('button',name='登录',exact=True).click()
        expect(page.locator('[data-order-open]')).to_have_count(1)
        assert all(path!=tools for path,_ in requests)
        with page.expect_response(lambda r: urlsplit(r.url).path==tools,timeout=7000) as got:
            page.locator('[data-order-open]').click()
        assert got.value.ok and 'private-operator-note' not in got.value.text(), got.value.text()
        tracking = page.locator('[data-order-tracking]')
        expect(tracking).to_contain_text('已签收')
        expect(tracking).to_contain_text('TRACK-1024')
        action = page.locator('form[data-cart-operation="reorder"]')
        for _ in range(2):
            with page.expect_response(lambda r: urlsplit(r.url).path==buy,timeout=7000) as sent:
                action.get_by_role('button',name='再次购买').click()
            assert sent.value.ok, sent.value.text()
            expect(action.locator('[data-cart-result]')).to_contain_text('2 件')
            expect(action.locator('[data-cart-result]')).to_contain_text('28.00')
        cart = context.request.get(origin+'/api/site/cart',params={'projectId':cfg['project']}).json()['data']
        assert cart['itemCount']==2 and cart['total']==2800 and cart['lineCount']==1, cart
        assert page.evaluate('document.documentElement.scrollWidth<=window.innerWidth')
        before = sum(path==tools for path,_ in requests)
        assert page.goto(origin+'/order-basic').ok
        assert page.evaluate('typeof window.orderTools === "undefined"')
        page.locator('[data-order-open]').click()
        expect(page.locator('[data-detail-items]')).to_contain_text('复购测试')
        expect(page.locator('[data-order-tools]')).to_have_count(0)
        assert sum(path==tools for path,_ in requests)==before and not errors, (requests,errors)
        print('订单轨迹无操作备注，现价14元，双击后共2件、2800分；普通组件无扩展脚本、无请求。')
    finally:
        print(requests[-16:],errors)
        browser.close()
