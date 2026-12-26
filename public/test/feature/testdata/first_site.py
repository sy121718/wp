"""空站店主：只点后台真实控件，桌面与手机分别从新会话开始。"""
import json
import os
import sys
from urllib.parse import parse_qs, urlsplit
from playwright.sync_api import expect, sync_playwright

cfg = json.load(sys.stdin)
width, origin = cfg['width'], cfg['origin']
assert urlsplit(origin).hostname == '127.0.0.1'
mobile = width < 600
name, path = f'青巷工作室 {width}', f'/pottery-{width}'

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox'])
    def session():
        ctx = browser.new_context(base_url=origin, locale='zh-CN', viewport={'width':width,'height':800},
                                  has_touch=mobile, is_mobile=mobile, service_workers='block')
        ctx.route(lambda url: url.startswith(('https://','http://')) and not url.startswith(origin + '/'), lambda r: r.abort())
        key, value = cfg['cookie'].split('=',1)
        ctx.add_cookies([{'name':key,'value':value,'url':origin,'httpOnly':True}])
        return ctx
    cost = {'clicks': 0, 'inputs': 0, 'writes': 0, 'documents': 0}
    def count_request(req):
        if req.method == 'POST' and urlsplit(req.url).path in ('/admin/projects/create', '/admin/pages/create'):
            cost['writes'] += 1
    def count_document(response):
        # 抽屉开关也会改历史记录，不能把同文档的地址变更当作整页加载。
        if response.request.resource_type == 'document' and response.frame == page.main_frame:
            cost['documents'] += 1
    def click(el):
        cost['clicks'] += 1
        (el.tap if mobile else el.click)()
    def fill(el, value):
        cost['inputs'] += 1
        el.fill(value)
    def submit(form, endpoint, status):
        with page.expect_response(lambda r: urlsplit(r.url).path == endpoint and r.request.method == 'POST') as pending:
            click(form.locator('[type=submit]'))
        response = pending.value
        assert response.status == status, (endpoint, response.status)
        assert response.headers['content-type'].startswith('text/html') and 'hx-request' not in response.request.headers
        assert not {'location','hx-redirect','hx-location','hx-refresh'} & response.headers.keys()
    ctx = session(); page = ctx.new_page(); page.set_default_timeout(5000)
    page.on('request', count_request)
    page.on('response', count_document)
    resp = page.goto('/admin/pages')
    assert resp.ok, ('页面管理', resp.status)
    if cfg['phase'] == 'create':
        expect(page.get_by_role('alert').filter(has_text='上一次操作未完成')).to_have_count(0)
        expect(page.get_by_text('请求参数无效', exact=False)).to_have_count(0)
        click(page.locator('main .empty-actions').get_by_role('link', name='创建工程'))
        form = page.locator('#project-new-form')
        fill(form.locator('[name=name]'), '   ')
        submit(form, '/admin/projects/create', 400)
        expect(form.locator('[data-write-status] [role=alert]')).to_contain_text('名称')
        expect(form.locator('[name=name]')).to_have_value('   ')
        fill(form.locator('[name=name]'), name)
        submit(form, '/admin/projects/create', 200)
        expect(form.locator('[data-write-result]')).to_contain_text(name)
        first = form.get_by_role('link', name='创建第一页')
        project_id = parse_qs(urlsplit(first.get_attribute('href')).query)['project'][0]
        click(first)
        form = page.locator('#page-new-form')
        expect(form.locator('[name=projectId]')).to_have_value(project_id)
        fill(form.locator('[name=draftPath]'), '   ')
        submit(form, '/admin/pages/create', 400)
        expect(form.locator('[data-write-status] [role=alert]')).to_contain_text('路径')
        expect(form.locator('[name=draftPath]')).to_have_value('   ')
        fill(form.locator('[name=draftPath]'), path)
        submit(form, '/admin/pages/create', 200)
        # 页面创建成功用 HTML 片段替换表单本身，失败才保留原表单和错误区。
        expect(form).to_have_count(0)
        created = page.get_by_role('main').locator('section').filter(
            has=page.get_by_role('status').filter(has_text=path))
        expect(created.get_by_role('status')).to_be_visible()
        edit = created.get_by_role('link', name='编辑刚建的页面', exact=True)
        target = urlsplit(edit.get_attribute('href'))
        assert target.path == '/workbench'
        page_id = parse_qs(target.query)['id'][0]
        click(edit)
        expect(page.locator('.wb-document-name')).to_contain_text(path)
        meta = json.loads(page.locator('#wb-meta').text_content())
        assert (meta['pageId'], meta['projectId'], meta['draftPath']) == (page_id, project_id, path)
        # 通过实际工作台的预览链接验证预览只读，不发布数据。
        preview_link = page.locator('#wb-preview-link')
        with ctx.expect_page() as opened:
            click(preview_link)
        preview = opened.value
        expect(preview.locator('meta[name=site-preview-mode]')).to_have_attribute('content','readonly')
        print(json.dumps({'projectID':project_id,'projectName':name,'pageID':page_id,'path':path}))
    else:
        # 第一段完成后重新登录的会话，没有旧抽屉或工作台的内存状态。
        page_id, project_id = cfg['pageID'], cfg['projectID']
        row = page.get_by_role('row').filter(has_text=path)
        expect(row).to_have_count(1)
        click(page.locator('button[data-drawer-open][data-drawer-src^="/admin/pages/new-drawer"]'))
        duplicate = page.locator('#page-new-drawer-form')
        fill(duplicate.locator('[name=draftPath]'), path)
        submit(duplicate, '/admin/pages/create', 409)
        expect(duplicate.locator('[data-write-status] [role=alert]')).to_contain_text('已被占用')
        expect(duplicate.locator('[name=draftPath]')).to_have_value(path)
        click(duplicate.locator('[data-drawer-close]'))
        click(row.get_by_role('link', name='编辑', exact=True))
        restored = json.loads(page.locator('#wb-meta').text_content())
        assert restored['pageId'] == page_id and restored['projectId'] == project_id
    # 包含主动触发的两次参数错误和一次重名冲突。统计原标签页导航，不计预览新窗口。
    create = cfg['phase'] == 'create'
    print('JOURNEY-COST ' + json.dumps(dict(phase=cfg['phase'], width=width, **cost)), file=sys.stderr)
    assert cost['writes'] == (4 if create else 1), cost
    assert 0 < cost['clicks'] <= (8 if create else 4), cost
    assert 0 < cost['inputs'] <= (4 if create else 1), cost
    assert 0 < cost['documents'] <= (4 if create else 2), cost
    browser.close()
