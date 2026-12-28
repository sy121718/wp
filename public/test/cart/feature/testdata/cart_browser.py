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
    badge = header.locator('[data-cart-read][id^=cart-count-]')
    cart = header.locator('[data-cart-read][id=cart-header-cart]')
    pay = page.locator('[data-component-instance="pay"]')
    other = page.locator('[data-component-instance="neighbor"]')
    expect(add.locator('[data-cart-add]')).to_be_enabled()
    expect(badge).to_have_text('0')
    expect(pay.locator('[name=requestId]')).not_to_have_value('')
    assert reads[:1] == ['/api/site/user/session'] and reads.count('/api/site/user/session') == 1, reads
    assert '/api/site/cart/ui/state' in reads and '/api/site/product/purchase-options' in reads, reads
    assert '/api/site/product/variants' in reads
    spec = page.locator('.sky-c-spec')
    expect(page.locator('.sky-c-detail')).to_contain_text('浏览器购物车商品')
    copy, copy_buy = page.locator('.sky-c-copy-spec'), page.locator('.sky-c-copy-buy form[data-cart-operation=add] [name=variantId]')
    other_spec = page.locator('.sky-c-other-spec')
    selected = add.locator('form[data-cart-operation=add] [name=variantId]')

    def submit(button, op, status=200):
        path = '/api/site/cart/ui/' + op
        original_path = urlsplit(page.url).path
        with page.expect_response(lambda r: urlsplit(r.url).path == path and r.request.method == 'POST') as response:
            button.click()
        r = response.value
        assert r.status == status, (path, r.status)
        assert r.headers.get('content-type', '').startswith('text/html')
        assert r.headers.get('cache-control') == 'no-store'
        assert r.request.headers.get('x-csrf-token')
        assert r.request.headers.get('content-type', '').startswith('application/x-www-form-urlencoded')
        assert urlsplit(page.url).path == original_path
        return r

    def panel():
        if not header.locator('details[data-cart-icon-panel]').evaluate('(el) => el.open'):
            header.locator('summary.sky-cart-icon-trigger').click()

    def pick(host, color, size):
        for dimension, value in [('color',color), ('size',size)]:
            host.locator('[data-variant-group="'+dimension+'"] label').filter(has=page.locator('input[value="'+value+'"]')).click()

    def choose_variant():
        pick(spec, 'blue', 'l')
        expect(selected).to_have_value(variant)
        expect(spec.locator('[data-variant-row]:visible')).to_have_attribute('data-variant-row', variant)

    def buy(qty):
        if header.locator('details[data-cart-icon-panel]').evaluate('(el) => el.open'):
            page.keyboard.press('Escape')
            expect(header.locator('details[data-cart-icon-panel]')).not_to_have_attribute('open', '')
        choose_variant()
        add.locator('[name=quantity]').fill(str(qty))
        submit(add.locator('[data-cart-add]'), 'add')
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
        submit(add.locator('[data-cart-add]'), 'add')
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
        add.locator('[data-cart-add]').click()
        assert selected.evaluate('x => x.validity.valueMissing') and len(writes) == count
        selected.select_option(variant)
        expect(spec.get_by_role('radio',name='蓝',exact=True)).to_be_checked()
        expect(spec.get_by_role('radio',name='L',exact=True)).to_be_checked()
        expect(copy_buy).to_have_value(red_sku)
        # 正常库存校验只更新发起表单，不清空输入、角标或相邻结算组件。
        choose_variant()
        add.locator('[name=quantity]').fill('11')
        submit(add.locator('[data-cart-add]'), 'add', 400)
        expect(add.locator('[data-write-status] > [role=alert]')).to_be_visible()
        expect(add.locator('[name=quantity]')).to_have_value('11')
        expect(other.locator('[data-write-status]')).to_be_hidden()
        expect(badge).to_have_text('0')
        buy(1)
        expect(add.locator('form[data-cart-operation=add] [data-write-status]')).to_be_hidden()
        panel()
        for width in [768, 375, 1440]:
            page.set_viewport_size({'width':width, 'height':1000})
            box = header.locator('.sky-cart-icon-panel').bounding_box()
            assert box and -1 <= box['x'] and box['x'] + box['width'] <= width + 1, (width, box)
            page.mouse.wheel(0, 40)
        header.locator('summary.sky-cart-icon-trigger').tap()
        header.locator('summary.sky-cart-icon-trigger').tap()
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
        expect(cart.locator('[data-cart-state]')).to_have_attribute('data-cart-empty','true')
        expect(row).to_have_count(0)
        buy(1)
        panel()
        submit(cart.locator('button[data-cart-clear]'), 'clear')
        expect(cart.locator('[data-cart-receipt=clear]')).to_be_visible()
        expect(badge).to_have_text('0')
        page.keyboard.press('Escape')
        fill_checkout()
        retry_id = pay.locator('[name=requestId]').input_value()
        expect(pay.locator('[data-cart-order]')).to_be_disabled()
        expect(pay.locator('[name=address]')).to_have_value('测试收货地址')
        expect(other.locator('[data-write-status]')).to_be_hidden()
    if outcome == 'bank-transfer':
        buy(1)
        assert ctx.request.post(origin+'/__test/product-state/minimum').status == 204
        page.reload()
        panel()
        row = cart.locator('[data-cart-items] > li')
        expect(row).to_have_attribute('data-cart-line-state','needs_adjustment')
        expect(pay.locator('[data-cart-order]')).to_be_disabled()
        expect(row.locator('.sky-cart-qty-input')).to_have_attribute('min','3')
        row.locator('.sky-cart-qty-input').fill('3')
        submit(row.locator('[data-cart-update] button'),'quantity')
        expect(row).to_have_attribute('data-cart-line-state','purchasable')
        project = add.locator('form[data-cart-operation=add] [name=projectId]').input_value()
        token = ctx.request.get(origin+'/api/site/user/session').headers['x-csrf-token']
        added = ctx.request.post(origin+'/api/site/cart/add',form={'projectId':project,'variantId':other_blue,'quantity':'1'},headers={'X-CSRF-Token':token})
        assert added.ok, added.text()
        assert ctx.request.post(origin+'/__test/product-state/draft').status == 204
        page.reload()
        panel()
        rows = cart.locator('[data-cart-items] > li')
        expect(rows).to_have_count(2)
        invalid = rows.filter(has=page.locator('[data-cart-remove]')).filter(has_text='此商品已不可购买')
        expect(invalid).to_have_attribute('data-cart-line-state','unavailable')
        assert '浏览器购物车商品' not in invalid.inner_text()
        expect(invalid.locator('[data-cart-update]')).to_have_count(0)
        expect(pay.locator('[data-cart-order]')).to_be_disabled()
        submit(invalid.locator('[data-cart-remove]'),'quantity')
        expect(rows).to_have_count(1)
        expect(rows.first).to_contain_text('对照商品')
        expect(pay.locator('button[data-cart-checkout-quote]')).to_be_enabled()
        submit(cart.locator('[data-cart-clear]'),'clear')
        assert ctx.request.post(origin+'/__test/product-state/restore').status == 204
        page.reload()
        expect(add.locator('[data-cart-add]')).to_be_enabled()
    if outcome == 'bank-transfer':
        # 同一套餐规格的两种真实选择保持不同稳定行；核价不写车，改单只作用于指定 LineID。
        page.goto(origin+'/bundle')
        expect(add.locator('[data-purchase-facts]')).to_be_visible()
        choices = add.locator('[data-purchase-options] label').filter(has=page.locator('[name=selectionQuantity]'))
        expect(choices).to_have_count(2)
        add.locator('[name=quantity]').fill('1')
        submit(add.locator('[data-cart-quote]'),'quote')
        expect(badge).to_have_text('0')
        submit(add.locator('[data-cart-add]'),'add')
        expect(badge).to_have_text('1')
        for choice in choices.all():
            child_id = choice.locator('[name=selectionVariantId]').input_value()
            choice.locator('[name=selectionQuantity]').fill('1' if child_id == red_sku else '0')
        submit(add.locator('[data-cart-add]'),'add')
        expect(badge).to_have_text('2')
        panel()
        rows = cart.locator('[data-cart-items] > li')
        expect(rows).to_have_count(2)
        ids = rows.evaluate_all('(rows)=>rows.map(row=>row.dataset.cartLineId)')
        assert ids[0] and ids[1] and ids[0] != ids[1], ids
        assert '<nil>' not in ' '.join(rows.all_text_contents())
        expect(rows.nth(1)).to_contain_text('库存未知')
        if os.environ.get('GOWP_CART_SCREENSHOT_DIR'): header.locator('.sky-cart-icon-panel').screenshot(path=os.path.join(os.environ['GOWP_CART_SCREENSHOT_DIR'],'bundle-configurations.png'))
        rows.first.locator('.sky-cart-qty-input').fill('2')
        submit(rows.first.locator('[data-cart-update] button'),'quantity')
        expect(badge).to_have_text('3')
        expect(rows.nth(1).locator('.sky-cart-qty-input')).to_have_value('1')
        submit(rows.first.locator('[data-cart-remove]'),'quantity')
        expect(rows).to_have_count(1)
        expect(rows.first).to_have_attribute('data-cart-line-id',ids[1])
        submit(cart.locator('[data-cart-clear]'),'clear')
        expect(badge).to_have_text('0')
        page.goto(origin+'/shop')
        expect(add.locator('[data-cart-add]')).to_be_enabled()
    choose_variant()
    add.locator('[name=quantity]').fill('2')
    submit(add.locator('[data-cart-quote]'), 'quote')
    expect(add.locator('[data-purchase-quote]')).to_be_visible()
    expect(badge).to_have_text('0')
    shots = os.environ.get('GOWP_CART_SCREENSHOT_DIR')
    if shots and outcome == 'bank-transfer':
        os.makedirs(shots,exist_ok=True)
        add.screenshot(path=os.path.join(shots,'purchase.png'))
    buy(2)
    panel()
    if shots and outcome == 'bank-transfer':
        header.locator('.sky-cart-icon-panel').screenshot(path=os.path.join(shots,'cart.png'))
    header.locator('[data-cart-checkout]').click()
    expect(pay.locator('[data-component-part=checkout]')).to_be_focused()
    expect(header.locator('details[data-cart-icon-panel]')).not_to_have_attribute('open', '')
    request_id = pay.locator('[name=requestId]').input_value()
    assert request_id and request_id != other.locator('[name=requestId]').input_value()
    fill_checkout()
    button = pay.locator('[data-cart-order]')
    expect(pay.locator('[data-cart-order]')).to_be_disabled()
    assert reads.count('/api/site/checkout/payment-methods')==0
    # 报价走独立HTML、访客CSRF；不建单/预占/发起支付，也不重新加载支付通道。
    def checkout_facts():
        response=ctx.request.get(origin+'/__test/checkout-facts')
        assert response.ok
        return response.json()['data']
    before_quote=checkout_facts()
    assert before_quote == {'orders':0,'reserved':0,'payments':0},before_quote
    payment_reads=reads.count('/api/site/checkout/payment-methods')
    submit(pay.locator('button[data-cart-checkout-quote]'),'checkout/quote')
    quote=pay.locator('[data-checkout-quote-result] [data-checkout-quote]')
    expect(quote).to_have_attribute('data-quote-total','1851' if outcome=='bank-transfer' else ('0' if outcome=='free' else '2468'))
    if outcome=='bank-transfer':
        expect(quote).to_contain_text('访客核价优惠')
        assert 'VISITOR-QUOTE25' not in quote.inner_text()
    expect(pay.locator('[name=quoteToken]')).not_to_have_value('')
    assert checkout_facts()==before_quote
    assert reads.count('/api/site/checkout/payment-methods')==payment_reads
    assert completed.count('/api/site/cart/ui/checkout')==0
    expect(badge).to_have_text('2')
    if shots and outcome=='bank-transfer': pay.screenshot(path=os.path.join(shots,'checkout-quote.png'))
    if outcome=='bank-transfer':
        # 只延后真实服务器响应；改输入后旧HTML不可再覆盖当前报价宿主。
        held=[]
        def hold(route): held.append(route)
        page.route('**/api/site/cart/ui/checkout/quote',hold)
        pay.locator('button[data-cart-checkout-quote]').click()
        for _ in range(100):
            if held: break
            page.wait_for_timeout(20)
        assert held
        pay.locator('[name=email]').fill('changed@example.invalid')
        expect(pay.locator('[name=quoteToken]')).to_have_value('')
        response=held[0].fetch();held[0].fulfill(response=response)
        page.unroute('**/api/site/cart/ui/checkout/quote',hold)
        page.wait_for_load_state('networkidle')
        expect(pay.locator('[data-checkout-quote-result] [data-checkout-quote]')).to_have_count(0)
        expect(pay.locator('[name=quoteToken]')).to_have_value('')
        pay.locator('[name=email]').fill('qa@example.invalid')
        submit(pay.locator('button[data-cart-checkout-quote]'),'checkout/quote')
        expect(pay.locator('[name=quoteToken]')).not_to_have_value('')
        assert checkout_facts()==before_quote
    if outcome=='free':
        expect(pay.locator('[data-cart-payment-start]')).to_be_hidden()
        assert reads.count('/api/site/checkout/payment-methods')==0
    else:
        def prepare_payment():
            amount=pay.locator('[data-checkout-quote]').get_attribute('data-quote-total')
            currency=pay.locator('[data-checkout-quote]').get_attribute('data-quote-currency')
            with page.expect_response(lambda response: urlsplit(response.url).path=='/api/site/checkout/payment-methods') as channels:
                pay.locator('[data-cart-payment-start]').click()
            query=dict(parse_qsl(urlsplit(channels.value.url).query))
            assert query['amount']==amount,(query['amount'],amount)
            assert query['currency']==currency
            return channels.value
        prepared=prepare_payment()
        if outcome=='no-channel':
            expect(pay.locator('[data-cart-order]')).to_be_disabled()
            expect(pay.locator('[data-write-status]')).to_contain_text('暂无可用支付方式')
            prepare_payment()
            assert checkout_facts()==before_quote
            assert completed.count('/api/site/cart/ui/checkout')==0
            print(json.dumps({'blocked':True}))
            browser.close();sys.exit(0)
        expect(pay.locator('[name=paymentMethod]')).to_have_value('bacs')
        if outcome=='bank-transfer':
            # 支付方式命中立减后须按新应付重备令牌，保持同渠道，避免核价/选择循环。
            expect(pay.locator('[data-checkout-quote]')).to_have_attribute('data-quote-total','1751')
            expect(pay.locator('[data-cart-order]')).to_be_disabled()
            expect(pay.locator('[data-payment-reprepare]')).to_be_visible()
            assert pay.locator('[data-checkout-quote-result]').evaluate('(quote) => !!(quote.compareDocumentPosition(quote.parentElement.querySelector("[data-cart-payment-start]")) & Node.DOCUMENT_POSITION_FOLLOWING)')
            prepare_payment()
            expect(pay.locator('[data-payment-reprepare]')).to_be_hidden()
        expect(pay.locator('[data-cart-order]')).to_be_enabled()
        assert reads.count('/api/site/checkout/payment-methods')==(2 if outcome=='bank-transfer' else 1)
    if shots and outcome=='bank-transfer': pay.screenshot(path=os.path.join(shots,'checkout-quote.png'))
    r = submit(button, 'checkout')
    receipt = pay.locator('[data-cart-result] > [data-cart-receipt=checkout]')
    expect(receipt).to_be_visible()
    if shots and outcome == 'bank-transfer': pay.screenshot(path=os.path.join(shots,'checkout.png'))
    if outcome == 'bank-transfer':
        expect(pay.locator('[data-cart-result]')).to_be_focused()
    expect(other.locator('[data-cart-result]')).to_be_empty()
    expect(other.locator('[data-cart-order]')).to_be_disabled()
    expect(other.locator('button[data-cart-checkout-quote]')).to_be_disabled() if outcome in ('bank-transfer','free') else expect(other.locator('button[data-cart-checkout-quote]')).to_be_enabled()
    if outcome in ('bank-transfer','free'):
        expect(button).to_be_disabled()
        expect(button).to_be_hidden()
    else:
        expect(button).to_be_enabled()
        expect(button).to_be_visible()
    expect(pay.locator('[name=requestId]')).to_have_value(request_id)
    expect(badge).to_have_text('0' if outcome in ('bank-transfer','free') else '2')
    paid = receipt.locator('[data-checkout-title]').inner_text() == '已付款'
    assert paid == (outcome in ('paid','free'))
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
        token = ctx.request.get(origin+'/api/site/user/session').headers['x-csrf-token']

        def data_post(op, fields):
            response = ctx.request.post(origin+'/api/site/cart/'+op, form=fields, headers={'X-CSRF-Token':token})
            assert response.ok and response.headers['content-type'].startswith('application/json')
            return response.json()['data']

        line = {'projectId':project, 'variantId':variant}
        added = data_post('add', dict(line, quantity='1'))
        assert added['itemCount'] == 3
        assert data_post('quantity', {'projectId':project,'lineId':added['items'][0]['lineId'],'quantity':'2'})['itemCount'] == 2
        assert data_post('clear', {'projectId':project})['empty']
        assert data_post('add', dict(line, quantity='2'))['itemCount'] == 2
        replay = data_post('checkout', original)
        assert replay['orderNo'] == result['orderNo'] and replay['total'] == 2468 and replay['paid'] == paid
    before = len(reads) + len(writes)
    page.goto(origin+'/preview')
    expect(page.locator('[data-site-simulated]').first).to_be_attached()
    expect(add.locator('[data-cart-add]')).to_be_disabled()
    expect(pay.locator('button[data-cart-checkout-quote]')).to_be_disabled()
    panel()
    expect(cart.locator('[data-cart-preview]')).to_be_visible()
    expect(pay.locator('[name=requestId]')).to_have_value('')
    page.goto(origin+'/preview-empty-stock')
    expect(add.locator('[data-cart-add]')).to_be_disabled()
    page.wait_for_load_state('networkidle')
    result['previewRequests'] = len(reads) + len(writes) - before
    assert result['previewRequests'] == 0 and not errors, (result, errors)
    print(json.dumps(result))
    browser.close()
