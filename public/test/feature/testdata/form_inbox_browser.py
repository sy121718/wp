import json
import os
import sys
import uuid
from playwright.sync_api import sync_playwright, expect

f = json.load(sys.stdin)
origin = f['origin']
run = uuid.uuid4().hex[:10]
name, contact = '手作报名-' + run, run + '@example.invalid'
other = '另一工程-' + run
neighbor = '同页订阅-' + run

def new_page(browser, cookie=None):
    ctx = browser.new_context(ignore_https_errors=True, locale='zh-CN')
    ctx.route('**/*', lambda r: r.continue_() if r.request.url.startswith((origin + '/', f['otherOrigin'] + '/')) else r.abort())
    if cookie:
        key, value = cookie.split('=', 1)
        ctx.add_cookies([{'name': key, 'value': value, 'url': origin, 'httpOnly': True}])
    page = ctx.new_page()
    page.set_default_timeout(6000)
    return page

def submit(page, path, button, person, address):
    site = f['otherOrigin'] if path == f['other'] else origin
    assert page.goto(site + path).status == 200
    form = page.locator('form').filter(has=page.get_by_role('button', name=button))
    form.get_by_label('姓名').fill(person)
    form.get_by_label('联系方式').fill(address)
    with page.expect_response(lambda r: r.url == site + '/api/site/form/submit' and r.request.method == 'POST') as posted:
        form.get_by_role('button', name=button).click()
    assert page.evaluate("typeof window.htmx === 'undefined'")
    assert 'hx-request' not in posted.value.request.headers
    assert posted.value.status == 200, f'提交 HTTP {posted.value.status}'
    expect(page.get_by_role('status').filter(has_text='已收到你的提交')).to_be_visible()

def choose(page, label, option):
    page.locator(f'button[role=combobox][aria-label="{label}"]').click()
    with page.expect_navigation(wait_until='domcontentloaded'):
        page.get_by_role('option', name=option, exact=True).click()

def select_project(page, name):
    assert page.goto(origin + '/admin/pages').status == 200
    choose(page, '站点工程', name)

def inbox(page, project_name, path):
    select_project(page, project_name)
    row = page.get_by_role('row').filter(has=page.get_by_text(path, exact=True))
    row.get_by_role('link', name='表单收件').click()
    expect(page.get_by_role('heading', name='表单收件')).to_be_visible()
    expect(page.locator('main code').filter(has_text=path)).to_be_visible()
    assert page.locator('main').inner_text().count(project_name) == 1

def record(page, value, address, excluded):
    rows = page.locator('table tbody tr')
    expect(rows).to_have_count(1)
    expect(rows.get_by_text(value, exact=True)).to_have_count(1)
    expect(rows.get_by_text(address, exact=True)).to_have_count(1)
    assert excluded not in rows.inner_text()

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox'])
    guest, ops, reader = new_page(browser), new_page(browser, f['operator']), new_page(browser, f['reader'])
    submit(guest, f['page'], '提交报名', name, contact)
    submit(guest, f['page'], '订阅通知', neighbor, 'newsletter@example.invalid')
    submit(guest, f['other'], '提交报名', other, 'other@example.invalid')
    inbox(ops, '手作报名测试工程', '/workshop-signup')
    choose(ops, '发布表单实例', 'signup')
    record(ops, name, contact, neighbor)
    assert other not in ops.locator('main').inner_text()
    guarded = ops.url
    # 刷新不是再次提交；运营再次从同一列表取数仍只有一条。
    response = ops.reload()
    assert response.status == 200 and 'no-store' in response.headers.get('cache-control', '')
    record(ops, name, contact, neighbor)
    choose(ops, '发布表单实例', 'newsletter')
    record(ops, neighbor, 'newsletter@example.invalid', name)
    inbox(ops, '另一报名测试工程', '/other-signup')
    record(ops, other, 'other@example.invalid', name)
    select_project(reader, '手作报名测试工程')
    expect(reader.get_by_role('link',name='表单收件')).to_have_count(0)
    assert reader.goto(guarded).status == 403 and contact not in reader.locator('body').inner_text()
    assert guest.goto(guarded).status == 401 and contact not in guest.locator('body').inner_text()
    print('报名回执 200；获授权运营从页面列表按工程与实例找回唯一姓名和联系各 1 次。相邻表单和工程隔离；仅列表权限 403，匿名 401。')
    browser.close()
