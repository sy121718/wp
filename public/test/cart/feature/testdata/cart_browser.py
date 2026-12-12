"""只访问本测试 origin；操作激活的静态产物，不模拟业务响应或注入令牌。"""
import json
import os
import sys
from urllib.parse import parse_qsl, urlsplit

from playwright.sync_api import expect, sync_playwright

origin, outcome, variant, red_sku, other_blue = sys.argv[1:]
base = urlsplit(origin).netloc
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox', '--disable-background-networking'])
    ctx = browser.new_context(viewport={'width': 1440, 'height': 1000}, has_touch=True, locale='zh-CN')
    ctx.route('**/*', lambda route: route.continue_() if urlsplit(route.request.url).netloc == base else route.abort())
    page = ctx.new_page()
    page.set_default_timeout(8000)
    errors, reads, writes, completed = [], [], [], []
    page.on('pageerror', lambda error: errors.append(str(error)))

    def record(request):
        path = urlsplit(request.url).path
        if path.startswith('/api/site/'):
            (reads if request.method == 'GET' else writes).append(path)

    page.on('request', record)
    page.on('response', lambda r: completed.append(urlsplit(r.url).path) if r.request.method == 'POST' and r.ok else None)
    page.goto(origin+'/shop')
    add = page.locator('[data-component-instance="buy"]')
    header = page.locator('[data-component-instance="header-cart"]')
    badge = header.locator('[data-site-view="cartCount"]')
    cart = header.locator('[data-site-view="cart"]')
    pay = page.locator('[data-component-instance="pay"]')
    other = page.locator('[data-component-instance="neighbor"]')
    expect(add.locator('button[type=submit]')).to_be_enabled()
    expect(badge).to_have_text('0')
    expect(pay.locator('[name=requestId]')).not_to_have_value('')
    assert reads[:1] == ['/api/site/user/session'] and reads.count('/api/site/user/session') == 1, reads
    assert reads.count('/api/site/cart') == 1, reads
    assert '/api/site/product/variants' in reads
    spec = page.locator('.sky-c-spec')
    expect(page.locator('.sky-c-detail')).to_contain_text('浏览器购物车商品')
    copy, copy_buy = page.locator('.sky-c-copy-spec'), page.locator('.sky-c-copy-buy [name=variantId]')
    other_spec = page.locator('.sky-c-other-spec')
    selected = add.locator('[name=variantId]')

    def submit(button, op, status=200):
        path = '/api/site/cart/ui/' + op
        with page.expect_response(lambda r: urlsplit(r.url).path == path and r.request.method == 'POST') as response:
            button.click()
        r = response.value
        assert r.status == status, (path, r.status)
        assert r.headers.get('content-type', '').startswith('text/html')
        assert r.headers.get('cache-control') == 'no-store'
        assert r.request.headers.get('x-csrf-token')
        assert r.request.headers.get('content-type', '').startswith('application/x-www-form-urlencoded')
        assert urlsplit(page.url).path == '/shop'
        return r

    def panel():
        if not header.locator('details').evaluate('(el) => el.open'):
            header.locator('summary').click()

    def pick(host, color, size):
        for dimension, value in [('color',color), ('size',size)]:
            host.locator('[data-variant-group="'+dimension+'"] label').filter(has=page.locator('input[value="'+value+'"]')).click()

    def choose_variant():
        pick(spec, 'blue', 'l')
        expect(selected).to_have_value(variant)
        expect(spec.locator('[data-variant-row]:visible')).to_have_attribute('data-variant-row', variant)

    def buy(qty):
        if header.locator('details').evaluate('(el) => el.open'):
            page.keyboard.press('Escape')
            expect(header.locator('details')).not_to_have_attribute('open', '')
        choose_variant()
        add.locator('[name=quantity]').fill(str(qty))
        submit(add.locator('button[type=submit]'), 'add')
        expect(add.locator('[data-cart-result] > [data-cart-receipt=add]')).to_be_visible()
        expect(badge).to_have_text(str(qty))

    def fill_checkout():
        for name, value in {'email':'qa@example.invalid','name':'测试访客','phone':'13800000000','address':'测试收货地址'}.items():
            pay.locator('[name='+name+']').fill(value)

    retry_id = None
    if outcome == 'bank-transfer':
        # 真实维度键决定 SKU；重复实例与同维度的另一件商品不串，非法组合不能保留上个 SKU。
        pick(copy, 'red', 'm')
        expect(copy_buy).to_have_value(red_sku)
        expect(selected).to_have_value('')
        pick(other_spec, 'blue', 'l')
        expect(other_spec.locator('[data-variant-row]:visible')).to_have_attribute('data-variant-row',other_blue)
        expect(selected).to_have_value('')
        pick(spec, 'red', 'm')
        expect(selected).to_have_value(red_sku)
        submit(add.locator('button[type=submit]'), 'add')
        expect(badge).to_have_text('1')
        panel()
        expect(cart.locator('[data-cart-items] > li')).to_have_attribute('data-variant-id',red_sku)
        submit(cart.locator('button[data-cart-clear]'), 'clear')
        expect(badge).to_have_text('0')
        page.keyboard.press('Escape')
        pick(spec, 'red', 'l')
        expect(spec.locator('[data-variant-unavailable]')).to_be_visible()
        expect(spec.locator('[data-variant-row]:visible')).to_have_count(0)
        expect(selected).to_have_value('')
        count = len(writes)
        add.locator('button[type=submit]').click()
        assert selected.evaluate('x => x.validity.valueMissing') and len(writes) == count
        selected.select_option(variant)
        expect(spec.get_by_role('radio',name='蓝',exact=True)).to_be_checked()
        expect(spec.get_by_role('radio',name='L',exact=True)).to_be_checked()
        expect(copy_buy).to_have_value(red_sku)
        # 正常库存校验只更新发起表单，不清空输入、角标或相邻结算组件。
        choose_variant()
        add.locator('[name=quantity]').fill('11')
        submit(add.locator('button[type=submit]'), 'add', 400)
        expect(add.locator('[data-write-status] > [role=alert]')).to_be_visible()
        expect(add.locator('[name=quantity]')).to_have_value('11')
        expect(other.locator('[data-write-status]')).to_be_hidden()
        expect(badge).to_have_text('0')
        buy(1)
        expect(add.locator('[data-write-status]')).to_be_hidden()
        panel()
        for width in [768, 375, 1440]:
            page.set_viewport_size({'width':width, 'height':1000})
            box = header.locator('.sky-cart-icon-panel').bounding_box()
            assert box and -1 <= box['x'] and box['x'] + box['width'] <= width + 1, (width, box)
            page.mouse.wheel(0, 40)
        header.locator('summary').tap()
        header.locator('summary').tap()
        row = cart.locator('[data-cart-items] > li')
        expect(row).to_have_count(1)
        expect(row.locator('[data-cart-name]')).to_have_text('浏览器购物车商品')
        row.locator('.sky-cart-qty-input').fill('3')
        submit(row.locator('[data-cart-update] button'), 'quantity')
        expect(row.locator('[data-cart-update] [data-cart-receipt=quantity]')).to_be_visible()
        expect(badge).to_have_text('3')
        page.reload()
        expect(badge).to_have_text('3')
        panel()
        expect(row.locator('.sky-cart-qty-input')).to_have_value('3')
        # 即使未提交的数量编辑无效，独立的移除表单仍只提交 quantity=0。
        row.locator('.sky-cart-qty-input').fill('')
        submit(row.locator('button[data-cart-remove]'), 'quantity')
        expect(badge).to_have_text('0')
        expect(cart.locator('[data-cart-empty]')).to_be_visible()
        expect(row).to_have_count(0)
        buy(1)
        panel()
        submit(cart.locator('button[data-cart-clear]'), 'clear')
        expect(cart.locator('[data-cart-receipt=clear]')).to_be_visible()
        expect(badge).to_have_text('0')
        page.keyboard.press('Escape')
        fill_checkout()
        retry_id = pay.locator('[name=requestId]').input_value()
        submit(pay.locator('button[type=submit]'), 'checkout', 400)
        expect(pay.locator('[data-write-status] > [role=alert]')).to_be_visible()
        expect(pay.locator('[name=address]')).to_have_value('测试收货地址')
        expect(other.locator('[data-write-status]')).to_be_hidden()
    buy(2)
    panel()
    cart.locator('[data-cart-checkout]').click()
    expect(pay.locator('[data-component-part=checkout]')).to_be_focused()
    expect(header.locator('details')).not_to_have_attribute('open', '')
    request_id = pay.locator('[name=requestId]').input_value()
    assert request_id and request_id != other.locator('[name=requestId]').input_value()
    assert not retry_id or retry_id == request_id
    fill_checkout()
    button = pay.locator('button[type=submit]')
    expect(pay.locator('[name=paymentMethod]')).to_have_value('bacs')
    r = submit(button, 'checkout')
    receipt = pay.locator('[data-cart-result] > [data-cart-receipt=checkout]')
    expect(receipt).to_be_visible()
    if outcome == 'bank-transfer':
        expect(pay.locator('[data-cart-result]')).to_be_focused()
    expect(other.locator('[data-cart-result]')).to_be_empty()
    expect(other.locator('button[type=submit]')).to_be_enabled()
    if outcome == 'bank-transfer':
        expect(button).to_be_disabled()
        expect(button).to_be_hidden()
    else:
        expect(button).to_be_enabled()
        expect(button).to_be_visible()
    expect(pay.locator('[name=requestId]')).to_have_value(request_id)
    expect(badge).to_have_text('0' if outcome == 'bank-transfer' else '2')
    paid = receipt.locator('[data-checkout-title]').inner_text() == '已付款'
    assert paid == (outcome == 'paid')
    if not paid:
        expect(receipt).to_contain_text('订单已创建，支付未完成')
    body = r.text()
    assert 'qa@example.invalid' not in body and '模拟通道不可用' not in body and 'cartPayFailed' not in body
    assert 'paymentError' not in body and 'gowp_user_session' not in body and 'csrf' not in body.lower()
    result = {'orderNo':receipt.locator('[data-checkout-order]').inner_text(), 'amount':receipt.locator('[data-checkout-total]').inner_text(), 'paid':paid, 'checkoutWrites':completed.count('/api/site/cart/ui/checkout')}
    if outcome == 'pending':
        # 独立数据消费者沿用正常访客会话、表单编码及 JSON；重试同一请求只返回原订单。
        original = dict(parse_qsl(r.request.post_data, keep_blank_values=True))
        project = original['projectId']
        token = ctx.request.get(origin+badge.get_attribute('data-site-read')).headers['x-csrf-token']

        def data_post(op, fields):
            response = ctx.request.post(origin+'/api/site/cart/'+op, form=fields, headers={'X-CSRF-Token':token})
            assert response.ok and response.headers['content-type'].startswith('application/json')
            return response.json()['data']

        line = {'projectId':project, 'variantId':variant}
        assert data_post('add', dict(line, quantity='1'))['itemCount'] == 3
        assert data_post('quantity', dict(line, quantity='2'))['itemCount'] == 2
        assert data_post('clear', {'projectId':project})['empty']
        assert data_post('add', dict(line, quantity='2'))['itemCount'] == 2
        replay = data_post('checkout', original)
        assert replay['orderNo'] == result['orderNo'] and replay['total'] == 2468 and replay['paid'] == paid
    before = len(reads) + len(writes)
    page.goto(origin+'/preview')
    expect(page.locator('[data-site-simulated]').first).to_be_attached()
    choose_variant()
    expect(spec.locator('[data-variant-row]:visible [data-site-view=variantStock]')).to_contain_text('3')
    expect(spec.locator('[data-variant-row]:visible [data-site-view=variantPrice]')).to_contain_text('129.5')
    expect(add.locator('button[type=submit]')).to_be_enabled()
    add.locator('button[type=submit]').click()
    panel()
    row = cart.locator('[data-cart-items] > li')
    expect(row).to_have_count(1)
    row.locator('button[data-cart-remove]').click()
    pay.locator('[name=email]').fill('qa@example.invalid')
    for name in ['name','phone','address']:
        pay.locator('[name='+name+']').fill('12345')
    pay.locator('button[type=submit]').click()
    expect(pay.locator('[name=requestId]')).to_have_value('')
    page.goto(origin+'/preview-empty-stock')
    pick(spec,'blue','l')
    expect(spec.locator('[data-variant-row]:visible [data-site-view=variantStock]')).to_contain_text('缺货')
    expect(selected).to_have_value('')
    page.wait_for_load_state('networkidle')
    result['previewRequests'] = len(reads) + len(writes) - before
    assert result['previewRequests'] == 0 and not errors, (result, errors)
    print(json.dumps(result))
    browser.close()
