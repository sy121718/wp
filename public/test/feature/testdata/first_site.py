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
    def click(el):
        (el.tap if mobile else el.click)()
    def submit(form, endpoint, status):
        with page.expect_response(lambda r: urlsplit(r.url).path == endpoint and r.request.method == 'POST') as pending:
            click(form.locator('[type=submit]'))
        response = pending.value
        assert response.status == status, (endpoint, response.status)
        assert response.headers['content-type'].startswith('text/html') and response.request.headers.get('hx-request') == 'true'
        assert not {'location','hx-redirect','hx-location','hx-refresh'} & response.headers.keys()
    ctx = session(); page = ctx.new_page(); page.set_default_timeout(5000)
    resp = page.goto('/admin/pages')
    assert resp.ok, ('页面管理', resp.status)
    if cfg['phase'] == 'create':
        expect(page.get_by_role('alert').filter(has_text='上一次操作未完成')).to_have_count(0)
        expect(page.get_by_text('请求参数无效', exact=False)).to_have_count(0)
        expect(page.locator('.empty-desc')).to_contain_text('先创建一个站点工程')
        click(page.locator('button[data-drawer-open="#tpl-project-create"]').first)
        drawer = page.locator('[data-drawer-body]'); form = drawer.locator('form')
        form.locator('[name=name]').fill('   ')
        submit(form, '/admin/projects/create', 400)
        expect(form.locator('[data-write-status] [role=alert]')).to_contain_text('名称')
        expect(form.locator('[name=name]')).to_have_value('   ')
        form.locator('[name=name]').fill(name)
        submit(form, '/admin/projects/create', 200)
        expect(drawer).to_contain_text(name)
        first = drawer.get_by_role('link', name='创建第一页')
        project_id = parse_qs(urlsplit(first.get_attribute('href')).query)['project'][0]
        click(first)
        expect(form.locator('[name=projectId]')).to_have_value(project_id)
        expect(form.locator('option:checked').first).to_have_text(name)
        form.locator('[name=draftPath]').fill('   ')
        submit(form, '/admin/pages/create', 400)
        expect(form.locator('[data-write-status] [role=alert]')).to_contain_text('路径')
        expect(form.locator('[name=draftPath]')).to_have_value('   ')
        form.locator('[name=draftPath]').fill(path)
        submit(form, '/admin/pages/create', 200)
        expect(drawer).to_contain_text(path)
        edit = drawer.get_by_role('link', name='编辑刚建的页面')
        page_id = parse_qs(urlsplit(edit.get_attribute('href')).query)['id'][0]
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
        click(page.locator('button[data-drawer-open="#tpl-page-create"]').first)
        duplicate = page.locator('[data-drawer-body] form')
        duplicate.locator('[name=draftPath]').fill(path)
        submit(duplicate, '/admin/pages/create', 409)
        expect(duplicate.locator('[data-write-status] [role=alert]')).to_contain_text('已被占用')
        expect(duplicate.locator('[name=draftPath]')).to_have_value(path)
        click(duplicate.locator('[data-drawer-close]'))
        click(row.get_by_role('link', name='编辑', exact=True))
        restored = json.loads(page.locator('#wb-meta').text_content())
        assert restored['pageId'] == page_id and restored['projectId'] == project_id
    browser.close()
