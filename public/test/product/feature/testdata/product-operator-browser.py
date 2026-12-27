"""运营者只从仪表盘操作可见链接，不自行拼产品 URL、工程 ID 或写请求。"""
import json
import os
import re
import sys
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright

fixture = json.load(sys.stdin)
origin = fixture['origin']
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME','/usr/bin/google-chrome'), args=['--no-sandbox','--disable-background-networking'])
    ctx = browser.new_context(viewport={'width':1366,'height':850}, locale='zh-CN')
    cookie, value = fixture['cookie'].split('=',1)
    ctx.add_cookies([{'name':cookie,'value':value,'url':origin,'httpOnly':True}])
    ctx.route('**/*',lambda route: route.continue_() if urlsplit(route.request.url).netloc == urlsplit(origin).netloc else route.abort())
    page = ctx.new_page()
    page.set_default_timeout(6000)
    page.goto(origin+'/admin')
    with page.expect_navigation():
        page.get_by_role('button',name='商品',exact=True).click()
    if not page.locator('#products-filter-keyword').count():
        page.locator('.subnav').get_by_role('link',name='商品管理',exact=True).click()
    # 工程切换属于列表操作栏的独立上下文表单，不能因布局类改动而跳过真实选择。
    projects = page.locator('form.page-context').filter(has=page.locator('#products-project'))
    expect(projects).to_have_count(1)
    projects.locator('.wbs-trigger').click()
    with page.expect_navigation():
        page.get_by_role('option',name=fixture['projectName'],exact=True).click()

    def assert_list_project():
        expect(page.locator('#products-project')).to_have_value(fixture['projectId'])
        expect(page.locator('form.filter-fields input[name="project"]')).to_have_value(fixture['projectId'])
        assert parse_qs(urlsplit(page.url).query).get('project') == [fixture['projectId']], page.url

    def assert_request_project(response):
        request = response.request
        raw = request.post_data or ''
        data = json.loads(raw) if 'application/json' in request.headers.get('content-type','') else {key: values[0] for key, values in parse_qs(raw).items()}
        assert data.get('projectId') == fixture['projectId'], (request.url, data.get('projectId'))

    assert_list_project()
    expect(page.get_by_text('还没有商品',exact=True)).to_be_visible()
    saved, failures = {}, []

    def find_and_edit(name):
        page.get_by_role('link',name=re.compile('返回列表')).click()
        assert_list_project()
        page.get_by_placeholder('商品名称',exact=True).fill(name)
        page.get_by_placeholder('商品名称',exact=True).press('Enter')
        row = page.get_by_role('row').filter(has=page.get_by_role('link',name=name,exact=True))
        expect(row).to_have_count(1)
        expect(row.get_by_text('草稿',exact=True)).to_be_visible()
        row.get_by_role('link',name='编辑',exact=True).click()
        expect(page.locator('#product-edit-name')).to_have_value(name)
        expect(page.locator('#product-edit-main input[name="projectId"]')).to_have_value(fixture['projectId'])

    for section, name in [('.empty-actions','青瓷材料包空态'), ('.list-card-actions','青瓷材料包页首')]:
        entry = page.locator(section).get_by_role('link',name=re.compile('新建商品'))
        expect(entry).to_be_visible()
        with page.expect_navigation() as opened:
            entry.click()
        if opened.value.status != 200 or not page.locator('[data-product-create-form]').is_visible():
            # 失败也核对第二个真实按钮，而不是从一个 404 推测两个入口。
            failures.append((section,opened.value.status,page.locator('h1').all_inner_texts()))
            page.go_back()
            continue
        form = page.locator('[data-product-create-form]')
        expect(form.locator('input[name="projectId"]')).to_have_value(fixture['projectId'])
        form.get_by_placeholder('商品名称',exact=True).fill(name)
        warehouse_link = form.get_by_role('link',name='仓库管理',exact=True)
        if section == '.empty-actions':
            # 新工程还没有默认仓；从产品表单进入本工程的正常建仓 UI，原页保留已填草稿。
            expect(warehouse_link).to_be_visible()
            with ctx.expect_page() as opened_tab:
                warehouse_link.click()
            warehouses = opened_tab.value
            warehouses.locator('.list-card-actions').get_by_role('button',name=re.compile('新建仓库')).click()
            wh_form = warehouses.locator('form:visible').filter(has=warehouses.locator('input[name=code]'))
            wh_form.locator('[name=code]').fill('QA')
            wh_form.locator('[name=name]').fill('运营首仓')
            wh_form.get_by_role('checkbox',name=re.compile('设为默认仓')).check()
            with warehouses.expect_response(lambda r: urlsplit(r.url).path=='/admin/inventory/warehouse/create' and r.request.method=='POST') as created_wh:
                wh_form.get_by_role('button',name='新建仓库',exact=True).click()
            assert created_wh.value.ok, ('默认仓设置',created_wh.value.status)
            expect(warehouses.get_by_role('row').filter(has_text='运营首仓')).to_be_visible()
            warehouses.close()
            expect(form.get_by_placeholder('商品名称',exact=True)).to_have_value(name)
        else:
            expect(warehouse_link).to_have_count(0)
        with page.expect_response(lambda r: urlsplit(r.url).path=='/api/product/create' and r.request.method=='POST') as created:
            form.get_by_role('button',name='新建商品',exact=True).click()
        assert created.value.ok, (section,created.value.status,form.locator('[data-write-status]').inner_text())
        assert_request_project(created.value)
        expect(page.get_by_role('heading',name=re.compile('编辑商品.*'+name))).to_be_visible()
        find_and_edit(name)
        subtitle = name+'已核对'
        page.get_by_label('副标题',exact=True).fill(subtitle)
        with page.expect_response(lambda r: urlsplit(r.url).path=='/api/product/update' and r.request.method=='POST') as updated:
            page.locator('#product-edit-main').get_by_role('button',name='保存',exact=True).click()
        assert updated.value.ok, (section,updated.value.status)
        assert_request_project(updated.value)
        assert updated.value.headers.get('x-ui-action') == '1'
        expect(page.locator('.wb-toast.is-success[role=status]')).to_be_visible()
        expect(page.locator('#product-edit-result')).to_be_empty()
        find_and_edit(name)
        expect(page.get_by_label('副标题',exact=True)).to_have_value(subtitle)
        saved[name] = subtitle
        page.get_by_role('link',name=re.compile('返回列表')).click()
        assert_list_project()
    assert not failures, failures
    print(json.dumps(saved))
    browser.close()
