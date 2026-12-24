"""仅访问本用例的回环站点，由真实 Chromium 操作已激活的订单页。"""
import json
import os
import sys
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright


cfg = json.load(sys.stdin)
origin = cfg['origin']
assert urlsplit(origin).hostname == '127.0.0.1'
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox'])
    ctx = browser.new_context(ignore_https_errors=True, base_url=origin, locale='zh-CN')
    ctx.route('**/*', lambda route: route.continue_() if route.request.url.startswith(origin + '/') else route.abort())
    page = ctx.new_page()
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    plain = page.goto(cfg['/plain'])
    assert 'WPSiteOrdersReady' not in plain.text() and not page.evaluate('Boolean(window.WPSiteOrdersReady)'), '非订单产物不应内联订单脚本'
    published = page.goto(cfg['/orders'])
    assert published.ok and '/_assets/js/runtime-' in published.text()
    assert page.evaluate('Boolean(window.WPSiteOrdersReady) && typeof window.htmx === "undefined"'), errors
    expect(page.locator('[data-orders-guest]')).to_be_visible()
    expect(page.locator('[data-orders-panel="detail"]')).to_be_hidden()

    # 使用已发布的 commerce.orders 预设自带的登录动作，账号和订单在同页确认新身份。
    def sign_in(account, password):
        page.locator('[data-orders-guest] [data-component-action="login"]').click()
        login = page.locator('form[data-user-flow="login"]')
        login.locator('[name=account]').fill(account)
        login.locator('[name=password]').fill(password)
        with page.expect_response(lambda res: urlsplit(res.url).path == '/api/site/user/ui/login') as submitted:
            login.locator('[type=submit]').click()
        assert submitted.value.ok, ('登录', submitted.value.status, login.locator('[data-write-status]').inner_text())

    sign_in(cfg['account'], cfg['password'])
    open_order = page.locator('[data-order-open]')
    expect(open_order).to_have_count(1)
    expect(open_order).to_have_attribute('data-order-id', cfg['order'])
    open_order.click()
    expect(page.locator('[data-detail-items]')).to_contain_text('订单浏览器商品')
    apply = page.locator('[data-orders-apply]')
    apply.click()
    form = page.locator('form[data-order-return]')
    lines = form.locator('.sky-orders-return-line')
    expect(lines).to_have_count(2)
    line = lines.filter(has_text='订单浏览器商品')
    expect(line.locator('[data-return-item-max]')).to_have_text('3')
    line.locator('[data-return-select]').check()
    quantity, reason = line.locator('[name=quantity]'), form.locator('[name=reason]')
    quantity.fill('2')
    expect(lines.filter(has_text='保留商品').locator('[name=quantity]')).to_be_disabled()
    request_id = form.locator('[name=requestId]').input_value()
    assert request_id
    ui = '/api/site/orders/ui/returns'
    submit = form.locator('[type=submit]')

    # 空白留言通过浏览器 required，但服务明确要求非空原因，验证真实 400 留在原表单。
    reason.fill('   ')
    with page.expect_response(lambda res: res.url == origin + ui) as response:
        submit.click()
    assert response.value.status == 400 and response.value.headers['content-type'].startswith('text/html')
    expect(form.locator('[data-write-status] [data-ui-error]')).to_be_visible()
    expect(quantity).to_have_value('2')
    expect(reason).to_have_value('   ')
    expect(form.locator('[name=requestId]')).to_have_value(request_id)
    assert page.url == origin + cfg['/orders']

    reason.fill('尺寸不合适，申请退两件')
    with page.expect_response(lambda res: res.url == origin + ui) as response:
        submit.click()
    created = response.value
    assert created.ok and created.headers['content-type'].startswith('text/html')
    payload = parse_qs(created.request.post_data)
    assert payload['quantity'] == ['2'] and payload['requestId'] == [request_id]
    assert payload['orderId'] == [cfg['order']] and payload['orderItemId'] == [cfg['item']], payload
    receipt = form.locator('[data-order-return-receipt]')
    expect(receipt).to_be_visible()
    expect(receipt).to_contain_text('退货申请已提交，等待审核。')
    expect(receipt).to_contain_text('46.90')
    assert page.url == origin + cfg['/orders'] and cfg['account'] not in receipt.inner_text()
    form.locator('[data-orders-panel="result"] [data-orders-show="detail"]').click()
    records = page.locator('[data-orders-returns]')
    expect(records).to_contain_text('尺寸不合适，申请退两件')
    expect(records).to_contain_text('46.90')
    number = records.locator('[data-return-number]').inner_text()
    assert number and number in receipt.text_content()
    apply.click()
    expect(line.locator('[data-return-item-max]')).to_have_text('1')
    assert form.locator('[name=requestId]').input_value() != request_id

    # 同一次成功提交的正常重试：数据消费者仍为 JSON，界面仍为 HTML，不由 Accept 决定。
    data = {k: v[0] for k, v in payload.items()}
    headers = {'X-CSRF-Token': created.request.headers['x-csrf-token'], 'Accept': 'text/html'}
    replay = ctx.request.post('/api/site/orders/returns', form=data, headers=headers)
    assert replay.ok and replay.json()['data']['returnNo'] == number
    headers.update({'Accept': 'application/json', 'Accept-Language': 'en-US'})
    replay = ctx.request.post(ui, form=data, headers=headers)
    assert replay.ok and replay.headers['content-type'].startswith('text/html')
    assert f'Return request submitted for review. Request: {number}; requested refund: 46.90' in replay.text()
    page.reload()
    open_order.click()
    expect(records.locator('[data-return-number]')).to_have_count(1)
    expect(records).to_contain_text(number)

    # 真实另一设备登录，再从已发布预设的动态设备行撤销，仅另一设备的会话失效。
    second = browser.new_context(ignore_https_errors=True, base_url=origin, user_agent='Order browser second device')
    session = second.request.get('/api/site/user/session')
    assert session.ok
    second_login = second.request.post('/api/site/user/login', form={'account':cfg['account'], 'password':cfg['password']},
                                       headers={'X-CSRF-Token':session.headers['x-csrf-token']})
    assert second_login.ok and second_login.json()['data']['authenticated']
    page.locator('[data-user-mode="sessions"]').click()
    devices = page.locator('[data-user-device-list]')
    second_device = devices.locator('li').filter(has_text='Order browser second device')
    expect(second_device).to_have_count(1)
    before = devices.locator('li').count()
    revoke = second_device.locator('form[data-user-flow="revoke"]')
    with page.expect_response(lambda res: res.url == origin + '/api/site/user/ui/sessions/revoke') as revoked:
        revoke.locator('[type=submit]').click()
    assert revoked.value.ok and 'hx-request' not in revoked.value.request.headers
    assert 'data-user-receipt' in revoked.value.text() and page.url == origin + cfg['/orders']
    expect(second_device).to_have_count(0)
    expect(devices.locator('li')).to_have_count(before - 1)
    assert not second.request.get('/api/site/user/session').json()['data']['authenticated']
    assert ctx.request.get('/api/site/user/session').json()['data']['authenticated']
    second.close()
    page.locator('[data-user-section="sessions"] [data-user-mode="account"]').click()

    # 正常切换同页账号：退出清除原记录，新访客只能选择自己的订单。
    page.locator('form[data-user-flow="logout"] [type=submit]').click()
    expect(page.locator('[data-orders-guest]')).to_be_visible()
    expect(records.locator('[data-return-number]')).to_have_count(0)
    sign_in(cfg['otherAccount'], cfg['otherPassword'])
    expect(open_order).to_have_count(1)
    expect(open_order).to_have_attribute('data-order-id', cfg['otherOrder'])
    open_order.click()
    apply.click()
    expect(lines).to_have_count(1)
    expect(lines.locator('[data-return-item-max]')).to_have_text('1')

    traffic = []
    page.on('request', lambda req: traffic.append(req.url) if urlsplit(req.url).path.startswith('/api/site/') else None)
    page.goto('/preview')
    expect(page.locator('[data-orders-list]')).to_contain_text('PREVIEW-')
    page.locator('[data-order-open]').click()
    apply.click()
    expect(form.locator('[data-return-select]')).to_be_disabled()
    expect(form.locator('[name=reason]')).to_be_disabled()
    expect(form.locator('[name=requestId]')).to_have_value('')
    expect(submit).to_be_disabled()
    assert not traffic and not errors, (traffic, errors)
    browser.close()
    print('已激活订单页：本人订单和明细、两条可退项、未选行不发送、失败保留输入、退两件、回执与退货记录相符、幂等重试各返回固定协议；非订单页不加载，预览无访客请求。')
