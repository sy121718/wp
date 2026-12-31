"""仅操作测试origin的真实分类法页面；请求、回执和DOM证据不含会话cookie。"""
import json
import os
import re
import sys
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit

from playwright.sync_api import expect, sync_playwright

fixture = json.load(sys.stdin)
origin, pid = fixture['origin'], fixture['projectId']
report = {'requests': [], 'responses': [], 'dom': [], 'edited': {}, 'errors': []}
evidence = Path(fixture['evidenceDir']) if fixture.get('evidenceDir') else None


def save():
    if evidence:
        evidence.mkdir(parents=True, exist_ok=True)
        (evidence / 'taxonomy-browser.json').write_text(json.dumps(report, ensure_ascii=False, indent=2))


try:
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox', '--disable-background-networking'])
        ctx = browser.new_context(viewport={'width': 1440, 'height': 1000}, locale='zh-CN')
        cookie, value = fixture['cookie'].split('=', 1)
        ctx.add_cookies([{'name': cookie, 'value': value, 'url': origin, 'httpOnly': True}])
        ctx.route('**/*', lambda route: route.continue_() if urlsplit(route.request.url).netloc == urlsplit(origin).netloc else route.abort())
        page = ctx.new_page()
        page.set_default_timeout(8000)
        page.on('pageerror', lambda error: report['errors'].append(str(error)))

        def record_request(request):
            path = urlsplit(request.url).path
            if path.startswith('/api/product/') or path.startswith('/admin/product-'):
                raw = request.post_data
                payload = None
                if raw:
                    payload = json.loads(raw) if 'application/json' in request.headers.get('content-type', '') else {k: vs[0] for k, vs in parse_qs(raw, keep_blank_values=True).items()}
                    for key in list(payload):
                        if 'csrf' in key.lower():
                            payload[key] = '<redacted>'
                report['requests'].append({'method': request.method, 'url': request.url.replace(origin, ''), 'encoding': request.headers.get('content-type'), 'payload': payload})

        page.on('request', record_request)

        def record_response(response):
            path = urlsplit(response.url).path
            if path.startswith('/api/product/') or path.startswith('/admin/product-'):
                record = {'method': response.request.method, 'url': response.url.replace(origin, ''), 'status': response.status, 'action': response.headers.get('x-ui-action')}
                if response.request.method == 'POST':
                    record['body'] = response.text()
                report['responses'].append(record)

        page.on('response', record_response)

        def wait_page():
            page.wait_for_load_state('networkidle')

        def submit(form, kind, action, success=True):
            endpoint = '/api/product/' + kind + '/' + action
            before = sum(r['method'] == 'POST' and urlsplit(r['url']).path == endpoint for r in report['requests'])
            with page.expect_response(lambda r: urlsplit(r.url).path == endpoint and r.request.method == 'POST') as received:
                form.locator('button[type=submit]:visible').first.click()
            response = received.value
            assert response.ok == success, (endpoint, response.status, response.text())
            raw = response.request.post_data or ''
            payload = json.loads(raw) if 'application/json' in response.request.headers.get('content-type', '') else {k: vs[0] for k, vs in parse_qs(raw, keep_blank_values=True).items()}
            assert payload.get('projectId') == pid, payload
            assert bool(payload.get('id')) == (action == 'update'), payload
            after = sum(r['method'] == 'POST' and urlsplit(r['url']).path == endpoint for r in report['requests'])
            assert after - before == 1, ('重复写请求', endpoint, after - before)
            assert response.headers.get('x-ui-action') == '1', (endpoint, response.headers)
            return response

        plural = {'category': 'categories', 'brand': 'brands', 'attribute': 'attributes', 'tag': 'tags'}
        for kind, collection in plural.items():
            list_path = '/admin/product-' + collection
            list_url = origin + list_path + '?' + urlencode({'project': pid})
            page.goto(list_url)
            wait_page()
            expect(page.locator('form.filter-fields input[name=project]')).to_have_value(pid)
            context_form = page.locator('form.page-context')
            expect(context_form).to_have_count(1)
            # 使用增强下拉的实际可见选项切换工程，再回到原工程。
            for name, selected in [('分类法隔离工程', fixture['secondaryId']), ('商品分类法验收工程', pid)]:
                context_form.locator('.wbs-trigger').click()
                with page.expect_navigation():
                    page.get_by_role('option', name=name, exact=True).click()
                wait_page()
                assert parse_qs(urlsplit(page.url).query).get('project') == [selected], page.url
                expect(page.locator('form.filter-fields input[name=project]')).to_have_value(selected)
            # 由页面真实新建按钮取得URL，整页验证时去掉drawer开关。
            new_button = page.locator('button[data-drawer-src*="/new"]').first
            expect(new_button).to_be_visible()
            drawer_src = new_button.get_attribute('data-drawer-src')
            parsed = urlsplit(drawer_src)
            query = parse_qs(parsed.query)
            query.pop('drawer', None)
            new_url = origin + parsed.path + '?' + urlencode({k: vs[0] for k, vs in query.items()})
            page.goto(new_url)
            wait_page()
            form = page.locator('form[action="/api/product/' + kind + '/create"]')
            expect(form).to_be_visible()
            expect(form.locator('input[name=id]')).to_have_count(0)
            name = '迁移整页-' + kind
            form.locator('input[name=name]').fill(name)
            key_field = 'key' if kind == 'attribute' else 'slug'
            form.locator('[name=' + key_field + ']').fill('existing-' + kind)
            original_url = page.url
            submit(form, kind, 'create', success=False)
            expect(form.locator('[name=name]')).to_have_value(name)
            assert page.url == original_url, ('失败发生跳转', kind)
            report['dom'].append({'operation': kind + '/new/failure', 'name': form.locator('[name=name]').input_value(), 'url': page.url.replace(origin, '')})
            form.locator('[name=' + key_field + ']').fill('migration-' + kind)
            if kind == 'attribute':
                for key, label in [('red', '红'), ('blue', '蓝')]:
                    form.locator('[data-attribute-add]').click()
                    row = form.locator('[data-attribute-value-list] [data-attribute-value-row]').last
                    row.locator('[data-attribute-field=key]').fill(key)
                    row.locator('[data-attribute-field=label]').fill(label)
            if kind == 'category':
                before_search = sum(urlsplit(r['url']).path == '/api/product/category/parents' for r in report['requests'])
                with page.expect_response(lambda r: urlsplit(r.url).path == '/api/product/category/parents') as parents:
                    form.locator('[data-category-parent-search]').fill('已有')
                assert parents.value.ok
                form.locator('[data-category-parent-choice]').first.click()
                after_search = sum(urlsplit(r['url']).path == '/api/product/category/parents' for r in report['requests'])
                assert after_search - before_search == 1, '父级搜索重复绑定'
                assert form.locator('[name=parentId]').input_value()
            submit(form, kind, 'create')
            page.goto(list_url)
            wait_page()
            row = page.get_by_role('row').filter(has_text=name)
            expect(row).to_have_count(1)
            # 已修复的品牌/标签标题必须进入真实edit；其余走现有编辑按钮。
            edit = row.locator('a.row-title-link') if kind in ('brand', 'tag') else row.get_by_role('link', name='编辑', exact=True)
            edit_href = edit.get_attribute('href')
            assert urlsplit(edit_href).path == list_path + '/edit', edit_href
            with page.expect_navigation():
                edit.click()
            wait_page()
            form = page.locator('form[action="/api/product/' + kind + '/update"]')
            expect(form.locator('[name=name]')).to_have_value(name)
            entity = form.locator('[name=id]').input_value()
            edited = name + '-已回读'
            form.locator('[name=name]').fill(edited)
            if kind == 'tag':
                form.locator('#tag-kind').select_option('rule')
                form.locator('#tag-rule-type').select_option('new_arrival')
                form.locator('#tag-days').fill('7')
            submit(form, kind, 'update')
            page.reload()
            wait_page()
            form = page.locator('form[action="/api/product/' + kind + '/update"]')
            expect(form.locator('[name=name]')).to_have_value(edited)
            if kind == 'tag':
                expect(form.locator('#tag-kind')).to_have_value('rule')
                expect(form.locator('#tag-days')).to_have_value('7')
            report['edited'][kind] = edited
            report['dom'].append({'operation': kind + '/edit/reload', 'id': entity, 'name': edited, 'url': page.url.replace(origin, '')})
            # 跨工程实体在同一工程编辑入口必须由服务端拒绝。
            response = page.request.get(origin + list_path + '/edit?' + urlencode({'project': pid, 'id': fixture['foreign'][kind]}))
            assert response.status == 404, ('跨工程实体', kind, response.status)
            report['responses'].append({'method': 'GET', 'url': list_path + '/edit?project=primary&id=foreign', 'status': response.status})
            # 新建抽屉关闭后重开，在真实动态插入DOM上仅发一个写请求。
            page.goto(list_url)
            wait_page()
            for attempt in range(2):
                page.locator('button[data-drawer-src*="/new"]').first.click()
                drawer = page.locator('[data-drawer]:visible').last
                drawer_form = drawer.locator('form[action="/api/product/' + kind + '/create"]')
                expect(drawer_form).to_be_visible()
                expect(drawer_form.locator('[name=id]')).to_have_count(0)
                if attempt == 0:
                    drawer.locator('[data-drawer-close]').first.click()
                    expect(drawer).not_to_be_visible()
                    continue
                wait_page()
                drawer_form.locator('[name=name]').fill('迁移抽屉-' + kind)
                drawer_form.locator('[name=' + key_field + ']').fill('migration-drawer-' + kind)
                if kind == 'category':
                    before_search = sum(urlsplit(r['url']).path == '/api/product/category/parents' for r in report['requests'])
                    with page.expect_response(lambda r: urlsplit(r.url).path == '/api/product/category/parents'):
                        drawer_form.locator('[data-category-parent-search]').fill('已有')
                    expect(drawer_form.locator('[data-category-parent-choice]')).to_have_count(1)
                    after_search = sum(urlsplit(r['url']).path == '/api/product/category/parents' for r in report['requests'])
                    assert after_search - before_search == 1, '抽屉重挂后父级搜索重复绑定'
                submit(drawer_form, kind, 'create')
                expect(page.locator('[data-drawer]:visible')).to_have_count(0)
                expect(page.get_by_role('row').filter(has_text='迁移抽屉-' + kind)).to_have_count(1)
            # 筛选与分页继续携带工程，不能回落到首工程。
            search = page.locator('form.filter-fields input[type=search]')
            search.fill('迁移')
            with page.expect_navigation():
                search.press('Enter')
            wait_page()
            assert parse_qs(urlsplit(page.url).query).get('project') == [pid]
            if kind == 'category':
                expect(page.locator('tr[data-category-ancestor]').filter(has_text='已有分类')).to_have_count(1)
                expect(page.locator('tr[data-category-match]').filter(has_text=edited)).to_have_count(1)
            else:
                expect(page.get_by_role('row').filter(has_text='已有')).to_have_count(0)
            page.goto(origin + list_path + '?' + urlencode({'project': pid, 'size': '1'}))
            wait_page()
            next_link = page.locator('a[href*="page=2"]').first
            expect(next_link).to_be_visible()
            with page.expect_navigation():
                next_link.click()
            wait_page()
            assert parse_qs(urlsplit(page.url).query).get('project') == [pid]
            report['dom'].append({'operation': kind + '/list/filter-pagination-project', 'url': page.url.replace(origin, '')})
            save()
        # 582576c72 的选项转发精简仍须由实际定价页面消费相同规则和尾数选项。
        page.goto(origin + '/admin/product-pricing?' + urlencode({'project': pid}))
        wait_page()
        rules = page.locator('select[name=ruleType] option').evaluate_all('(nodes) => nodes.map(node => node.value)')
        roundings = page.locator('select[name=rounding] option').evaluate_all('(nodes) => nodes.map(node => node.value)')
        assert rules == ['cost_multiple', 'cost_markup', 'target_margin', 'fixed_price'], rules
        assert roundings == ['none', 'integer', 'end_9', 'end_99'], roundings
        report['dom'].append({'operation': 'pricing/options', 'rules': rules, 'roundings': roundings})
        # 故障注入作用于本隔离服务真实GORM读取，不能把读取失败伪装成空筛选。
        for fault in ['product_categories', 'product_brands', 'product_tags']:
            page.set_extra_http_headers({'X-Pricing-Test-Failure': fault})
            response = page.goto(origin + '/admin/product-pricing?' + urlencode({'project': pid}))
            wait_page()
            assert response.status == 500, (fault, response.status)
            expect(page.locator('[data-pricing-form]')).to_have_count(0)
            visible = page.locator('body').inner_text()
            assert 'private pricing' not in visible and 'SQLSTATE' not in visible, visible
            assert not [r for r in report['requests'] if r['method'] == 'POST' and '/api/product/pricing/' in r['url']]
            report['dom'].append({'operation': 'pricing/read-failure', 'fault': fault, 'status': response.status, 'partialForm': False})
            page.set_extra_http_headers({})
            recovered = page.reload()
            wait_page()
            assert recovered.status == 200, (fault, recovered.status)
            expect(page.locator('[data-pricing-form]')).to_have_count(1)
            expect(page.locator('[data-pricing-form] [name=projectId]')).to_have_value(pid)
            report['dom'].append({'operation': 'pricing/recovered', 'fault': fault, 'status': recovered.status, 'project': pid})
            save()
        # 无会话的独立浏览器上下文不能访问受保护后台列表。
        anonymous = browser.new_context()
        denied = anonymous.request.get(origin + '/admin/product-brands?' + urlencode({'project': pid}), max_redirects=0)
        assert denied.status in (302, 303, 401, 403), denied.status
        report['responses'].append({'method': 'GET', 'url': '/admin/product-brands?anonymous=1', 'status': denied.status})
        anonymous.close()
        assert not report['errors'], report['errors']
        if evidence:
            page.screenshot(path=str(evidence / 'taxonomy-final.png'), full_page=True)
        browser.close()
    save()
    print(json.dumps({'edited': report['edited']}, ensure_ascii=False))
except Exception:
    save()
    raise
