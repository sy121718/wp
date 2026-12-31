"""真实装配中的库存/客户迁移验收；不替换响应，不合成成功 DOM。"""
import json
import os
import re
import sys
from collections import Counter
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit

from playwright.sync_api import expect, sync_playwright

fixture = json.load(sys.stdin)
origin = fixture['origin']
evidence = Path(fixture['evidenceDir']) if fixture.get('evidenceDir') else None
if evidence:
    evidence.mkdir(parents=True, exist_ok=True)
requests, scenarios, blockers = [], [], []


def cookie_context(browser, cookie):
    ctx = browser.new_context(viewport={'width': 1440, 'height': 1000}, locale='zh-CN')
    key, value = cookie.split('=', 1)
    ctx.add_cookies([{'name': key, 'value': value, 'url': origin, 'httpOnly': True}])
    ctx.route('**/*', lambda route: route.continue_() if urlsplit(route.request.url).netloc == urlsplit(origin).netloc else route.abort())
    return ctx


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox', '--disable-background-networking'])
    ctx = cookie_context(browser, fixture['cookie'])
    page = ctx.new_page()
    page.set_default_timeout(10000)

    def record(response):
        path = urlsplit(response.url).path
        if path.startswith(('/admin/', '/api/')):
            payload = response.request.post_data or ''
            payload = re.sub(r'(^|&)csrf_token=[^&]*', r'\1csrf_token=REDACTED', payload)
            requests.append({'method': response.request.method, 'url': response.url.replace(origin, ''), 'status': response.status,
                             'payload': payload, 'contentType': response.headers.get('content-type', ''),
                             'action': response.headers.get('x-ui-action', '')})

    page.on('response', record)

    def goto(path):
        res = page.goto(origin + path)
        assert res and res.status == 200, (path, res.status if res else None)
        page.wait_for_load_state('networkidle')

    def submit(form, path, expected=200, confirm=False):
        before = len([r for r in requests if r['method'] == 'POST' and urlsplit(r['url']).path == path])
        with page.expect_response(lambda r: urlsplit(r.url).path == path and r.request.method == 'POST') as pending:
            form.locator('button[type="submit"]').last.click()
            if confirm:
                page.locator('dialog.wb-confirm[open] .wb-confirm-ok').click()
        response = pending.value
        assert (response.status >= 400 if expected is None else response.status == expected), (path, response.status, response.text()[:500])
        page.wait_for_load_state('networkidle')
        after = len([r for r in requests if r['method'] == 'POST' and urlsplit(r['url']).path == path])
        assert after - before == 1, (path, before, after)
        return response

    def drawer(form_id):
        form = page.locator('#' + form_id)
        expect(form).to_be_visible()
        return form

    def choose_attachment(form):
        form.locator('[data-attach-add]').click()
        cell = page.locator('.media-pick-mask:visible .media-pick-cell').filter(has=page.locator('img[alt="浏览器调拨凭证.svg"]'))
        expect(cell).to_have_count(1)
        cell.click()
        page.locator('.media-pick-mask:visible [data-pick-confirm]').click()
        expect(form.locator('input[name="attachmentIds"]')).to_have_value(str(fixture['attachmentId']))

    try:
        # 仓库：首次抽屉、后端业务拒绝留值、修正重试、动态重开以及 Sellable 回读。
        goto('/admin/inventory/warehouses?' + urlencode({'project': fixture['projectId']}))
        page.locator('.list-card-actions').get_by_role('button', name=re.compile('新建仓库')).click()
        form = drawer('warehouse-new-form')
        form.locator('[name="code"]').fill('SRC')
        form.locator('[name="name"]').fill('浏览器新增仓')
        submit(form, '/admin/inventory/warehouse/create', 409)
        expect(form).to_be_visible()
        expect(form.locator('[name="name"]')).to_have_value('浏览器新增仓')
        expect(form.locator('[data-write-status]')).to_be_visible()
        form.locator('[name="code"]').fill('BQA')
        expect(form.locator('[name="sellable"]')).to_be_checked()
        submit(form, '/admin/inventory/warehouse/create')
        expect(form).not_to_be_visible()
        row = page.get_by_role('row').filter(has_text='浏览器新增仓')
        expect(row).to_have_count(1)
        row.get_by_role('button', name='编辑', exact=True).click()
        form = drawer('warehouse-edit-form')
        expect(form.locator('[name="sellable"]')).to_be_checked()
        form.locator('[name="sellable"]').uncheck()
        submit(form, '/admin/inventory/warehouse/update')
        expect(form).not_to_be_visible()
        page.get_by_role('row').filter(has_text='浏览器新增仓').get_by_role('button', name='编辑', exact=True).click()
        form = drawer('warehouse-edit-form')
        expect(form.locator('[name="sellable"]')).not_to_be_checked()
        form.get_by_role('button', name='取消', exact=True).click()
        scenarios.append('warehouse-create-failure-retry-edit-sellable-reopen')

        # SKU：篡改为另一个真实工程，实际服务端拒绝；同一抽屉留值后修正重试。
        goto('/admin/inventory/skus?' + urlencode({'project': fixture['projectId'], 'warehouseId': fixture['fromId']}))
        row = page.get_by_role('row').filter(has_text='BROWSER-SKU')
        row.get_by_role('button', name='编辑', exact=True).click()
        form = drawer('stock-sku-edit-form')
        form.locator('[name="name"]').fill('浏览器库存已编辑')

        form.locator('input[name="projectId"]').evaluate('(el, value) => { el.value = value; }', fixture['foreignProjectId'])
        response = submit(form, '/admin/inventory/stock/update', 404)
        assert 'SQLSTATE' not in response.text()
        expect(form).to_be_visible()
        expect(form.locator('[name="name"]')).to_have_value('浏览器库存已编辑')
        check = ctx.new_page()
        check.on('response', record)
        check.goto(origin + '/admin/inventory/skus?' + urlencode({'project': fixture['projectId'], 'warehouseId': fixture['fromId']}))
        check.get_by_role('row').filter(has_text='BROWSER-SKU').get_by_role('button', name='编辑', exact=True).click()
        expect(check.locator('#stock-sku-edit-form [name="name"]')).to_have_value('浏览器库存货品')
        check.close()
        form.locator('input[name="projectId"]').evaluate('(el, value) => { el.value = value; }', fixture['projectId'])
        submit(form, '/admin/inventory/stock/update')
        expect(form).not_to_be_visible()
        page.get_by_role('row').filter(has_text='BROWSER-SKU').get_by_role('button', name='编辑', exact=True).click()
        form = drawer('stock-sku-edit-form')
        expect(form.locator('[name="name"]')).to_have_value('浏览器库存已编辑')
        form.get_by_role('button', name='取消', exact=True).click()
        scenarios.append('sku-foreign-project-failure-retained-retry-reopen')

        # 调拨：四个独立动作入口；缺凭证失败，媒体库选取后重试，成功后刷新状态。
        goto('/admin/inventory/transfers?' + urlencode({'projectId': fixture['projectId']}))
        row = page.get_by_role('row').filter(has_text=fixture['transferNo'])
        row.get_by_role('button', name='同意', exact=True).click()
        form = drawer('tr-approve-form')
        form.locator('[name="remark"]').fill('浏览器审批')
        submit(form, '/api/inventory/transfer/approve')
        expect(form).not_to_be_visible()
        row = page.get_by_role('row').filter(has_text=fixture['transferNo'])
        row.get_by_role('button', name='出货', exact=True).click()
        form = drawer('tr-ship-form')
        form.locator('[name="remark"]').fill('浏览器发货留值')
        submit(form, '/api/inventory/transfer/ship', 400)
        expect(form).to_be_visible()
        expect(form.locator('[name="remark"]')).to_have_value('浏览器发货留值')
        choose_attachment(form)
        submit(form, '/api/inventory/transfer/ship')
        expect(form).not_to_be_visible()
        row = page.get_by_role('row').filter(has_text=fixture['transferNo'])
        row.get_by_role('button', name='签收', exact=True).click()
        form = drawer('tr-receive-form')
        form.locator('[name="remark"]').fill('浏览器签收留值')
        submit(form, '/api/inventory/transfer/receive', 400)
        expect(form).to_be_visible()
        expect(form.locator('[name="remark"]')).to_have_value('浏览器签收留值')
        choose_attachment(form)
        submit(form, '/api/inventory/transfer/receive')
        expect(form).not_to_be_visible()
        expect(page.get_by_role('row').filter(has_text=fixture['transferNo']).get_by_text('已完成', exact=True)).to_be_visible()
        row = page.get_by_role('row').filter(has_text=fixture['rejectNo'])
        row.get_by_role('button', name='驳回', exact=True).click()
        form = page.locator('[data-drawer-body] form').filter(has=page.locator('[name="reason"]'))
        expect(form).to_be_visible()
        form.locator('[name="reason"]').fill('浏览器驳回原因')
        submit(form, '/api/inventory/transfer/reject')
        expect(form).not_to_be_visible()
        expect(page.get_by_role('row').filter(has_text=fixture['rejectNo'])).to_contain_text('浏览器驳回原因')
        scenarios.append('transfer-approve-ship-receive-reject-voucher-failure-retry')

        # 客户概览首次不预取 RFM；页签重复进入不重复加载，重新挂载只再请求一次。
        overview = '/admin/customers/overview?' + urlencode({'project': fixture['projectId']})
        before = len([r for r in requests if urlsplit(r['url']).path == '/admin/customers/overview/rfm'])
        goto(overview)
        assert len([r for r in requests if urlsplit(r['url']).path == '/admin/customers/overview/rfm']) == before
        with page.expect_response(lambda r: urlsplit(r.url).path == '/admin/customers/overview/rfm') as rfm:
            page.get_by_role('tab', name='RFM 分层', exact=True).click()
        assert rfm.value.status == 200
        assert parse_qs(urlsplit(rfm.value.url).query)['project'] == [fixture['projectId']]
        expect(page.locator('#co-rfm-widget')).not_to_contain_text('加载失败')
        page.get_by_role('tab', name='新老客户', exact=True).click()
        page.get_by_role('tab', name='RFM 分层', exact=True).click()
        page.wait_for_load_state('networkidle')
        assert len([r for r in requests if urlsplit(r['url']).path == '/admin/customers/overview/rfm']) == before + 1
        page.reload()
        with page.expect_response(lambda r: urlsplit(r.url).path == '/admin/customers/overview/rfm'):
            page.get_by_role('tab', name='RFM 分层', exact=True).click()
        assert len([r for r in requests if urlsplit(r['url']).path == '/admin/customers/overview/rfm']) == before + 2
        for path in ['/admin/customers/cohort', '/admin/customers/activity']:
            goto(path + '?' + urlencode({'project': fixture['projectId']}))
            expect(page.locator('main')).to_be_visible()
            assert 'SQLSTATE' not in page.locator('main').inner_text()
            with page.expect_navigation():
                page.locator('a[data-filter-reset]').click()
            if parse_qs(urlsplit(page.url).query).get('project') != [fixture['projectId']]:
                blockers.append({'operation': path + '重置筛选保持工程', 'actualUrl': page.url.replace(origin, '')})
        scenarios.append('customer-overview-cohort-activity-rfm-lazy-remount')

        # 客户批量状态与解锁：真实勾选、确认、失败保留选择、修正重试和刷新回读。
        customers_path = '/admin/customers?' + urlencode({'project': fixture['projectId'], 'keyword': 'browser-customer'})
        goto(customers_path)

        def customer_row():
            return page.get_by_role('row').filter(has_text='browser-customer@example.com')

        customer_row().locator('input[type="checkbox"]').check()
        bulk = page.locator('#customers-bulk-form')

        bulk.evaluate('''form => {
          const selected = document.querySelector('input[type=checkbox][form="customers-bulk-form"][name]');
          const extra = document.createElement('input'); extra.type='hidden'; extra.id='negative-missing-customer';
          extra.name=selected.name; extra.value='999999999'; form.append(extra);
        }''')
        with page.expect_response(lambda r: urlsplit(r.url).path == '/api/customer/bulk-status') as rejected:
            bulk.get_by_role('button', name='批量停用', exact=True).click()
            page.locator('dialog.wb-confirm[open] .wb-confirm-ok').click()
        assert rejected.value.status >= 400, (rejected.value.status, rejected.value.text())
        expect(customer_row().locator('input[type="checkbox"]')).to_be_checked()
        bulk.locator('#negative-missing-customer').evaluate('el => el.remove()')
        for label in ['批量停用', '批量启用', '批量解除锁定']:
            if not customer_row().locator('input[type="checkbox"]').is_checked():
                customer_row().locator('input[type="checkbox"]').check()
            path = '/api/customer/bulk-unlock' if label == '批量解除锁定' else '/api/customer/bulk-status'
            before_count = len([r for r in requests if r['method'] == 'POST' and urlsplit(r['url']).path == path])
            with page.expect_response(lambda r: urlsplit(r.url).path == path and r.request.method == 'POST') as done:
                page.locator('#customers-bulk-form').get_by_role('button', name=label, exact=True).click()
                page.locator('dialog.wb-confirm[open] .wb-confirm-ok').click()
            assert done.value.status == 200, (label, done.value.status, done.value.text()[:500])
            page.wait_for_load_state('networkidle')
            assert len([r for r in requests if r['method'] == 'POST' and urlsplit(r['url']).path == path]) == before_count + 1
            expect(customer_row()).to_have_count(1)
        page.reload()
        expect(customer_row()).not_to_contain_text('已锁定')
        scenarios.append('customer-bulk-status-atomic-failure-retry-enable-unlock')

        # 无角色的真实管理员会话：页面和写入口均必须拒绝，不借用超级管理员能力。
        limited = cookie_context(browser, fixture['limitedCookie'])
        denied_page = limited.new_page()
        denied_page.on('response', record)
        for path in ['/admin/inventory/warehouses', '/admin/customers/overview']:
            res = denied_page.goto(origin + path)
            assert res and res.status == 403, (path, res.status if res else None)
        denied = denied_page.evaluate('''async f => {
          const res = await fetch('/api/customer/bulk-status', {method:'POST', credentials:'same-origin', headers:{'Content-Type':'application/x-www-form-urlencoded','X-CSRF-Token':f.limitedCSRF,'X-UI-Action':'1'}, body:new URLSearchParams({ids:String(f.customerId),status:'0'})});
          return {status:res.status,body:await res.text()};
        }''', fixture)
        assert denied['status'] == 403, denied
        scenarios.append('limited-admin-pages-and-write-forbidden')
        if evidence:
            page.screenshot(path=str(evidence / 'inventory-customer-final.png'), full_page=True)
        assert not blockers, blockers
    except Exception:
        if evidence:
            page.screenshot(path=str(evidence / 'inventory-customer-failure.png'), full_page=True)
            (evidence / 'failure-page.html').write_text(page.content())
        raise
    finally:
        if evidence:
            (evidence / 'network.json').write_text(json.dumps(requests, ensure_ascii=False, indent=2))
            (evidence / 'scenarios.json').write_text(json.dumps(scenarios, ensure_ascii=False, indent=2))
            (evidence / 'blockers.json').write_text(json.dumps(blockers, ensure_ascii=False, indent=2))
    print(json.dumps({'scenarios': scenarios, 'requestCounts': dict(Counter((r['method'] + ' ' + urlsplit(r['url']).path) for r in requests))}, ensure_ascii=False))
    browser.close()
