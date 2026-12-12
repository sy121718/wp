"""离线验收真实静态产物与只读预览，只替换访客 HTTP 服务的响应。"""
import os
from pathlib import Path
import sys
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright


ROOT = Path(sys.argv[1])
ORIGIN = 'http://core-form.test'


def check(browser, mode, variant, touch):
    ctx = browser.new_context(viewport={'width': 375 if touch else 1024, 'height': 800},
                              has_touch=touch, is_mobile=touch, service_workers='block')
    page = ctx.new_page()
    page.set_default_timeout(4500)
    posts, sessions, errors = [], [], []
    page.on('pageerror', lambda err: errors.append(str(err)))

    def respond(route):
        req = route.request
        path = urlsplit(req.url).path
        if req.url == ORIGIN + '/contact':
            route.fulfill(content_type='text/html; charset=utf-8', path=ROOT / f'{mode}-{variant}.html')
        elif req.url == ORIGIN + '/api/site/user/session' and req.method == 'GET':
            sessions.append(path)
            route.fulfill(json={'code': 200, 'data': {'authenticated': False}}, headers={'X-CSRF-Token': 'visitor-fixture'})
        elif req.url == ORIGIN + '/api/site/form/submit' and req.method == 'POST':
            fields = parse_qs(req.post_data or '', keep_blank_values=True)
            posts.append((fields, req.headers.get('x-csrf-token')))
            if fields.get('message') == ['待补']:
                route.fulfill(status=422, content_type='text/html; charset=utf-8', body='<div data-ui-error role="alert">请补充联系内容</div>')
            else:
                route.fulfill(content_type='text/html; charset=utf-8', body='<p role="status">已收到联系内容</p>')
        else:
            route.abort()

    ctx.route('**/*', respond)
    try:
        page.goto(ORIGIN + '/contact')
        form, other = page.locator('form').all()
        if mode == 'publish':
            key = form.locator('[name="_form"]').input_value()
            assert key and key != other.locator('[name="_form"]').input_value()
        else:
            expect(page.locator('[name="_form"]')).to_have_count(0)
        sibling_id = other.get_by_label('联系内容').get_attribute('id')
        field = form.get_by_label('电话号码')
        extension = form.get_by_label('分机号')
        message = form.get_by_label('联系内容')
        submit = form.get_by_role('button', name='提交')
        status = form.locator('[data-write-status]')
        if errors:
            raise AssertionError(errors)
        expect(field).to_be_hidden()
        expect(field).to_be_disabled()
        expect(message).to_be_visible()
        expect(submit).to_be_enabled()
        assert not form.evaluate("f => new FormData(f).has('phone')")
        if variant == 'select-first':
            slot = form.locator('select[name="slot"]')
            expect(slot).to_be_disabled()
            assert not form.evaluate("f => new FormData(f).has('slot')")
        assert page.evaluate('document.documentElement.scrollWidth <= window.innerWidth')

        def choose(phone):
            if variant == 'condition-only':
                control = form.get_by_role('checkbox', name='电话联系')
                if touch:
                    control.tap()
                else:
                    control.focus()
                    control.press('Space')
            else:
                control = form.get_by_role('combobox', name='联系渠道')
                if touch:
                    control.tap()
                    form.get_by_role('option', name='电话' if phone else '邮件').tap()
                else:
                    # 用真实 label 送入可见触发器，再完全靠键盘导航。
                    form.locator('label').filter(has_text='联系渠道').click()
                    expect(control).to_be_focused()
                    control.press('Enter')
                    expect(control).to_have_attribute('aria-expanded', 'true')
                    control.press('End' if phone else 'Home')
                    control.press('Enter')
                expect(control).to_have_attribute('aria-expanded', 'false')

        choose(True)
        if variant == 'select-first':
            expect(slot).to_be_enabled()
            assert form.evaluate("f => new FormData(f).get('slot')") == 'pm'
        expect(field).to_be_visible()
        expect(field).to_be_enabled()
        field.fill('1234567')
        expect(extension).to_be_visible()
        # 分机号必填但暂不填写；收起整条链后它不能再阻止本表单提交。
        assert extension.evaluate('el => el.validity.valueMissing')
        choose(False)
        expect(field).to_be_hidden()
        expect(field).to_be_disabled()
        expect(extension).to_be_hidden()
        expect(extension).to_be_disabled()
        expect(message).to_be_enabled()
        expect(submit).to_be_visible()
        sibling = other.get_by_label('联系内容')
        sibling.fill('另一张表单的草稿')
        message.fill('待补')
        if touch:
            submit.tap()
        else:
            message.press('Tab')
            expect(submit).to_be_focused()
            submit.press('Enter')
        if mode == 'preview':
            expect(status).to_contain_text('模拟预览')
            assert not posts and not sessions, '预览不得发起真实访客请求'
        else:
            expect(status.get_by_role('alert')).to_have_text('请补充联系内容')
            expect(message).to_have_value('待补')
            expect(other.locator('[data-write-status]')).to_be_hidden()
            assert len(posts) == 1 and {'phone', 'extension', 'slot'}.isdisjoint(posts[0][0]), posts
            choose(True)
            expect(field).to_have_value('1234567')
            expect(extension).to_be_enabled()
            extension.fill('42')
            choose(False)
            choose(True)
            expect(extension).to_have_value('42')
            message.fill('完整联系内容')
            submit.tap() if touch else submit.press('Enter')
            expect(page.get_by_text('已收到联系内容')).to_be_visible()
            expect(page.locator('form')).to_have_count(1)
            assert len(posts) == 2 and len(sessions) == 1, (posts, sessions)
            assert posts[-1][0]['phone'] == ['1234567'] and posts[-1][0]['extension'] == ['42'], posts
            if variant == 'select-first':
                assert posts[-1][0]['slot'] == ['pm'], posts
            assert posts[-1][0]['page_path'] == ['/contact'], posts
            assert all(token == 'visitor-fixture' and fields['_form'] == [key] for fields, token in posts), posts
        # 用稳定的控件 id 检查；首张表单被替换后不能沿用 nth(1)。
        expect(page.locator(f'[id="{sibling_id}"]')).to_have_value('另一张表单的草稿')
        assert not errors, errors
        print(f'{mode} {variant} {"touch-375" if touch else "keyboard-1024"}: OK', flush=True)
    finally:
        ctx.close()


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'),
                                 args=['--disable-background-networking', '--no-first-run'])
    try:
        failures = []
        for mode in ('preview', 'publish'):
            for variant, touch in (('select-first', False), ('condition-first', True), ('condition-only', False)):
                try:
                    check(browser, mode, variant, touch)
                except AssertionError as err:
                    failures.append(f'{mode} {variant}: {err}')
        assert not failures, '\n'.join(failures)
    finally:
        browser.close()
