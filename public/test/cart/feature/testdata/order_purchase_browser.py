"""实际后台、登录 cookie、权限与 CSRF；请求对象和最终 PG 事实分别核验。"""
import json, os, sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect
origin, project, order_id, cookie, child_variant, excluded_variant = sys.argv[1:]
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME','/usr/bin/google-chrome'), args=['--no-sandbox','--disable-background-networking'])
    context = browser.new_context(viewport={'width':1440,'height':1000},locale='zh-CN')
    name,value=cookie.split('=',1)
    context.add_cookies([{'name':name,'value':value,'url':origin,'httpOnly':True,'sameSite':'Lax'}])
    context.route('**/*',lambda route: route.continue_() if urlsplit(route.request.url).netloc==urlsplit(origin).netloc else route.abort())
    page=context.new_page(); page.set_default_timeout(10000)
    errors=[];page.on('pageerror',lambda error: errors.append(str(error)))
    assert page.goto(origin+'/admin/orders/detail?project='+project+'&orderId='+order_id).ok
    drawer=page.locator('#admin-drawer-body')
    def open_form():
        button=page.locator('button[data-drawer-src^="/admin/orders/items-adjust-form"]').first
        expect(button).to_be_visible();button.click()
        expect(drawer.locator('#order-items-adjust-form')).to_be_visible()
        pattern=drawer.locator('[data-oia-pattern]')
        expect(pattern).to_be_hidden()
        expect(pattern.locator('input:enabled')).to_have_count(0)
        expect(pattern.locator('tr[data-oia-row]')).to_have_count(0)
    def add_bundle():
        picker=drawer.locator('[data-variant-picker]')
        picker.locator('[data-vp-search]').fill('浏览器自选套餐')
        hit=picker.locator('[data-vp-hit]').filter(has_text='浏览器自选套餐').first
        expect(hit).to_be_visible();hit.click()
        expect(picker.locator('[data-vp-options] [data-purchase-facts]')).to_be_visible()
        return picker
    def save(path,manual):
        form=drawer.locator('#order-items-adjust-form')
        form.locator('[name=reason]').fill('浏览器手工构成验收' if manual else '浏览器正式选择验收')
        shots=os.environ.get('GOWP_CART_SCREENSHOT_DIR')
        if shots:
            os.makedirs(shots,exist_ok=True)
            drawer.screenshot(path=os.path.join(shots,'order-manual.png' if manual else 'order-standard.png'))
        with page.expect_response(lambda response: urlsplit(response.url).path==path and response.request.method=='POST') as done:
            form.locator('button[type=submit]').click()
        response=done.value;request=response.request
        assert response.status==200,(response.status,response.text())
        assert request.headers['content-type'].startswith('application/json') and request.headers.get('x-csrf-token')
        payload=request.post_data_json
        assert payload['projectId']==project and payload['orderId']==int(order_id)
        assert isinstance(payload['items'],list) and isinstance(payload['items'][0],dict)
        new=payload['items'][-1]
        if manual: assert new.get('skuLines') and not new.get('selections'),new
        else:
            assert not new.get('skuLines') and new['selections'],new
            assert all(set(selection)=={'itemId','variantId','quantity'} for selection in new['selections'])
        expect(drawer).not_to_be_visible()
        return new
    open_form()
    picker=add_bundle()
    for option in picker.locator('[data-purchase-selection]').all():
        option.locator('[name=selectionQuantity]').fill('2' if option.locator('[name=selectionVariantId]').input_value()==child_variant else '0')
    picker.locator('[data-vp-append]').click()
    new_row=drawer.locator('tr[data-oia-row]').last
    new_row.locator('[data-oia-qty]').fill('2')
    standard=save('/admin/orders/items-adjust',False)
    open_form()
    drawer.locator('[data-vp-custom-mode]').check()
    picker=add_bundle();picker.locator('[data-vp-append]').click()
    new_row=drawer.locator('tr[data-oia-row]').last
    new_row.locator('[data-oia-sku-qty]').first.fill('2')
    manual=save('/admin/orders/items/adjust/custom',True)
    assert page.goto(origin+'/admin/coupons?project='+project).ok
    page.locator('button[data-drawer-src^="/admin/coupons/new"]').first.click()
    form=drawer.locator('#coupon-drawer-form');expect(form).to_be_visible()
    form.locator('[name=code]').fill('BROWSER25')
    form.locator('[name=name]').fill('浏览器资格与自动券')
    form.locator('[name=discountValue]').fill('25')
    form.locator('[name=minimumQuantity]').fill('2')
    form.locator('[name=allowedEmails]').fill('vip@example.invalid\nqa@example.invalid')
    form.locator('[name=excludedEmails]').fill('blocked@example.invalid')
    form.locator('[name=autoApply]').check()
    def scope(field,variant=None,keyword='浏览器购物车商品'):
        picker=form.locator('[data-vp-field="'+field+'"]')
        picker.locator('[data-vp-search]').fill(keyword)
        hit=picker.locator('[data-vp-hit="'+variant+'"]') if variant else picker.locator('[data-vp-hit]').first
        expect(hit).to_be_visible();hit.click()
        expect(picker.locator('[data-vp-coupon-item]')).to_have_count(1)
    scope('productIds')
    scope('excludedProductIds',keyword='后台对照商品')
    scope('variantIds',child_variant)
    scope('excludedVariantIds',excluded_variant)
    with page.expect_response(lambda response: urlsplit(response.url).path=='/api/order/coupon/create' and response.request.method=='POST') as saved:
        form.locator('button[type=submit]').click()
    assert saved.value.status==200,(saved.value.status,saved.value.text())
    expect(drawer).not_to_be_visible()
    row=page.locator('tbody tr').filter(has_text='BROWSER25')
    row.locator('button[data-drawer-src^="/admin/coupons/form"]').first.click()
    form=drawer.locator('#coupon-drawer-form');expect(form).to_be_visible()
    expect(form.locator('[name=minimumQuantity]')).to_have_value('2')
    expect(form.locator('[name=autoApply]')).to_be_checked()
    for field in ['productIds','excludedProductIds','variantIds','excludedVariantIds']:
        expect(form.locator('[data-vp-field="'+field+'"] [data-vp-coupon-item]')).to_have_count(1)
    expect(form.locator('[data-vp-field=productIds]')).to_contain_text('浏览器购物车商品')
    form.locator('[name=remark]').fill('浏览器完整回显后保存')
    shots=os.environ.get('GOWP_CART_SCREENSHOT_DIR')
    if shots:
        form.locator('[data-coupon-eligibility]').evaluate('(el)=>el.scrollIntoView({block:"start"})')
        drawer.screenshot(path=os.path.join(shots,'coupon-eligibility.png'))
        form.locator('[name=minimumQuantity]').evaluate('(el)=>el.scrollIntoView({block:"start"})')
        drawer.screenshot(path=os.path.join(shots,'coupon-customer-rules.png'))
    with page.expect_response(lambda response: urlsplit(response.url).path=='/api/order/coupon/update' and response.request.method=='POST') as saved:
        form.locator('button[type=submit]').click()
    assert saved.value.status==200,(saved.value.status,saved.value.text())
    expect(drawer).not_to_be_visible()
    row.locator('a[href^="/admin/coupons/detail"]').first.click()
    expect(page.locator('[data-coupon-eligibility]')).to_contain_text('浏览器购物车商品')
    expect(page.locator('[data-coupon-eligibility]')).to_contain_text('qa@example.invalid')
    assert not errors,errors
    print(json.dumps({'standardSelections':len(standard['selections']),'manualSKULines':len(manual['skuLines'])}))
    browser.close()
